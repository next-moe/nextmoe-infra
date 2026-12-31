package service

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/model"

	"gorm.io/gorm"
)

type groupCount struct {
	ConversationID int64 `gorm:"column:conversation_id"`
	Unread         int32 `gorm:"column:unread"`
	Mentions       int32 `gorm:"column:mentions"`
}

// groupCounts works out what a member has not read. A group keeps no such
// counter: writing one for every member is what a send must not do.
func groupCounts(db *gorm.DB, uid int64, conversationIDs []int64) (map[int64]groupCount, error) {
	out := map[int64]groupCount{}
	if len(conversationIDs) == 0 {
		return out, nil
	}
	var rows []groupCount
	if err := db.Raw(`
		SELECT m.conversation_id,
		       CASE WHEN c.last_seq - b.base > ? THEN c.last_seq - b.base
		            ELSE (SELECT count(*) FROM chat_message x
		                   WHERE x.conversation_id = c.id AND x.seq > b.base AND x.deleted_at IS NULL
		                     AND x.kind = 'message' AND x.sender_id <> m.user_id) END AS unread,
		       (SELECT count(*) FROM chat_unread_mention u WHERE u.user_id = m.user_id AND u.conversation_id = c.id) AS mentions
		  FROM chat_member m
		  JOIN chat_conversation c ON c.id = m.conversation_id
		 CROSS JOIN LATERAL (SELECT GREATEST(m.last_read_seq, m.cleared_through_seq, m.visible_from_seq - 1) AS base) b
		 WHERE m.user_id = ? AND m.conversation_id IN ? AND m.accepted_at IS NOT NULL`,
		exactUnreadUpTo, uid, conversationIDs).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ConversationID] = r
	}
	return out, nil
}

// peerReadEvery keeps a large busy group from pushing every step of the
// furthest reader to everyone; the next step tells what this one left out.
const peerReadEvery = 2 * time.Second

// advanceGroupRead notes how far uid has read. True = for somebody in the
// group, what the others have read moved on.
func (s *Service) advanceGroupRead(ctx context.Context, conversationID, uid, seq int64) (bool, error) {
	moved := false
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SET LOCAL synchronous_commit = off").Error; err != nil {
			return err
		}
		res := tx.Exec(`
			INSERT INTO chat_group_read AS r (conversation_id, top_user_id, top_seq, second_seq) VALUES (@conv, @uid, @seq, 0)
			ON CONFLICT (conversation_id) DO UPDATE SET
			       second_seq  = CASE WHEN r.top_user_id = @uid THEN r.second_seq ELSE LEAST(r.top_seq, GREATEST(r.second_seq, @seq)) END,
			       top_user_id = CASE WHEN @seq > r.top_seq THEN @uid ELSE r.top_user_id END,
			       top_seq     = GREATEST(r.top_seq, @seq)
			 WHERE CASE WHEN r.top_user_id = @uid THEN @seq > r.top_seq ELSE @seq > r.second_seq END`,
			map[string]any{"conv": conversationID, "uid": uid, "seq": seq})
		moved = res.RowsAffected > 0
		return res.Error
	})
	return moved, err
}

func (s *Service) tellPeerRead(ctx context.Context, conversationID, uid, seq int64, memberCount int32) error {
	moved, err := s.advanceGroupRead(ctx, conversationID, uid, seq)
	if err != nil || !moved || s.pub == nil {
		return err
	}
	if memberCount > receiptGroupSize && s.allow(ctx, "group-peer-read:"+itoa(conversationID), 1, peerReadEvery) != nil {
		return nil
	}
	s.pub.PublishGroup(context.WithoutCancel(ctx), conversationID, map[string]any{
		"type": "group_peer_read", "conversation_id": dto.ID(conversationID), "user_id": dto.ID(uid), "max_seq": seq,
	})
	return nil
}

func groupPeerReads(db *gorm.DB, viewer int64, ids []int64, into map[int64]int64) error {
	if len(ids) == 0 {
		return nil
	}
	var rows []model.ChatGroupRead
	if err := db.Where("conversation_id IN ?", ids).Find(&rows).Error; err != nil {
		return err
	}
	for _, r := range rows {
		into[r.ConversationID] = r.TopSeq
		if r.TopUserID == viewer {
			into[r.ConversationID] = r.SecondSeq
		}
	}
	return nil
}

func (s *Service) readGroup(ctx context.Context, a Actor, conversationID, maxSeq int64) (*ReadResult, error) {
	var res ReadResult
	var count int32
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Losing the last few read positions in a crash is harmless. That is only
		// true because they carry no update number: a number handed out twice
		// would make clients drop the second update as one they already have.
		if err := tx.Exec("SET LOCAL synchronous_commit = off").Error; err != nil {
			return err
		}
		var at []struct {
			LastReadSeq int64 `gorm:"column:last_read_seq"`
			MemberCount int32 `gorm:"column:member_count"`
		}
		if err := tx.Raw(`
			UPDATE chat_member m SET last_read_seq = GREATEST(m.last_read_seq, LEAST(?, c.last_seq)), marked_unread = false, updated_at = ?
			  FROM chat_conversation c
			 WHERE c.id = m.conversation_id AND m.conversation_id = ? AND m.user_id = ? AND m.left_at IS NULL AND m.accepted_at IS NOT NULL
			RETURNING m.last_read_seq, c.member_count`, maxSeq, s.now(), conversationID, a.UserID).Scan(&at).Error; err != nil {
			return err
		}
		if len(at) == 0 {
			return ErrNotFound
		}
		res.LastReadSeq, count = at[0].LastReadSeq, at[0].MemberCount
		if err := tx.Where("user_id = ? AND conversation_id = ? AND seq <= ?", a.UserID, conversationID, res.LastReadSeq).
			Delete(&model.ChatUnreadMention{}).Error; err != nil {
			return err
		}
		return fillCounts(tx, a.UserID, conversationID, &res)
	})
	if err != nil {
		return nil, err
	}
	s.publishGroupRead(ctx, a.UserID, conversationID, res)
	if err := s.tellPeerRead(ctx, conversationID, a.UserID, res.LastReadSeq, count); err != nil {
		slog.Warn("chat group read position", "conversation_id", conversationID, "err", err)
	}
	return &res, nil
}

func fillCounts(tx *gorm.DB, uid, conversationID int64, res *ReadResult) error {
	counts, err := groupCounts(tx, uid, []int64{conversationID})
	res.UnreadCount, res.UnreadMentionCount = counts[conversationID].Unread, counts[conversationID].Mentions
	return err
}

func (s *Service) publishGroupRead(ctx context.Context, uid, conversationID int64, res ReadResult) {
	if s.pub == nil {
		return
	}
	s.pub.Publish(context.WithoutCancel(ctx), []Delivery{{UserID: uid, Groups: true, Data: map[string]any{
		"type": "group_read", "conversation_id": dto.ID(conversationID), "last_read_seq": res.LastReadSeq,
		"unread_count": res.UnreadCount, "unread_mention_count": res.UnreadMentionCount,
	}}})
}

func (s *Service) Mentions(ctx context.Context, a Actor, conversationID int64) ([]int64, error) {
	db := s.db.WithContext(ctx)
	if _, _, err := s.groupMember(db, conversationID, a.UserID); err != nil {
		return nil, err
	}
	seqs := []int64{}
	err := db.Model(&model.ChatUnreadMention{}).Where("user_id = ? AND conversation_id = ?", a.UserID, conversationID).
		Order("seq").Limit(maxPageLimit).Pluck("seq", &seqs).Error
	return seqs, err
}

func (s *Service) ReadMentions(ctx context.Context, a Actor, conversationID int64, seqs []int64) (*ReadResult, error) {
	if err := checkSeqs(seqs); err != nil {
		return nil, err
	}
	db := s.db.WithContext(ctx)
	_, me, err := s.groupMember(db, conversationID, a.UserID)
	if err != nil {
		return nil, err
	}
	res := ReadResult{LastReadSeq: me.LastReadSeq}
	if err := db.Where("user_id = ? AND conversation_id = ? AND seq IN ?", a.UserID, conversationID, seqs).Delete(&model.ChatUnreadMention{}).Error; err != nil {
		return nil, err
	}
	if err := fillCounts(db, a.UserID, conversationID, &res); err != nil {
		return nil, err
	}
	s.publishGroupRead(ctx, a.UserID, conversationID, res)
	return &res, nil
}

type ReadByResult struct {
	Readers []dto.Member
	Users   []dto.User
}

func (s *Service) ReadBy(ctx context.Context, a Actor, messageID int64) (*ReadByResult, error) {
	db := s.db.WithContext(ctx)
	var msg model.ChatMessage
	if err := db.Where("id = ? AND deleted_at IS NULL", messageID).Take(&msg).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	conv, me, err := s.groupMember(db, msg.ConversationID, a.UserID)
	if err != nil {
		return nil, err
	}
	switch {
	case msg.Seq < me.VisibleFromSeq || msg.Seq <= me.ClearedThroughSeq:
		return nil, ErrNotFound
	case !groupFeatures(conv.MemberCount).ReadBy:
		return nil, notPermitted("a group of more than 100 people does not show who read a message")
	case s.now().Sub(msg.CreatedAt) > readByWindow:
		return nil, notPermitted("who read a message is only kept for 7 days")
	}
	var readers []model.ChatMember
	if err := db.Where("conversation_id = ? AND user_id <> ? AND left_at IS NULL AND accepted_at IS NOT NULL AND last_read_seq >= ? AND visible_from_seq <= ?",
		conv.ID, msg.SenderID, msg.Seq, msg.Seq).Order("user_id").Find(&readers).Error; err != nil {
		return nil, err
	}
	res := &ReadByResult{Readers: memberViews(readers)}
	res.Users, err = s.userViews(ctx, memberIDs(readers))
	return res, err
}

func invitedOnly(r dialogRow) bool { return r.Group != nil && r.Member.AcceptedAt == nil }

func (r dialogRow) folder(now time.Time) string {
	m := r.Member
	switch {
	case m.AcceptedAt == nil:
		return FolderRequests
	case m.ArchivedAt == nil:
		return FolderInbox
	case m.MutedUntil != nil && m.MutedUntil.After(now):
		return FolderArchive
	case r.Conv.LastMessageAt != nil && r.Conv.LastMessageAt.After(*m.ArchivedAt):
		return FolderInbox
	}
	return FolderArchive
}

func laterFirst(x, y dialogRow) int {
	if c := y.at.Compare(x.at); c != 0 {
		return c
	}
	return cmp.Compare(y.Member.ConversationID, x.Member.ConversationID)
}

func (s *Service) groupRows(db *gorm.DB, uid int64) ([]dialogRow, error) {
	var members []model.ChatMember
	if err := db.Where("user_id = ? AND left_at IS NULL AND notification_level IS NOT NULL", uid).Find(&members).Error; err != nil {
		return nil, err
	}
	return s.dialogRows(db, members)
}

func attachGroups(db *gorm.DB, rows []dialogRow) error {
	at := map[int64]int{}
	var ids []int64
	for i, r := range rows {
		if r.Conv.Kind == model.KindGroup {
			at[r.Conv.ID] = i
			ids = append(ids, r.Conv.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var groups []model.ChatGroup
	if err := db.Where("conversation_id IN ?", ids).Find(&groups).Error; err != nil {
		return err
	}
	for _, g := range groups {
		r := &rows[at[g.ConversationID]]
		r.Group = &g
		r.at = r.Member.JoinedAt
		if last := r.Conv.LastMessageAt; last != nil && last.After(r.at) {
			r.at = *last
		}
	}
	return nil
}

func groupDialogView(m model.ChatMember, c model.ChatConversation, g model.ChatGroup, n groupCount, now time.Time) dto.DialogState {
	v := dialogView(m)
	v.UnreadCount, v.UnreadMentionCount = n.Unread, n.Mentions
	v.Archived = dialogRow{Member: m, Conv: c, Group: &g}.folder(now) == FolderArchive
	v.NotificationLevel, v.Tag, v.AdminRights = *m.NotificationLevel, m.Tag, rightsView(m)
	if m.RestrictedUntil != nil && m.RestrictedUntil.After(now) {
		v.RestrictedUntil = m.RestrictedUntil
	}
	if at := nextSendAt(m, g); at != nil && at.After(now) {
		v.NextSendAt = at
	}
	return v
}

func (s *Service) photoURL(c model.ChatConversation) *string {
	if c.PhotoImageHash == nil {
		return nil
	}
	u := s.imageURL(*c.PhotoImageHash)
	return &u
}

// addGroupState gives a client all it needs to keep its unread badge right by
// itself while group messages arrive. Without the per-group part every online
// client asked for the totals again after each message.
func (s *Service) addGroupState(db *gorm.DB, a Actor, st *dto.State) error {
	st.Groups = []dto.GroupState{}
	st.MayCreateGroup = a.MayCreateGroups
	rows, err := s.groupRows(db, a.UserID)
	if err != nil {
		return err
	}
	ids := make([]int64, 0, len(rows))
	var adminOf []int64
	for _, r := range rows {
		ids = append(ids, r.Conv.ID)
		if isAdmin(&r.Member) {
			adminOf = append(adminOf, r.Conv.ID)
		}
	}
	counts, err := groupCounts(db, a.UserID, ids)
	if err != nil {
		return err
	}
	requests, err := joinRequestCounts(db, adminOf)
	if err != nil {
		return err
	}
	now := s.now()
	slices.SortFunc(rows, laterFirst)
	for _, r := range rows {
		if invitedOnly(r) {
			st.RequestCount++
			continue
		}
		me := groupDialogView(r.Member, r.Conv, *r.Group, counts[r.Conv.ID], now)
		me.Staff = a.MayModerate
		muted := me.MutedUntil != nil && me.MutedUntil.After(now)
		if !muted && (me.UnreadMentionCount > 0 || me.MarkedUnread || me.NotificationLevel == model.NotifyAll && me.UnreadCount > 0) {
			st.UnreadConversationCount++
			st.UnreadMessageCount += int64(me.UnreadCount)
		}
		st.Groups = append(st.Groups, dto.GroupState{
			ConversationID: dto.ID(r.Conv.ID), Title: *r.Conv.Title, PhotoURL: s.photoURL(r.Conv), MemberCount: r.Conv.MemberCount,
			LastUpdateSeq: *r.Conv.LastUpdateSeq, LastSeq: r.Conv.LastSeq, JoinRequestCount: requests[r.Conv.ID], Me: me,
		})
	}
	return nil
}

func (s *Service) GroupIDs(ctx context.Context, a Actor) ([]int64, error) {
	ids := []int64{}
	err := s.db.WithContext(ctx).Raw(`
		SELECT m.conversation_id FROM chat_member m JOIN chat_conversation c ON c.id = m.conversation_id AND c.deleted_at IS NULL
		 WHERE m.user_id = ? AND m.left_at IS NULL AND m.notification_level IS NOT NULL AND m.accepted_at IS NOT NULL
		 ORDER BY m.conversation_id`, a.UserID).Scan(&ids).Error
	return ids, err
}
