package service

import (
	"context"
	"errors"
	"time"

	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/model"

	"gorm.io/gorm"
)

// Unlike Telegram, which keeps a deleted account's messages with the people
// it talked to, every message the account sent is deleted for everyone: the
// rule community applies to its posts, and what App Store account deletion
// requires.
func (s *Service) PurgeAccount(ctx context.Context, uid int64) error {
	var convIDs []int64
	if err := s.db.WithContext(ctx).Model(&model.ChatMember{}).
		Where("user_id = ?", uid).Order("conversation_id").Pluck("conversation_id", &convIDs).Error; err != nil {
		return err
	}
	for _, id := range convIDs {
		if err := s.purgeFromConversation(ctx, id, uid); err != nil {
			return err
		}
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", uid).Delete(&model.ChatHiddenMessage{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", uid).Delete(&model.ChatReaction{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", uid).Delete(&model.ChatPollVote{}).Error; err != nil {
			return err
		}
		if err := tx.Where("sender_id = ?", uid).Delete(&model.ChatScheduledMessage{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", uid).Delete(&model.ChatUpdate{}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.ChatReport{}).Where("reported_user_id = ? OR reporter_id = ?", uid, uid).
			Updates(map[string]any{"snapshot": jsonOf(map[string]any{"erased": true}), "note": nil}).Error; err != nil {
			return err
		}
		if err := scrubReportSnapshots(tx, uid); err != nil {
			return err
		}
		if err := purgeGroupTraces(tx, uid); err != nil {
			return err
		}
		return tx.Where("user_id = ?", uid).Delete(&model.ChatUser{}).Error
	})
}

func dropPollsOfDeleted(tx *gorm.DB, conversationID int64) error {
	for _, table := range []string{"chat_poll_vote", "chat_poll"} {
		if err := tx.Exec(`DELETE FROM `+table+` p USING chat_message x
			WHERE p.message_id = x.id AND x.conversation_id = ? AND x.deleted_at IS NOT NULL`, conversationID).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) purgeFromConversation(ctx context.Context, conversationID, uid int64) error {
	switch kind, err := s.conversationKind(ctx, conversationID); {
	case errors.Is(err, ErrNotFound):
		return nil
	case err != nil:
		return err
	case kind == model.KindGroup:
		return s.purgeFromGroup(ctx, conversationID, uid)
	}
	var (
		updates []model.ChatUpdate
		deleted []int64
	)
	err := s.withRetry(ctx, func(tx *gorm.DB) error {
		conv, err := lockConversation(tx, conversationID)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		members, err := lockMembers(tx, conv.ID)
		if err != nil {
			return err
		}
		now := s.now()
		deleted = deleted[:0]
		if err := tx.Raw(`
			UPDATE chat_message SET deleted_at = ?, text = '', entities = NULL, media = NULL,
			       reply_quote = NULL, context = NULL, forward_origin = NULL, pinned_at = NULL
			 WHERE conversation_id = ? AND sender_id = ? AND deleted_at IS NULL
			RETURNING seq`, now, conv.ID, uid).Scan(&deleted).Error; err != nil {
			return err
		}
		if err := tx.Exec(`DELETE FROM chat_reaction r USING chat_message x
			WHERE r.message_id = x.id AND x.conversation_id = ? AND (r.user_id = ? OR x.deleted_at IS NOT NULL)`, conv.ID, uid).Error; err != nil {
			return err
		}
		if err := dropPollsOfDeleted(tx, conv.ID); err != nil {
			return err
		}
		stripped, err := stripQuotesTx(tx, conv.ID, deleted)
		if err != nil {
			return err
		}
		var others []int64
		for _, m := range members {
			if m.UserID != uid {
				others = append(others, m.UserID)
			}
		}
		if len(others) == 0 {
			return tx.Delete(&model.ChatConversation{}, conv.ID).Error
		}
		if err := tx.Model(&model.ChatMember{}).Where("conversation_id = ? AND user_id = ?", conv.ID, uid).
			Updates(map[string]any{"left_at": gorm.Expr("coalesce(left_at, ?)", now), "draft": nil, "pinned_rank": nil, "updated_at": now}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.ChatConversation{}).Where("id = ?", conv.ID).
			Updates(map[string]any{"member_count": len(others), "updated_at": now}).Error; err != nil {
			return err
		}
		if _, err := recountUnread(tx, conv.ID, others, now); err != nil {
			return err
		}
		var remaining []model.ChatMember
		for _, m := range members {
			if m.UserID != uid {
				remaining = append(remaining, m)
			}
		}
		ups := quoteEditUpdates(conv.ID, remaining, stripped)
		for _, id := range others {
			if len(deleted) > 0 {
				ups = append(ups, pendingUpdate{userID: id, kind: model.UpdateDeleteMessages, conversationID: conv.ID, data: map[string]any{"seqs": deleted}})
			}
			if findMember(members, uid) != nil {
				ups = append(ups, pendingUpdate{userID: id, kind: model.UpdateMember, conversationID: conv.ID, data: map[string]any{"user_id": dto.ID(uid), "action": "deleted"}})
			}
		}
		updates, err = appendUpdates(tx, now, ups)
		return err
	})
	if err != nil {
		return err
	}
	s.publishUpdates(ctx, updates, nil)
	return nil
}

func (s *Service) PruneUpdates(ctx context.Context) (int64, error) {
	return s.pruneOlder(ctx, "chat_update", s.now().Add(-updateRetention))
}

func (s *Service) pruneOlder(ctx context.Context, table string, cutoff time.Time) (int64, error) {
	var total int64
	for {
		res := s.db.WithContext(ctx).Exec(`
			DELETE FROM `+table+` WHERE ctid IN (
			    SELECT ctid FROM `+table+` WHERE created_at < ? LIMIT 5000)`, cutoff)
		if res.Error != nil {
			return total, res.Error
		}
		total += res.RowsAffected
		if res.RowsAffected < 5000 {
			return total, nil
		}
		select {
		case <-ctx.Done():
			return total, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}
