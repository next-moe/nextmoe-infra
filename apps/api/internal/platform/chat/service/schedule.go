package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"api/internal/platform/chat/content"
	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/model"

	"gorm.io/gorm"
)

const (
	maxScheduled     = 100
	maxScheduleAhead = 366 * 24 * time.Hour
	scheduleBatch    = 50
	claimHeldFor     = time.Minute
	// How long a message that may not be sent just now, by slow mode or a rate
	// limit, is tried again before it is given up.
	scheduleRetryFor = 15 * time.Minute
)

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

type storedSchedule struct {
	Input SendInput  `json:"input"`
	Hosts []string   `json:"hosts"`
	Media *dto.Media `json:"media,omitempty"`
}

func (s *Service) Schedule(ctx context.Context, a Actor, conversationID int64, in SendInput, at time.Time) (*dto.ScheduledMessage, error) {
	now := s.now()
	if !at.After(now) || at.Sub(now) > maxScheduleAhead {
		return nil, &InvalidError{Field: "send_at", Reason: "must be within the next year"}
	}
	if err := s.mustBeIn(ctx, a, conversationID); err != nil {
		return nil, err
	}
	text, entities, err := content.Normalize(in.Text, in.Entities)
	if err != nil {
		return nil, contentErr(err)
	}
	media, err := s.buildMedia(ctx, in.Media)
	if err != nil {
		return nil, err
	}
	if text == "" && media == nil {
		return nil, &InvalidError{Field: "text", Reason: "a message needs text or media"}
	}
	if _, err := s.buildPoll(text, in); err != nil {
		return nil, err
	}
	if _, err := s.buildContext(a, in.Context); err != nil {
		return nil, err
	}
	in.Text, in.Entities = text, entities
	row := model.ChatScheduledMessage{ConversationID: conversationID, SenderID: a.UserID, Site: a.Site, ClientMessageID: newUUID(),
		Body: jsonOf(storedSchedule{Input: in, Hosts: a.Hosts, Media: media}), SendAt: at.UTC(), CreatedAt: now}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockChatUser(tx, a.UserID, now); err != nil {
			return err
		}
		var waiting int64
		if err := tx.Model(&model.ChatScheduledMessage{}).Where("sender_id = ?", a.UserID).Count(&waiting).Error; err != nil {
			return err
		}
		if waiting >= maxScheduled {
			return notPermitted("a person can have at most 100 messages waiting")
		}
		return tx.Omit("Conversation").Create(&row).Error
	})
	if err != nil {
		return nil, err
	}
	v := s.scheduledView(row)
	return &v, nil
}

func (s *Service) mustBeIn(ctx context.Context, a Actor, conversationID int64) error {
	me, err := s.activeMember(s.db.WithContext(ctx), conversationID, a.UserID)
	if err != nil {
		return err
	}
	if me.AcceptedAt == nil && me.NotificationLevel != nil {
		return ErrNotFound
	}
	_, err = s.conversationKind(ctx, conversationID)
	return err
}

func (s *Service) scheduledView(row model.ChatScheduledMessage) dto.ScheduledMessage {
	v := dto.ScheduledMessage{Object: "scheduled_message", ID: dto.ID(row.ID), ConversationID: dto.ID(row.ConversationID), Entities: []dto.Entity{},
		SendAt: row.SendAt, FailedReason: row.FailedReason, CreatedAt: row.CreatedAt}
	if b := decodeJSON[storedSchedule](row.Body); b != nil {
		v.Text, v.Entities, v.Silent, v.ReplyToSeq, v.Media = b.Input.Text, dto.EntitiesOut(b.Input.Entities), b.Input.Silent, b.Input.ReplyToSeq, b.Media
		v.IsPoll = b.Input.Poll != nil
		if v.Media != nil {
			v.Media.URL = s.mediaURL(*v.Media)
		}
	}
	return v
}

func (s *Service) Scheduled(ctx context.Context, a Actor, conversationID int64) ([]dto.ScheduledMessage, error) {
	var rows []model.ChatScheduledMessage
	if err := s.db.WithContext(ctx).Where("sender_id = ? AND conversation_id = ?", a.UserID, conversationID).Order("send_at, id").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]dto.ScheduledMessage, len(rows))
	for i, r := range rows {
		out[i] = s.scheduledView(r)
	}
	return out, nil
}

func (s *Service) Unschedule(ctx context.Context, a Actor, id int64) error {
	res := s.db.WithContext(ctx).Where("id = ? AND sender_id = ?", id, a.UserID).Delete(&model.ChatScheduledMessage{})
	if res.Error == nil && res.RowsAffected == 0 {
		return ErrNotFound
	}
	return res.Error
}

func (s *Service) SendScheduledNow(ctx context.Context, a Actor, id int64) (*MessageResult, error) {
	var row model.ChatScheduledMessage
	if err := s.db.WithContext(ctx).Where("id = ? AND sender_id = ?", id, a.UserID).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return s.sendScheduled(ctx, row)
}

func (s *Service) sendScheduled(ctx context.Context, row model.ChatScheduledMessage) (*MessageResult, error) {
	b := decodeJSON[storedSchedule](row.Body)
	if b == nil {
		return nil, &InvalidError{Field: "body", Reason: "cannot be read"}
	}
	b.Input.ClientMessageID = &row.ClientMessageID
	res, err := s.Send(ctx, Actor{UserID: row.SenderID, Site: row.Site, Hosts: b.Hosts, Groups: true}, row.ConversationID, b.Input)
	if err != nil {
		return nil, err
	}
	return res, s.db.WithContext(ctx).Delete(&model.ChatScheduledMessage{}, row.ID).Error
}

// SendDue sends what has come due. A claim that was never finished, because
// the process stopped, is taken again; the client id keeps it from being sent
// twice.
func (s *Service) SendDue(ctx context.Context) (int, error) {
	now := s.now()
	var due []model.ChatScheduledMessage
	if err := s.db.WithContext(ctx).Raw(`
		UPDATE chat_scheduled_message SET claimed_at = ? WHERE id IN (
		       SELECT id FROM chat_scheduled_message
		        WHERE send_at <= ? AND failed_reason IS NULL AND (claimed_at IS NULL OR claimed_at < ?)
		        ORDER BY send_at LIMIT ? FOR UPDATE SKIP LOCKED)
		RETURNING *`, now, now, now.Add(-claimHeldFor), scheduleBatch).Scan(&due).Error; err != nil {
		return 0, err
	}
	sent := 0
	for _, row := range due {
		_, err := s.sendScheduled(ctx, row)
		if err == nil {
			sent++
			continue
		}
		var slow *SlowModeError
		var limited *RateLimitError
		if (errors.As(err, &slow) || errors.As(err, &limited)) && now.Sub(row.SendAt) < scheduleRetryFor {
			continue
		}
		reason, permanent := scheduleFailure(err)
		if !permanent && now.Sub(row.SendAt) < scheduleRetryFor {
			slog.Warn("chat scheduled message", "id", row.ID, "err", err)
			continue
		}
		if err := s.db.WithContext(ctx).Model(&model.ChatScheduledMessage{}).Where("id = ?", row.ID).
			Updates(map[string]any{"failed_reason": reason, "claimed_at": nil}).Error; err != nil {
			return sent, err
		}
	}
	return sent, nil
}

func scheduleFailure(err error) (string, bool) {
	var invalid *InvalidError
	var refusing *NotAcceptingError
	switch {
	case errors.Is(err, ErrNotFound):
		return "not_in_conversation", true
	case errors.Is(err, ErrBlocked):
		return "blocked", true
	case errors.Is(err, ErrRestricted):
		return "restricted", true
	case errors.Is(err, ErrGroupSuspended):
		return "group_suspended", true
	case errors.As(err, &refusing), errors.Is(err, ErrRequestLimit), errors.Is(err, ErrNotPermitted):
		return "not_permitted", true
	case errors.As(err, &invalid):
		return "invalid", true
	}
	return "failed", false
}
