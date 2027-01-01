package service

import (
	"context"
	"errors"
	"slices"
	"time"

	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	maxGroupMembers        = 10000
	maxGroupsPerUser       = 200
	maxOwnedGroups         = 20
	maxGroupAdmins         = 20
	maxGroupMentions       = 20
	maxInvitesPerCall      = 100
	groupMessagesPerSecond = 20
	groupReactsPerMinute   = 60

	// Above receiptGroupSize there is no typing and no read-by; above
	// noticeGroupSize one person joining or leaving is no longer announced to
	// everybody, which would cost members times members.
	receiptGroupSize = 100
	noticeGroupSize  = 200

	readByWindow     = 7 * 24 * time.Hour
	newMemberPeriod  = 10 * time.Minute
	countNoticeEvery = 10 * time.Second
	exactUnreadUpTo  = 100

	// PostgreSQL takes at most 65,535 parameters in one statement.
	rowsPerInsert   = 1000
	idsPerStatement = 10000

	// The second writer has its transaction open when the first commits; more
	// would only hold connections while they wait for the conversation row.
	writersPerGroup = 2
	groupQueueWait  = 5 * time.Second

	maxUpdatesInPush = 50
)

var slowModeSteps = []int32{0, 5, 10, 30, 60, 300, 900, 3600}

var (
	ErrGroupFull      = errors.New("chat: the group is full")
	ErrRestricted     = errors.New("chat: restricted in this group")
	ErrBanned         = errors.New("chat: banned from this group")
	ErrGroupSuspended = errors.New("chat: the group is suspended")
	ErrHandleTaken    = errors.New("chat: the group address is taken")
)

type NotPermittedError struct{ Reason string }

func (e *NotPermittedError) Error() string        { return "chat: not permitted: " + e.Reason }
func (e *NotPermittedError) Is(target error) bool { return target == ErrNotPermitted }

func notPermitted(reason string) error { return &NotPermittedError{Reason: reason} }

// RealtimeTokenLifetime is how long a realtime token can open a connection. The
// connection it opened lives on until its own, longer expiry.
const RealtimeTokenLifetime = 60 * time.Second

type SlowModeError struct{ RetryAfter time.Duration }

func (e *SlowModeError) Error() string { return "chat: slow mode" }

func isAdmin(m *model.ChatMember) bool {
	return m != nil && (m.Role == model.RoleOwner || m.Role == model.RoleAdmin)
}

// groupTx collects what one group write has to record: rows are numbered and
// stored together by flush, and announced only after the commit.
type groupTx struct {
	tx    *gorm.DB
	now   time.Time
	conv  *model.ChatConversation
	group *model.ChatGroup
	me    *model.ChatMember

	changed bool
	events  []model.ChatConversationUpdate
	// staff: acting as a site administrator; outside: and not in the group.
	staff   bool
	outside bool

	personal    []pendingUpdate
	subscribe   []int64
	unsubscribe []int64
}

func openGroup(tx *gorm.DB, conversationID, uid int64, now time.Time) (*groupTx, error) {
	conv, err := lockConversation(tx, conversationID)
	if err != nil {
		return nil, err
	}
	if conv.Kind != model.KindGroup {
		return nil, &InvalidError{Field: "conversation", Reason: "not a group"}
	}
	g := &groupTx{tx: tx, now: now, conv: conv, group: &model.ChatGroup{}}
	if err := tx.Where("conversation_id = ?", conv.ID).Take(g.group).Error; err != nil {
		return nil, err
	}
	if uid == 0 {
		return g, nil
	}
	if g.me, err = g.member(uid); err != nil {
		return nil, err
	}
	if g.me == nil {
		return nil, ErrNotFound
	}
	return g, nil
}

// gates let a few at a time do something to a group, in the order they came.
type gates [256]chan struct{}

func (g *gates) open(places int) {
	for i := range g {
		g[i] = make(chan struct{}, places)
	}
}

func (g *gates) enter(ctx context.Context, conversationID int64, longest time.Duration) (leave func(), err error) {
	gate := g[conversationID%int64(len(g))]
	wait := time.NewTimer(longest)
	defer wait.Stop()
	select {
	case gate <- struct{}{}:
		return func() { <-gate }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-wait.C:
		return nil, &RateLimitError{RetryAfter: time.Second}
	}
}

// inGroup runs fn as a member of the group (uid 0: as the platform). Everyone
// who changes a group holds its conversation row, so fn sees a settled group.
func (s *Service) inGroup(ctx context.Context, conversationID, uid int64, fn func(g *groupTx) error) (*groupTx, error) {
	g, personal, err := s.writeGroup(ctx, conversationID, uid, fn)
	if err != nil {
		return nil, err
	}
	s.announce(ctx, g, personal)
	return g, nil
}

func (s *Service) writeGroup(ctx context.Context, conversationID, uid int64, fn func(g *groupTx) error) (g *groupTx, personal []model.ChatUpdate, err error) {
	leave, err := s.writers.enter(ctx, conversationID, s.groupWait)
	if err != nil {
		return nil, nil, err
	}
	defer leave()
	err = s.withRetry(ctx, func(tx *gorm.DB) error {
		if g, err = openGroup(tx, conversationID, uid, s.now()); err != nil {
			return err
		}
		if err := fn(g); err != nil {
			return err
		}
		personal, err = g.flush()
		return err
	})
	return g, personal, err
}

func (g *groupTx) member(uid int64) (*model.ChatMember, error) {
	var ms []model.ChatMember
	if err := g.tx.Where("conversation_id = ? AND user_id = ? AND left_at IS NULL AND accepted_at IS NOT NULL", g.conv.ID, uid).
		Limit(1).Find(&ms).Error; err != nil || len(ms) == 0 {
		return nil, err
	}
	return &ms[0], nil
}

func (g *groupTx) writable() error {
	if g.group.SuspendedAt != nil && !g.staff {
		return ErrGroupSuspended
	}
	return nil
}

func (g *groupTx) requireOwner() error {
	if err := g.writable(); err != nil {
		return err
	}
	if !g.commands() {
		return notPermitted("only the group's owner can do this")
	}
	return nil
}

func (g *groupTx) emit(kind string, data any) {
	g.changed = true
	*g.conv.LastUpdateSeq++
	g.events = append(g.events, model.ChatConversationUpdate{
		ConversationID: g.conv.ID, UpdateSeq: *g.conv.LastUpdateSeq, Kind: kind, Data: jsonOf(data), CreatedAt: g.now,
	})
}

func (g *groupTx) notify(uid int64, kind string, data any) {
	g.personal = append(g.personal, pendingUpdate{userID: uid, kind: kind, conversationID: g.conv.ID, data: data})
}

func (g *groupTx) post(row *model.ChatMessage) error {
	g.conv.LastSeq++
	g.conv.LastMessageAt = &g.now
	row.ConversationID, row.Seq, row.CreatedAt = g.conv.ID, g.conv.LastSeq, g.now
	if row.Kind == model.MessageKindMessage {
		row.ExpiresAt = expiresAt(g.conv, g.now)
	}
	if err := g.tx.Create(row).Error; err != nil {
		return err
	}
	g.emit(model.UpdateNewMessage, map[string]any{"seq": row.Seq})
	return nil
}

func (g *groupTx) postAction(actorID int64, site string, action storedAction) error {
	return g.post(&model.ChatMessage{SenderID: actorID, Kind: model.MessageKindService, OriginSite: site, ServiceAction: jsonOf(action)})
}

func (g *groupTx) log(action string, target *int64, data map[string]any) error {
	if data == nil {
		data = map[string]any{}
	}
	if g.staff && !isAdmin(g.me) {
		data["staff"] = true
	}
	return g.tx.Create(&model.ChatAdminAction{
		ConversationID: g.conv.ID, ActorID: g.me.UserID, Action: action, TargetUserID: target, Data: jsonOf(data), CreatedAt: g.now,
	}).Error
}

func (g *groupTx) flush() ([]model.ChatUpdate, error) {
	if !g.changed {
		return appendUpdates(g.tx, g.now, g.personal)
	}
	if err := g.tx.Model(&model.ChatConversation{}).Where("id = ?", g.conv.ID).Updates(map[string]any{
		"last_seq": g.conv.LastSeq, "last_update_seq": *g.conv.LastUpdateSeq, "last_message_at": g.conv.LastMessageAt,
		"max_visible_from_seq": *g.conv.MaxVisibleFromSeq, "member_count": g.conv.MemberCount, "updated_at": g.now,
	}).Error; err != nil {
		return nil, err
	}
	if len(g.events) > 0 {
		if err := g.tx.CreateInBatches(&g.events, rowsPerInsert).Error; err != nil {
			return nil, err
		}
	}
	return appendUpdates(g.tx, g.now, g.personal)
}

func (s *Service) announce(ctx context.Context, g *groupTx, personal []model.ChatUpdate) {
	if s.pub == nil {
		return
	}
	ctx = context.WithoutCancel(ctx)
	// A push is cut to what the strictest member may read. Someone who joins
	// while it is being written out must be counted, or be subscribed after it.
	order := &s.announcing[g.conv.ID%int64(len(s.announcing))]
	order.Lock()
	defer order.Unlock()
	if len(g.unsubscribe) > 0 {
		s.pub.Unsubscribe(ctx, g.conv.ID, g.unsubscribe)
		s.unsubscribeAgain(g.conv.ID, g.unsubscribe)
	}
	if len(g.subscribe) > 0 {
		s.pub.Subscribe(ctx, g.conv.ID, g.subscribe)
	}
	s.publishGroupEvents(ctx, g)
	s.publishUpdates(ctx, personal, nil)
}

// A token issued just before someone was removed still names the group's
// channel, and a reconnect with it would subscribe them again. The token stops
// connecting after RealtimeTokenLifetime, so one more pass after that is final.
func (s *Service) unsubscribeAgain(conversationID int64, uids []int64) {
	uids = slices.Clone(uids)
	time.AfterFunc(RealtimeTokenLifetime+10*time.Second, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var back []int64
		if err := s.db.WithContext(ctx).Model(&model.ChatMember{}).
			Where("conversation_id = ? AND user_id IN ? AND left_at IS NULL AND accepted_at IS NOT NULL", conversationID, uids).
			Pluck("user_id", &back).Error; err != nil {
			return
		}
		gone := slices.DeleteFunc(uids, func(id int64) bool { return slices.Contains(back, id) })
		if len(gone) > 0 {
			s.pub.Unsubscribe(ctx, conversationID, gone)
		}
	})
}

func (s *Service) conversationKind(ctx context.Context, id int64) (string, error) {
	var kinds []string
	if err := s.db.WithContext(ctx).Model(&model.ChatConversation{}).Where("id = ? AND deleted_at IS NULL", id).Pluck("kind", &kinds).Error; err != nil {
		return "", err
	}
	if len(kinds) == 0 {
		return "", ErrNotFound
	}
	return kinds[0], nil
}

// lockOwnDialog is for changes nobody else sees. It leaves the conversation row
// alone: in a group that row is what every sender is waiting for.
func lockOwnDialog(tx *gorm.DB, conversationID, uid int64) (*model.ChatConversation, *model.ChatMember, error) {
	var me model.ChatMember
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("conversation_id = ? AND user_id = ? AND left_at IS NULL", conversationID, uid).Take(&me).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, ErrNotFound
		}
		return nil, nil, err
	}
	// Read only once the member row is ours: a send holds that row until it
	// commits, and a last_seq from before the wait left its message neither
	// cleared nor counted.
	var conv model.ChatConversation
	if err := tx.Where("id = ? AND deleted_at IS NULL", conversationID).Take(&conv).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, ErrNotFound
		}
		return nil, nil, err
	}
	return &conv, &me, nil
}

func groupFeatures(memberCount int32) dto.GroupFeatures {
	small := memberCount <= receiptGroupSize
	return dto.GroupFeatures{Typing: small, ReadBy: small}
}

func groupView(c model.ChatConversation, g model.ChatGroup) *dto.GroupInfo {
	return &dto.GroupInfo{
		Visibility: g.Visibility, Handle: g.Handle, JoinRequiresApproval: g.JoinRequiresApproval,
		HistoryVisibleToNewMembers: g.HistoryVisibleToNewMembers, NewMemberLimits: g.NewMemberLimits,
		SlowModeSeconds: g.SlowModeSeconds, Suspended: g.SuspendedAt != nil, LastUpdateSeq: *c.LastUpdateSeq,
		Permissions: dto.GroupPermissions{
			Send: g.MembersCanSend, SendMedia: g.MembersCanSendMedia, SendLinks: g.MembersCanSendLinks, React: g.MembersCanReact,
			Invite: g.MembersCanInvite, Pin: g.MembersCanPin, EditInfo: g.MembersCanEditInfo,
			EditTag: g.MembersCanEditTag == nil || *g.MembersCanEditTag,
		},
		Features: groupFeatures(c.MemberCount),
	}
}
