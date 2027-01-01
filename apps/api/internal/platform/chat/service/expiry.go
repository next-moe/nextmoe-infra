package service

import (
	"context"
	"errors"
	"slices"
	"time"

	"api/internal/platform/chat/model"

	"gorm.io/gorm"
)

const expiryBatch = 500

// Seconds: a day, a week, a month.
var messageTTLs = []int32{0, 86400, 604800, 2592000}

func expiresAt(conv *model.ChatConversation, now time.Time) *time.Time {
	if conv.MessageTTLSeconds == nil || *conv.MessageTTLSeconds == 0 {
		return nil
	}
	t := now.Add(time.Duration(*conv.MessageTTLSeconds) * time.Second)
	return &t
}

// SetMessageTTL makes messages sent from now on delete themselves.
func (s *Service) SetMessageTTL(ctx context.Context, a Actor, conversationID int64, seconds int32) error {
	if !slices.Contains(messageTTLs, seconds) {
		return &InvalidError{Field: "seconds", Reason: "must be 0, 86400, 604800 or 2592000"}
	}
	var ttl *int32
	if seconds > 0 {
		ttl = &seconds
	}
	kind, err := s.conversationKind(ctx, conversationID)
	if err != nil {
		return err
	}
	set := map[string]any{"message_ttl_seconds": ttl}
	if kind == model.KindGroup {
		_, err := s.inGroupAs(ctx, a, conversationID, func(g *groupTx) error {
			if err := g.require(RightChangeInfo); err != nil {
				return err
			}
			if sameTTL(g.conv.MessageTTLSeconds, ttl) {
				return nil
			}
			change := settingChange{"message_ttl_seconds", valueOf(g.conv.MessageTTLSeconds), seconds}
			g.conv.MessageTTLSeconds = ttl
			if err := g.tx.Model(&model.ChatConversation{}).Where("id = ?", g.conv.ID).Updates(set).Error; err != nil {
				return err
			}
			if err := g.log(model.AdminGroupChanged, nil, map[string]any{"changes": []settingChange{change}}); err != nil {
				return err
			}
			g.emitSettings(map[string]any{"message_ttl_seconds": seconds})
			return nil
		})
		return err
	}
	var updates []model.ChatUpdate
	if err := s.withRetry(ctx, func(tx *gorm.DB) error {
		conv, members, me, err := lockAsMember(tx, conversationID, a.UserID)
		if err != nil {
			return err
		}
		if me.AcceptedAt == nil {
			return notPermitted("accept the request first")
		}
		if sameTTL(conv.MessageTTLSeconds, ttl) {
			return nil
		}
		if err := tx.Model(&model.ChatConversation{}).Where("id = ?", conv.ID).Updates(set).Error; err != nil {
			return err
		}
		ups := make([]pendingUpdate, len(members))
		for i, m := range members {
			ups[i] = pendingUpdate{userID: m.UserID, kind: model.UpdateConversation, conversationID: conv.ID, data: map[string]any{"message_ttl_seconds": seconds}}
		}
		updates, err = appendUpdates(tx, s.now(), ups)
		return err
	}); err != nil {
		return err
	}
	s.publishUpdates(ctx, updates, nil)
	return nil
}

func sameTTL(a, b *int32) bool { return a == b || a != nil && b != nil && *a == *b }

func (s *Service) EraseExpired(ctx context.Context) (int, error) {
	var rows []struct {
		ConversationID int64 `gorm:"column:conversation_id"`
		Kind           string
	}
	if err := s.db.WithContext(ctx).Raw(`
		SELECT DISTINCT m.conversation_id, c.kind FROM chat_message m JOIN chat_conversation c ON c.id = m.conversation_id AND c.deleted_at IS NULL
		 WHERE m.expires_at <= ? AND m.deleted_at IS NULL`, s.now()).Scan(&rows).Error; err != nil {
		return 0, err
	}
	total := 0
	for _, r := range rows {
		n, err := s.eraseExpiredIn(ctx, r.ConversationID, r.Kind)
		total += n
		if err != nil && !errors.Is(err, ErrNotFound) {
			return total, err
		}
	}
	return total, nil
}

func (s *Service) eraseExpiredIn(ctx context.Context, conversationID int64, kind string) (int, error) {
	due := func(tx *gorm.DB) ([]model.ChatMessage, error) {
		var targets []model.ChatMessage
		err := tx.Where("conversation_id = ? AND expires_at <= ? AND deleted_at IS NULL", conversationID, s.now()).
			Order("seq").Limit(expiryBatch).Find(&targets).Error
		return targets, err
	}
	n := 0
	if kind == model.KindGroup {
		_, err := s.inGroup(ctx, conversationID, 0, func(g *groupTx) error {
			targets, err := due(g.tx)
			if err != nil {
				return err
			}
			n = len(targets)
			_, err = g.erase(targets)
			return err
		})
		return n, err
	}
	var updates []model.ChatUpdate
	if err := s.withRetry(ctx, func(tx *gorm.DB) error {
		conv, err := lockConversation(tx, conversationID)
		if err != nil {
			return err
		}
		members, err := lockMembers(tx, conv.ID)
		if err != nil {
			return err
		}
		targets, err := due(tx)
		if err != nil {
			return err
		}
		n = len(targets)
		updates, err = eraseTx(tx, conv.ID, members, targets, s.now())
		return err
	}); err != nil {
		return 0, err
	}
	s.publishUpdates(ctx, updates, nil)
	return n, nil
}
