package service

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"api/internal/platform/chat/content"
	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// mayWrite answers whether the caller may put this content into the group now.
func (g *groupTx) mayWrite(media *dto.Media, card *dto.ContextCard, entities []content.Entity) error {
	if err := g.writable(); err != nil {
		return err
	}
	if !g.staff && g.me.RestrictedUntil != nil && g.me.RestrictedUntil.After(g.now) {
		return ErrRestricted
	}
	if g.exempt() {
		return nil
	}
	photo := media != nil && media.Type != MediaSticker
	link := card != nil || content.HasLink(entities)
	switch {
	case !g.group.MembersCanSend:
		return notPermitted("members cannot send in this group")
	case photo && !g.group.MembersCanSendMedia:
		return notPermitted("members cannot send photos in this group")
	case link && !g.group.MembersCanSendLinks:
		return notPermitted("members cannot send links in this group")
	case (photo || link) && g.group.NewMemberLimits && g.now.Sub(g.me.JoinedAt) < newMemberPeriod:
		return notPermitted("new members cannot send photos or links in their first 10 minutes in this group")
	}
	return nil
}

func (g *groupTx) checkSlowMode() error {
	if g.staff {
		return nil
	}
	if at := nextSendAt(*g.me, *g.group); at != nil && at.After(g.now) {
		return &SlowModeError{RetryAfter: at.Sub(g.now)}
	}
	return nil
}

func nextSendAt(me model.ChatMember, g model.ChatGroup) *time.Time {
	if g.SlowModeSeconds == 0 || me.LastSentAt == nil || isAdmin(&me) {
		return nil
	}
	at := me.LastSentAt.Add(time.Duration(g.SlowModeSeconds) * time.Second)
	return &at
}

func (s *Service) sendGroup(ctx context.Context, a Actor, conversationID int64, o outgoing) (*MessageResult, error) {
	if err := s.allow(ctx, "group-send:"+itoa(conversationID), groupMessagesPerSecond, time.Second); err != nil {
		return nil, err
	}
	mentioned := content.MentionedUserIDs(o.entities)
	if len(mentioned) > maxGroupMentions {
		return nil, &InvalidError{Field: "entities", Reason: "a group message can mention at most 20 people"}
	}
	silenced, err := s.blockersAmong(ctx, conversationID, a.UserID, mentioned, o.in.ReplyToSeq)
	if err != nil {
		return nil, err
	}
	var msg *model.ChatMessage
	_, err = s.inGroupIn(ctx, a, conversationID, func(g *groupTx) error {
		// The first attempt may have committed while this one waited for the
		// group: slow mode must not answer for a message that was delivered.
		if first, err := s.existingByClientID(g.tx, a.UserID, o.in.ClientMessageID); err != nil {
			return err
		} else if first != nil {
			return errDuplicateClientID
		}
		if err := g.mayWrite(o.media, o.card, o.entities); err != nil {
			return err
		}
		if err := g.checkSlowMode(); err != nil {
			return err
		}
		if err := g.checkMentions(mentioned); err != nil {
			return err
		}
		msg = o.row(a)
		target, err := attachReply(g.tx, g.conv.ID, g.me.VisibleFromSeq, o.in, msg)
		if err != nil {
			return err
		}
		if err := g.post(msg); err != nil {
			if isUniqueViolation(err) && o.in.ClientMessageID != nil {
				return errDuplicateClientID
			}
			return err
		}
		if err := attachPoll(g.tx, msg, o.poll); err != nil {
			return err
		}
		if err := g.caughtUp(); err != nil {
			return err
		}
		to := slices.Clone(mentioned)
		if target != nil {
			to = append(to, target.SenderID)
		}
		slices.Sort(to)
		to = slices.DeleteFunc(slices.Compact(to), func(id int64) bool { return id == a.UserID || silenced[id] })
		return g.recordMentions(msg.Seq, to)
	})
	if errors.Is(err, errDuplicateClientID) {
		return s.firstAttempt(ctx, a, conversationID, *o.in.ClientMessageID)
	}
	if err != nil {
		return nil, err
	}
	s.noteOwnRead(ctx, conversationID, a.UserID, msg.Seq)
	return s.messageResult(ctx, a.UserID, *msg)
}

// caughtUp: whoever sends has read everything before it.
func (g *groupTx) caughtUp() error {
	if err := g.tx.Model(&model.ChatMember{}).Where("conversation_id = ? AND user_id = ?", g.conv.ID, g.me.UserID).
		Updates(map[string]any{"last_read_seq": g.conv.LastSeq, "marked_unread": false, "last_sent_at": g.now, "updated_at": g.now}).Error; err != nil {
		return err
	}
	return g.tx.Where("user_id = ? AND conversation_id = ?", g.me.UserID, g.conv.ID).Delete(&model.ChatUnreadMention{}).Error
}

func (s *Service) noteOwnRead(ctx context.Context, conversationID, uid, seq int64) {
	if _, err := s.advanceGroupRead(ctx, conversationID, uid, seq); err != nil {
		slog.Warn("chat group read position", "conversation_id", conversationID, "err", err)
	}
}

func (s *Service) blockersAmong(ctx context.Context, conversationID, uid int64, mentioned []int64, replyTo *int64) (map[int64]bool, error) {
	among := slices.Clone(mentioned)
	if replyTo != nil {
		var senders []int64
		if err := s.db.WithContext(ctx).Model(&model.ChatMessage{}).Where("conversation_id = ? AND seq = ?", conversationID, *replyTo).
			Pluck("sender_id", &senders).Error; err != nil {
			return nil, err
		}
		among = append(among, senders...)
	}
	if len(among) == 0 || s.rel == nil {
		return nil, nil
	}
	return s.rel.BlockersOf(ctx, uid, among)
}

func (g *groupTx) checkMentions(uids []int64) error {
	members, err := g.activeAmong(uids)
	if err != nil {
		return err
	}
	for _, id := range uids {
		if !slices.Contains(members, id) {
			return &InvalidError{Field: "entities", Reason: "a mention names someone outside the conversation"}
		}
	}
	return nil
}

func (g *groupTx) activeAmong(uids []int64) ([]int64, error) {
	if len(uids) == 0 {
		return nil, nil
	}
	var in []int64
	err := g.tx.Model(&model.ChatMember{}).
		Where("conversation_id = ? AND user_id IN ? AND left_at IS NULL AND accepted_at IS NOT NULL", g.conv.ID, uids).
		Order("user_id").Pluck("user_id", &in).Error
	return in, err
}

func (g *groupTx) recordMentions(seq int64, uids []int64) error {
	uids, err := g.activeAmong(uids)
	if err != nil || len(uids) == 0 {
		return err
	}
	rows := make([]model.ChatUnreadMention, len(uids))
	for i, id := range uids {
		rows[i] = model.ChatUnreadMention{UserID: id, ConversationID: g.conv.ID, Seq: seq}
	}
	if err := g.tx.Clauses(onConflictNothing).Create(&rows).Error; err != nil {
		return err
	}
	return g.notifyMentions(uids, map[string]any{"seq": seq})
}

func (g *groupTx) notifyMentions(uids []int64, extra map[string]any) error {
	type row struct {
		UserID int64 `gorm:"column:user_id"`
		N      int32 `gorm:"column:n"`
	}
	var rows []row
	if err := g.tx.Raw(`SELECT user_id, count(*) AS n FROM chat_unread_mention WHERE conversation_id = ? AND user_id IN ? GROUP BY user_id`,
		g.conv.ID, uids).Scan(&rows).Error; err != nil {
		return err
	}
	counts := map[int64]int32{}
	for _, r := range rows {
		counts[r.UserID] = r.N
	}
	for _, id := range uids {
		data := map[string]any{"unread_mention_count": counts[id]}
		for k, v := range extra {
			data[k] = v
		}
		g.notify(id, model.UpdateMention, data)
	}
	return nil
}

func (s *Service) editGroup(ctx context.Context, a Actor, conversationID, messageID int64, text string, entities []content.Entity) (*MessageResult, error) {
	mentioned := content.MentionedUserIDs(entities)
	if len(mentioned) > maxGroupMentions {
		return nil, &InvalidError{Field: "entities", Reason: "a group message can mention at most 20 people"}
	}
	var msg model.ChatMessage
	_, err := s.inGroupIn(ctx, a, conversationID, func(g *groupTx) error {
		var err error
		if msg, err = editable(g.tx, messageID, a.UserID, text, g.now); err != nil {
			return err
		}
		if err := g.mayWrite(nil, nil, entities); err != nil {
			return err
		}
		if err := g.checkMentions(mentioned); err != nil {
			return err
		}
		if err := applyEdit(g.tx, &msg, text, entities, g.now); err != nil {
			return err
		}
		g.emit(model.UpdateEditMessage, map[string]any{"seq": msg.Seq})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.messageResult(ctx, a.UserID, msg)
}

func (g *groupTx) erase(targets []model.ChatMessage) ([]int64, error) {
	if len(targets) == 0 {
		return []int64{}, nil
	}
	seqs, stripped, err := eraseRows(g.tx, g.conv.ID, targets, g.now)
	if err != nil {
		return nil, err
	}
	return seqs, g.afterErase(seqs, stripped)
}

func (g *groupTx) afterErase(seqs, stripped []int64) error {
	if len(seqs) == 0 {
		return nil
	}
	var mentioned []int64
	for part := range slices.Chunk(seqs, idsPerStatement) {
		var uids []int64
		if err := g.tx.Raw(`DELETE FROM chat_unread_mention WHERE conversation_id = ? AND seq IN ? RETURNING user_id`, g.conv.ID, part).
			Scan(&uids).Error; err != nil {
			return err
		}
		mentioned = append(mentioned, uids...)
	}
	for part := range slices.Chunk(seqs, maxSeqsPerCall) {
		g.emit(model.UpdateDeleteMessages, map[string]any{"seqs": part})
	}
	for _, seq := range stripped {
		g.emit(model.UpdateEditMessage, map[string]any{"seq": seq})
	}
	if len(mentioned) == 0 {
		return nil
	}
	slices.Sort(mentioned)
	return g.notifyMentions(slices.Compact(mentioned), nil)
}

func (s *Service) deleteGroupMessages(ctx context.Context, a Actor, conversationID int64, seqs []int64) ([]int64, error) {
	var done []int64
	_, err := s.inGroupAs(ctx, a, conversationID, func(g *groupTx) error {
		if err := cmp.Or(g.writable(), g.readable()); err != nil {
			return err
		}
		var targets []model.ChatMessage
		if err := g.tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("conversation_id = ? AND seq IN ? AND deleted_at IS NULL AND seq >= ?", g.conv.ID, seqs, g.me.VisibleFromSeq).
			Order("seq").Find(&targets).Error; err != nil {
			return err
		}
		others := map[int64][]int64{}
		for _, t := range targets {
			if t.Kind != model.MessageKindMessage && !g.may(RightDeleteMessages) {
				return notPermitted("only administrators can delete a service message")
			}
			if t.SenderID != a.UserID {
				if !g.may(RightDeleteMessages) {
					return notPermitted("only administrators can delete someone else's message")
				}
				others[t.SenderID] = append(others[t.SenderID], t.Seq)
			}
		}
		for sender, of := range others {
			if err := g.log(model.AdminMessagesDeleted, &sender, map[string]any{"seqs": of}); err != nil {
				return err
			}
		}
		var err error
		done, err = g.erase(targets)
		return err
	})
	return done, err
}

func (s *Service) reactInGroup(ctx context.Context, a Actor, conversationID, messageID int64, reaction *string) ([]dto.ReactionCount, error) {
	if err := s.allow(ctx, "group-react:"+itoa(a.UserID), groupReactsPerMinute, time.Minute); err != nil {
		return nil, err
	}
	_, err := s.inGroupIn(ctx, a, conversationID, func(g *groupTx) error {
		if err := g.writable(); err != nil {
			return err
		}
		if reaction != nil && !g.exempt() {
			if g.me.RestrictedUntil != nil && g.me.RestrictedUntil.After(g.now) {
				return ErrRestricted
			}
			if !g.group.MembersCanReact {
				return notPermitted("members cannot react in this group")
			}
		}
		var msg model.ChatMessage
		if err := g.tx.Where("id = ? AND deleted_at IS NULL AND seq >= ?", messageID, g.me.VisibleFromSeq).Take(&msg).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if msg.Kind != model.MessageKindMessage {
			return &InvalidError{Field: "message", Reason: "service messages take no reactions"}
		}
		changed, err := setReaction(g.tx, msg.ID, a.UserID, reaction, g.now)
		if err != nil || !changed {
			return err
		}
		g.emit(model.UpdateMessageReactions, map[string]any{"seq": msg.Seq, "user_id": dto.ID(a.UserID), "reaction": reaction})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.reactionsOf(ctx, a.UserID, messageID)
}

func (s *Service) pinInGroup(ctx context.Context, a Actor, conversationID, seq int64, pinned bool) error {
	_, err := s.inGroupAs(ctx, a, conversationID, func(g *groupTx) error {
		if err := cmp.Or(g.writable(), g.readable()); err != nil {
			return err
		}
		if !g.may(RightPin) && !g.group.MembersCanPin {
			return notPermitted("members cannot pin in this group")
		}
		var target model.ChatMessage
		if err := g.tx.Where("conversation_id = ? AND seq = ? AND deleted_at IS NULL AND kind = ? AND seq >= ?", g.conv.ID, seq, model.MessageKindMessage, g.me.VisibleFromSeq).
			Take(&target).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if (target.PinnedAt != nil) == pinned {
			return nil
		}
		var at *time.Time
		action := model.AdminMessageUnpinned
		if pinned {
			at, action = &g.now, model.AdminMessagePinned
		}
		if err := g.tx.Model(&model.ChatMessage{}).Where("id = ?", target.ID).Update("pinned_at", at).Error; err != nil {
			return err
		}
		if err := g.log(action, nil, map[string]any{"seq": seq}); err != nil {
			return err
		}
		g.emit(model.UpdatePinnedMessages, map[string]any{"seqs": []int64{seq}, "pinned": pinned})
		if !pinned {
			return nil
		}
		return g.postAction(a.UserID, a.Site, storedAction{Type: "message_pinned", Seq: &seq})
	})
	return err
}

func (s *Service) typingInGroup(ctx context.Context, a Actor, conversationID int64) error {
	conv, _, err := s.groupMember(s.db.WithContext(ctx), conversationID, a.UserID)
	if err != nil {
		return err
	}
	if s.pub == nil || !groupFeatures(conv.MemberCount).Typing || s.allow(ctx, typingKey(a.UserID, conversationID), 1, typingWindow) != nil {
		return nil
	}
	s.pub.PublishGroup(ctx, conversationID, typingEvent(a.UserID, conversationID))
	return nil
}
