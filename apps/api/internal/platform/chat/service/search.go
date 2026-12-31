package service

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/model"
)

const (
	searchesPerMinute = 60
	MediaLink         = "link"
)

type SearchInput struct {
	Query      string
	SenderID   *int64
	ReplyToSeq *int64
	Media      string
	Before     int64
	Limit      int
}

type SearchPage struct {
	Messages   []dto.Message
	Users      []dto.User
	NextBefore int64
}

func likePattern(q string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q) + "%"
}

// SearchMessages walks one conversation from its newest message back.
func (s *Service) SearchMessages(ctx context.Context, a Actor, conversationID int64, in SearchInput) (*SearchPage, error) {
	in.Query = strings.TrimSpace(in.Query)
	if in.Query == "" && in.SenderID == nil && in.ReplyToSeq == nil && in.Media == "" {
		return nil, &InvalidError{Field: "q", Reason: "say what to look for: q, sender_id, reply_to_seq or media"}
	}
	if utf8.RuneCountInString(in.Query) > 100 {
		return nil, &InvalidError{Field: "q", Reason: "at most 100 characters"}
	}
	if err := s.allow(ctx, "search:"+itoa(a.UserID), searchesPerMinute, time.Minute); err != nil {
		return nil, err
	}
	db := s.db.WithContext(ctx)
	me, outside, err := s.memberOrStaff(db, conversationID, a)
	if err != nil {
		return nil, err
	}
	if outside {
		if _, err := s.readerOf(db, conversationID, a); err != nil {
			return nil, err
		}
	}
	if me.AcceptedAt == nil && me.NotificationLevel != nil {
		return nil, notPermitted("accept the invitation to read the group")
	}
	limit := clampLimit(in.Limit)
	q := visibleTo(db, me).Where("kind = ?", model.MessageKindMessage)
	if in.Query != "" {
		q = q.Where("text ILIKE ?", likePattern(in.Query))
	}
	if in.SenderID != nil {
		q = q.Where("sender_id = ?", *in.SenderID)
	}
	if in.ReplyToSeq != nil {
		q = q.Where("reply_to_seq = ?", *in.ReplyToSeq)
	}
	switch in.Media {
	case "":
	case MediaPhoto:
		q = q.Where("media->>'type' = 'photo'")
	case MediaLink:
		q = q.Where(`(context IS NOT NULL OR entities @> '[{"type":"url"}]' OR entities @> '[{"type":"text_link"}]')`)
	default:
		return nil, &InvalidError{Field: "media", Reason: "must be photo or link"}
	}
	if in.Before > 0 {
		q = q.Where("seq < ?", in.Before)
	}
	var rows []model.ChatMessage
	if err := q.Order("seq DESC").Limit(limit + 1).Find(&rows).Error; err != nil {
		return nil, err
	}
	page := &SearchPage{}
	if len(rows) > limit {
		rows = rows[:limit]
		page.NextBefore = rows[limit-1].Seq
	}
	if page.Messages, err = s.hydrateFor(db, me, outside, rows); err != nil {
		return nil, err
	}
	page.Users, err = s.userViews(ctx, messageUserIDs(page.Messages))
	return page, err
}

type ReactorPage struct {
	Items      []dto.Reactor
	Users      []dto.User
	NextCursor string
}

// Reactors lists who reacted to a message, most recent first.
func (s *Service) Reactors(ctx context.Context, a Actor, messageID int64, reaction, cursor string, limit int) (*ReactorPage, error) {
	conversationID, err := s.conversationOfMessage(ctx, messageID)
	if err != nil {
		return nil, err
	}
	db := s.db.WithContext(ctx)
	me, outside, err := s.memberOrStaff(db, conversationID, a)
	if err != nil {
		return nil, err
	}
	if outside {
		if _, err := s.readerOf(db, conversationID, a); err != nil {
			return nil, err
		}
	}
	var seen int64
	if err := visibleTo(db, me).Where("id = ?", messageID).Count(&seen).Error; err != nil {
		return nil, err
	}
	if seen == 0 || me.AcceptedAt == nil && me.NotificationLevel != nil {
		return nil, ErrNotFound
	}
	limit = clampLimit(limit)
	q := db.Where("message_id = ?", messageID)
	if reaction != "" {
		q = q.Where("reaction = ?", reaction)
	}
	if cursor != "" {
		at, uid, err := decodeDialogCursor(cursor)
		if err != nil {
			return nil, err
		}
		q = q.Where("(created_at, user_id) < (?, ?)", at, uid)
	}
	var rows []model.ChatReaction
	if err := q.Order("created_at DESC, user_id DESC").Limit(limit + 1).Find(&rows).Error; err != nil {
		return nil, err
	}
	page := &ReactorPage{}
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1]
		page.NextCursor = itoa(last.CreatedAt.UnixMicro()) + ":" + itoa(last.UserID)
	}
	page.Items = make([]dto.Reactor, len(rows))
	ids := make([]int64, len(rows))
	for i, r := range rows {
		page.Items[i], ids[i] = dto.Reactor{UserID: dto.ID(r.UserID), Reaction: r.Reaction, CreatedAt: r.CreatedAt}, r.UserID
	}
	page.Users, err = s.userViews(ctx, ids)
	return page, err
}
