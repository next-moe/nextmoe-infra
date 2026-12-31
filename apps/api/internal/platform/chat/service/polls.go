package service

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"api/internal/platform/chat/content"
	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	minPollOptions = 2
	maxPollOptions = 12
	votesPerMinute = 60

	// Votes that come close together are told as one update.
	pollTellAfter      = 300 * time.Millisecond
	pollTellAfterLarge = 2 * time.Second
)

type PollInput struct {
	Options   []string   `json:"options"`
	Multiple  bool       `json:"multiple"`
	Anonymous bool       `json:"anonymous"`
	ClosesAt  *time.Time `json:"closes_at,omitempty"`
}

type storedOption struct {
	ID   int16  `json:"id"`
	Text string `json:"text"`
}

func (s *Service) buildPoll(text string, in SendInput) (*model.ChatPoll, error) {
	p := in.Poll
	if p == nil {
		return nil, nil
	}
	bad := func(field, reason string) error { return &InvalidError{Field: "poll." + field, Reason: reason} }
	switch {
	case text == "":
		return nil, &InvalidError{Field: "text", Reason: "a poll needs its question"}
	case content.UTF16Len(text) > 300:
		return nil, &InvalidError{Field: "text", Reason: "a poll's question has at most 300 characters"}
	case in.Media != nil || in.Context != nil || in.MediaGroupID != nil:
		return nil, &InvalidError{Field: "poll", Reason: "a poll carries no media or card"}
	case len(p.Options) < minPollOptions || len(p.Options) > maxPollOptions:
		return nil, bad("options", "must be 2-12")
	case p.ClosesAt != nil && !p.ClosesAt.After(s.now()):
		return nil, bad("closes_at", "must be in the future")
	}
	options := make([]storedOption, len(p.Options))
	for i, raw := range p.Options {
		t := strings.Join(strings.Fields(raw), " ")
		if t == "" || content.UTF16Len(t) > 100 {
			return nil, bad("options", "each must be 1-100 characters")
		}
		if slices.ContainsFunc(options[:i], func(o storedOption) bool { return o.Text == t }) {
			return nil, bad("options", "must differ")
		}
		options[i] = storedOption{ID: int16(i + 1), Text: t}
	}
	return &model.ChatPoll{Options: jsonOf(options), Multiple: p.Multiple, Anonymous: p.Anonymous, ClosesAt: p.ClosesAt}, nil
}

func pollClosed(p model.ChatPoll, now time.Time) bool {
	return p.ClosedAt != nil || p.ClosesAt != nil && !p.ClosesAt.After(now)
}

func fillPolls(db *gorm.DB, viewer int64, now time.Time, views []dto.Message) error {
	at := map[int64]int{}
	ids := make([]int64, 0, len(views))
	for i, v := range views {
		id, _ := dto.ParseID(v.ID)
		at[id] = i
		ids = append(ids, id)
	}
	var polls []model.ChatPoll
	if err := db.Where("message_id IN ?", ids).Find(&polls).Error; err != nil || len(polls) == 0 {
		return err
	}
	ids = ids[:0]
	for _, p := range polls {
		ids = append(ids, p.MessageID)
	}
	var votes []struct {
		MessageID int64 `gorm:"column:message_id"`
		OptionID  int16 `gorm:"column:option_id"`
		N         int   `gorm:"column:n"`
		Mine      bool  `gorm:"column:mine"`
	}
	if err := db.Raw(`SELECT message_id, option_id, count(*) AS n, bool_or(user_id = ?) AS mine
		FROM chat_poll_vote WHERE message_id IN ? GROUP BY message_id, option_id`, viewer, ids).Scan(&votes).Error; err != nil {
		return err
	}
	var voters []struct {
		MessageID int64 `gorm:"column:message_id"`
		N         int   `gorm:"column:n"`
	}
	if err := db.Raw(`SELECT message_id, count(DISTINCT user_id) AS n FROM chat_poll_vote WHERE message_id IN ? GROUP BY message_id`, ids).Scan(&voters).Error; err != nil {
		return err
	}
	for _, p := range polls {
		v := &dto.Poll{Multiple: p.Multiple, Anonymous: p.Anonymous, ClosesAt: p.ClosesAt, Closed: pollClosed(p, now), Options: []dto.PollOption{}, Chosen: []int16{}}
		if stored := decodeJSON[[]storedOption](p.Options); stored != nil {
			for _, o := range *stored {
				v.Options = append(v.Options, dto.PollOption{ID: o.ID, Text: o.Text})
			}
		}
		for _, n := range votes {
			if n.MessageID != p.MessageID {
				continue
			}
			for i := range v.Options {
				if v.Options[i].ID == n.OptionID {
					v.Options[i].Votes = n.N
				}
			}
			if n.Mine {
				v.Chosen = append(v.Chosen, n.OptionID)
			}
		}
		slices.Sort(v.Chosen)
		for _, n := range voters {
			if n.MessageID == p.MessageID {
				v.TotalVoters = n.N
			}
		}
		views[at[p.MessageID]].Poll = v
	}
	return nil
}

// pollOf finds a poll the caller can see. Voting takes no lock on the group:
// a poll in a large one is answered by everybody at once.
func (s *Service) pollOf(ctx context.Context, a Actor, messageID int64) (*model.ChatMessage, *model.ChatMember, error) {
	conversationID, err := s.conversationOfMessage(ctx, messageID)
	if err != nil {
		return nil, nil, err
	}
	db := s.db.WithContext(ctx)
	me, err := s.activeMember(db, conversationID, a.UserID)
	if err != nil {
		return nil, nil, err
	}
	if me.AcceptedAt == nil && me.NotificationLevel != nil {
		return nil, nil, ErrNotFound
	}
	var rows []model.ChatMessage
	if err := visibleTo(db, me).Where("id = ?", messageID).Limit(1).Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		return nil, nil, ErrNotFound
	}
	return &rows[0], me, nil
}

func (s *Service) Vote(ctx context.Context, a Actor, messageID int64, options []int16) (*MessageResult, error) {
	if err := s.allow(ctx, "vote:"+itoa(a.UserID), votesPerMinute, time.Minute); err != nil {
		return nil, err
	}
	msg, _, err := s.pollOf(ctx, a, messageID)
	if err != nil {
		return nil, err
	}
	options = slices.Clone(options)
	slices.Sort(options)
	options = slices.Compact(options)
	err = s.withRetry(ctx, func(tx *gorm.DB) error {
		var suspended int64
		if err := tx.Model(&model.ChatGroup{}).Where("conversation_id = ? AND suspended_at IS NOT NULL", msg.ConversationID).Count(&suspended).Error; err != nil {
			return err
		}
		if suspended > 0 {
			return ErrGroupSuspended
		}
		var poll model.ChatPoll
		if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("message_id = ?", messageID).Take(&poll).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return &InvalidError{Field: "message", Reason: "not a poll"}
			}
			return err
		}
		now := s.now()
		if pollClosed(poll, now) {
			return notPermitted("the poll is closed")
		}
		if len(options) > 1 && !poll.Multiple {
			return &InvalidError{Field: "options", Reason: "this poll takes one answer"}
		}
		known := decodeJSON[[]storedOption](poll.Options)
		votes := make([]model.ChatPollVote, len(options))
		for i, id := range options {
			if known == nil || !slices.ContainsFunc(*known, func(o storedOption) bool { return o.ID == id }) {
				return &InvalidError{Field: "options", Reason: "not an option of this poll"}
			}
			votes[i] = model.ChatPollVote{MessageID: messageID, UserID: a.UserID, OptionID: id, CreatedAt: now}
		}
		// Two answers sent at once by the same person would both stay.
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", "chat-vote:"+itoa(messageID)+":"+itoa(a.UserID)).Error; err != nil {
			return err
		}
		if err := tx.Where("message_id = ? AND user_id = ?", messageID, a.UserID).Delete(&model.ChatPollVote{}).Error; err != nil {
			return err
		}
		if len(votes) == 0 {
			return nil
		}
		return tx.Omit("Message").Create(&votes).Error
	})
	if err != nil {
		return nil, err
	}
	s.tellPoll(msg.ConversationID, messageID)
	return s.messageResult(ctx, a.UserID, *msg)
}

func (s *Service) ClosePoll(ctx context.Context, a Actor, messageID int64) (*MessageResult, error) {
	msg, me, err := s.pollOf(ctx, a, messageID)
	if err != nil {
		return nil, err
	}
	if msg.SenderID != a.UserID && !a.MayModerate && rightsOf(*me)&RightDeleteMessages == 0 {
		return nil, notPermitted("only who asked and administrators can close a poll")
	}
	res := s.db.WithContext(ctx).Model(&model.ChatPoll{}).Where("message_id = ? AND closed_at IS NULL", messageID).Update("closed_at", s.now())
	if res.Error != nil {
		return nil, res.Error
	}
	s.tellPoll(msg.ConversationID, messageID)
	return s.messageResult(ctx, a.UserID, *msg)
}

func (s *Service) tellPoll(conversationID, messageID int64) {
	s.pollMu.Lock()
	defer s.pollMu.Unlock()
	if s.pollTimers[messageID] {
		return
	}
	s.pollTimers[messageID] = true
	s.background(func(ctx context.Context) error {
		wait := pollTellAfter
		var count int32
		if err := s.db.WithContext(ctx).Model(&model.ChatConversation{}).Where("id = ?", conversationID).Pluck("member_count", &count).Error; err == nil && count > receiptGroupSize {
			wait = pollTellAfterLarge
		}
		time.Sleep(wait)
		s.pollMu.Lock()
		delete(s.pollTimers, messageID)
		s.pollMu.Unlock()
		if err := s.touchMessage(ctx, conversationID, messageID); err != nil && !errors.Is(err, ErrNotFound) {
			slog.Warn("chat poll update", "message_id", messageID, "err", err)
		}
		return nil
	})
}

// touchMessage sends a message to everyone again because something on it, not
// its words, has changed.
func (s *Service) touchMessage(ctx context.Context, conversationID, messageID int64) error {
	var msg model.ChatMessage
	db := s.db.WithContext(ctx)
	if err := db.Where("id = ? AND deleted_at IS NULL", messageID).Take(&msg).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		return err
	}
	kind, err := s.conversationKind(ctx, conversationID)
	if err != nil {
		return err
	}
	if kind == model.KindGroup {
		_, err := s.inGroup(ctx, conversationID, 0, func(g *groupTx) error {
			g.emit(model.UpdateEditMessage, map[string]any{"seq": msg.Seq})
			return nil
		})
		return err
	}
	var (
		updates    []model.ChatUpdate
		recipients []int64
	)
	if err := s.withRetry(ctx, func(tx *gorm.DB) error {
		if _, err := lockConversation(tx, conversationID); err != nil {
			return err
		}
		members, err := lockMembers(tx, conversationID)
		if err != nil {
			return err
		}
		recipients = memberIDs(members)
		ups := make([]pendingUpdate, len(members))
		for i, m := range members {
			ups[i] = pendingUpdate{userID: m.UserID, kind: model.UpdateEditMessage, conversationID: conversationID, data: map[string]any{"seq": msg.Seq}}
		}
		updates, err = appendUpdates(tx, s.now(), ups)
		return err
	}); err != nil {
		return err
	}
	s.publishMessageUpdates(ctx, updates, msg, recipients)
	return nil
}

type VoterPage struct {
	Items      []dto.Voter
	Users      []dto.User
	NextCursor string
}

func (s *Service) Voters(ctx context.Context, a Actor, messageID int64, option int16, cursor string, limit int) (*VoterPage, error) {
	if _, _, err := s.pollOf(ctx, a, messageID); err != nil {
		return nil, err
	}
	db := s.db.WithContext(ctx)
	var poll model.ChatPoll
	if err := db.Where("message_id = ?", messageID).Limit(1).Find(&poll).Error; err != nil {
		return nil, err
	}
	switch {
	case poll.MessageID == 0:
		return nil, &InvalidError{Field: "message", Reason: "not a poll"}
	case poll.Anonymous:
		return nil, notPermitted("the poll is anonymous")
	}
	limit = clampLimit(limit)
	q := db.Where("message_id = ? AND option_id = ?", messageID, option)
	if cursor != "" {
		at, uid, err := decodeDialogCursor(cursor)
		if err != nil {
			return nil, err
		}
		q = q.Where("(created_at, user_id) < (?, ?)", at, uid)
	}
	var rows []model.ChatPollVote
	if err := q.Order("created_at DESC, user_id DESC").Limit(limit + 1).Find(&rows).Error; err != nil {
		return nil, err
	}
	page := &VoterPage{}
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1]
		page.NextCursor = itoa(last.CreatedAt.UnixMicro()) + ":" + itoa(last.UserID)
	}
	page.Items = make([]dto.Voter, len(rows))
	ids := make([]int64, len(rows))
	for i, r := range rows {
		page.Items[i], ids[i] = dto.Voter{UserID: dto.ID(r.UserID), CreatedAt: r.CreatedAt}, r.UserID
	}
	var err error
	page.Users, err = s.userViews(ctx, ids)
	return page, err
}
