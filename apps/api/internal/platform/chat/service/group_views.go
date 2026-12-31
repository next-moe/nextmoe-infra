package service

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"

	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/model"

	"gorm.io/gorm"
)

type GroupPush struct {
	Type           string            `json:"type"`
	ConversationID string            `json:"conversation_id"`
	Updates        []dto.GroupUpdate `json:"updates"`
	Users          []dto.User        `json:"users"`
}

func (p GroupPush) Fits(next GroupPush) bool {
	return len(p.Updates)+len(next.Updates) <= maxUpdatesInPush
}

func (p GroupPush) Join(next GroupPush) GroupPush {
	p.Updates = slices.Concat(p.Updates, next.Updates)
	p.Users = slices.Clone(p.Users)
	for _, u := range next.Users {
		if !slices.ContainsFunc(p.Users, func(have dto.User) bool { return have.ID == u.ID }) {
			p.Users = append(p.Users, u)
		}
	}
	return p
}

// groupReader is who a set of group updates is written out for. The shared
// push has no user id, and its visibleFrom is the group's strictest member's.
type groupReader struct {
	userID         int64
	visibleFrom    int64
	clearedThrough int64
}

func (r groupReader) shared() bool { return r.userID == 0 }

func (s *Service) publishGroupEvents(ctx context.Context, g *groupTx) {
	if len(g.events) == 0 {
		return
	}
	db := s.db.WithContext(ctx)
	var from []int64
	if err := db.Model(&model.ChatConversation{}).Where("id = ?", g.conv.ID).Pluck("max_visible_from_seq", &from).Error; err != nil || len(from) == 0 {
		slog.Warn("chat group push: visibility", "conversation_id", g.conv.ID, "err", err)
		return
	}
	for part := range slices.Chunk(g.events, maxUpdatesInPush) {
		views, users, err := s.groupUpdateViews(ctx, db, g.conv.ID, part, groupReader{visibleFrom: from[0]})
		if err != nil {
			slog.Warn("chat group push: hydrate", "conversation_id", g.conv.ID, "err", err)
			return
		}
		s.pub.PublishGroup(ctx, g.conv.ID, GroupPush{Type: "group_updates", ConversationID: dto.ID(g.conv.ID), Updates: views, Users: users})
	}
}

type groupUpdateRefs struct {
	Seq     int64    `json:"seq"`
	Seqs    []int64  `json:"seqs"`
	UserID  string   `json:"user_id"`
	UserIDs []string `json:"user_ids"`
}

func (s *Service) groupUpdateViews(ctx context.Context, db *gorm.DB, conversationID int64, events []model.ChatConversationUpdate, r groupReader) ([]dto.GroupUpdate, []dto.User, error) {
	refs := make([]groupUpdateRefs, len(events))
	var seqs []int64
	needLast := false
	for i, e := range events {
		if err := json.Unmarshal(e.Data, &refs[i]); err != nil {
			return nil, nil, err
		}
		switch e.Kind {
		case model.UpdateNewMessage, model.UpdateEditMessage, model.UpdateMessageReactions:
			seqs = append(seqs, refs[i].Seq)
		case model.UpdatePinnedMessages:
			seqs = append(seqs, refs[i].Seqs...)
		case model.UpdateDeleteMessages:
			needLast = true
		}
	}
	var rows []model.ChatMessage
	if len(seqs) > 0 {
		if err := db.Where("conversation_id = ? AND seq IN ? AND deleted_at IS NULL", conversationID, seqs).Find(&rows).Error; err != nil {
			return nil, nil, err
		}
	}
	var last *model.ChatMessage
	if needLast {
		var newest []model.ChatMessage
		if err := db.Where("conversation_id = ? AND deleted_at IS NULL AND seq > ?", conversationID, r.clearedThrough).
			Order("seq DESC").Limit(1).Find(&newest).Error; err != nil {
			return nil, nil, err
		}
		if len(newest) > 0 {
			last = &newest[0]
			rows = append(rows, newest[0])
		}
	}
	views, err := s.groupMessageViews(db, rows, r)
	if err != nil {
		return nil, nil, err
	}

	out := make([]dto.GroupUpdate, len(events))
	var userIDs []int64
	for i, e := range events {
		u := dto.GroupUpdate{Object: "group_update", UpdateSeq: e.UpdateSeq, Kind: e.Kind, Data: json.RawMessage(e.Data), CreatedAt: e.CreatedAt}
		seq := refs[i].Seq
		if e.Kind == model.UpdatePinnedMessages && len(refs[i].Seqs) > 0 {
			seq = refs[i].Seqs[0]
		}
		switch e.Kind {
		case model.UpdateNewMessage, model.UpdateEditMessage, model.UpdatePinnedMessages:
			u.Message, u.Omitted = views.visible(seq, r)
		case model.UpdateDeleteMessages:
			if last != nil {
				u.LastMessage, u.Omitted = views.visible(last.Seq, r)
			}
		case model.UpdateMessageReactions:
			u.Reactions = []dto.ReactionCount{}
			if v, ok := views[seq]; ok {
				u.Reactions = v.Reactions
				for _, r := range v.Reactions {
					for _, raw := range r.Reactors {
						if id, ok := dto.ParseID(raw); ok {
							userIDs = append(userIDs, id)
						}
					}
				}
			}
		}
		for _, m := range []*dto.Message{u.Message, u.LastMessage} {
			if m != nil {
				userIDs = append(userIDs, messageUserIDs([]dto.Message{*m})...)
			}
		}
		for _, raw := range append(refs[i].UserIDs, refs[i].UserID) {
			if id, ok := dto.ParseID(raw); ok {
				userIDs = append(userIDs, id)
			}
		}
		out[i] = u
	}
	users, err := s.userViews(ctx, userIDs)
	return out, users, err
}

type messageViews map[int64]dto.Message

func (v messageViews) visible(seq int64, r groupReader) (m *dto.Message, omitted bool) {
	if seq < r.visibleFrom {
		return nil, true
	}
	view, ok := v[seq]
	if !ok || seq <= r.clearedThrough {
		return nil, false
	}
	return &view, false
}

func (s *Service) groupMessageViews(db *gorm.DB, rows []model.ChatMessage, r groupReader) (messageViews, error) {
	ids := make([]int64, len(rows))
	for i, m := range rows {
		ids[i] = m.ID
	}
	reactions, err := loadReactions(db, r.userID, ids)
	if err != nil {
		return nil, err
	}
	targets, err := loadReplyTargets(db, rows)
	if err != nil {
		return nil, err
	}
	list := make([]dto.Message, 0, len(rows))
	for _, m := range rows {
		var reply *dto.ReplyPreview
		if m.ReplyToSeq != nil {
			if t, ok := targets[seqKey{m.ConversationID, *m.ReplyToSeq}]; ok {
				switch {
				case t.Seq < r.visibleFrom:
					reply = withheldPreview(t)
					m.ReplyQuote = nil
				case t.DeletedAt != nil || t.Seq <= r.clearedThrough:
					reply = unavailablePreview(t)
				default:
					reply = replyPreview(t)
				}
			}
		}
		v := s.messageView(m, r.userID, reactions[m.ID], reply)
		if r.shared() && m.ClientMessageID != nil {
			id := *m.ClientMessageID
			v.ClientMessageID = &id
		}
		list = append(list, v)
	}
	if err := fillRest(db, r.userID, s.now(), list); err != nil {
		return nil, err
	}
	out := make(messageViews, len(list))
	for _, v := range list {
		out[v.Seq] = v
	}
	return out, nil
}

func withheldPreview(r model.ChatMessage) *dto.ReplyPreview {
	return &dto.ReplyPreview{Seq: r.Seq, SenderID: dto.ID(r.SenderID), Omitted: true, Entities: []dto.Entity{}}
}

type GroupUpdatesPage struct {
	Updates       []dto.GroupUpdate
	Users         []dto.User
	LastUpdateSeq int64
	HasMore       bool
	TooLong       bool
}

func (s *Service) GroupUpdates(ctx context.Context, a Actor, conversationID, after int64, limit int) (*GroupUpdatesPage, error) {
	limit = clampLimit(limit)
	db := s.db.WithContext(ctx)
	v, err := s.readerOf(db, conversationID, a)
	if err != nil {
		return nil, err
	}
	conv, me := &v.conv, &v.me
	page := &GroupUpdatesPage{Updates: []dto.GroupUpdate{}, Users: []dto.User{}, LastUpdateSeq: *conv.LastUpdateSeq}
	if after >= *conv.LastUpdateSeq {
		return page, nil
	}
	var rows []model.ChatConversationUpdate
	if err := db.Where("conversation_id = ? AND update_seq > ?", conv.ID, after).Order("update_seq").Limit(limit + 1).Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 || rows[0].UpdateSeq > after+1 {
		page.TooLong = true
		return page, nil
	}
	if len(rows) > limit {
		rows = rows[:limit]
		page.HasMore = true
	}
	page.Updates, page.Users, err = s.groupUpdateViews(ctx, db, conv.ID, rows,
		groupReader{userID: a.UserID, visibleFrom: me.VisibleFromSeq, clearedThrough: me.ClearedThroughSeq})
	return page, err
}

func (s *Service) groupMember(db *gorm.DB, conversationID, uid int64) (*model.ChatConversation, *model.ChatMember, error) {
	var convs []model.ChatConversation
	if err := db.Where("id = ? AND deleted_at IS NULL", conversationID).Limit(1).Find(&convs).Error; err != nil {
		return nil, nil, err
	}
	if len(convs) == 0 {
		return nil, nil, ErrNotFound
	}
	if convs[0].Kind != model.KindGroup {
		return nil, nil, &InvalidError{Field: "conversation", Reason: "not a group"}
	}
	me, err := s.activeMember(db, conversationID, uid)
	if err != nil {
		return nil, nil, err
	}
	if me.AcceptedAt == nil {
		return nil, nil, ErrNotFound
	}
	return &convs[0], me, nil
}
