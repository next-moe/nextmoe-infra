package service

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"time"

	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/model"

	"gorm.io/gorm"
)

const (
	maxForwarded      = 50
	forwardsPerMinute = 10
)

// storedOrigin has no name in it: who wrote the words is looked up when they
// are shown, so a deleted account's name does not live on in forwards.
type storedOrigin struct {
	UserID         int64     `json:"user_id"`
	ConversationID *int64    `json:"conversation_id,omitempty"`
	Seq            *int64    `json:"seq,omitempty"`
	SentAt         time.Time `json:"sent_at"`
}

func originView(o *storedOrigin) *dto.ForwardOrigin {
	if o == nil {
		return nil
	}
	return &dto.ForwardOrigin{UserID: dto.ID(o.UserID), ConversationID: dto.IDPtr(o.ConversationID), Seq: o.Seq, SentAt: o.SentAt}
}

type ForwardInput struct {
	From             int64
	Seqs             []int64
	ClientMessageIDs []string
	Silent           bool
}

type MessagesResult struct {
	Messages []dto.Message
	Users    []dto.User
}

func (s *Service) Forward(ctx context.Context, a Actor, to int64, in ForwardInput) (*MessagesResult, error) {
	seqs := slices.Clone(in.Seqs)
	slices.Sort(seqs)
	seqs = slices.Compact(seqs)
	if len(seqs) == 0 || len(seqs) > maxForwarded || seqs[0] <= 0 {
		return nil, &InvalidError{Field: "seqs", Reason: "must name 1-50 messages"}
	}
	if len(in.ClientMessageIDs) > 0 && len(in.ClientMessageIDs) != len(seqs) {
		return nil, &InvalidError{Field: "client_message_ids", Reason: "must name one for each message"}
	}
	ids := make([]string, len(in.ClientMessageIDs))
	for i, id := range in.ClientMessageIDs {
		if ids[i] = strings.ToLower(id); !uuidPattern.MatchString(ids[i]) {
			return nil, &InvalidError{Field: "client_message_ids", Reason: "must be UUIDs"}
		}
	}
	db := s.db.WithContext(ctx)
	if done, err := s.alreadyForwarded(db, a.UserID, to, ids); err != nil || done != nil {
		if err != nil {
			return nil, err
		}
		return s.messagesResult(ctx, a.UserID, done)
	}
	if err := s.allow(ctx, "forward:"+itoa(a.UserID), forwardsPerMinute, time.Minute); err != nil {
		return nil, err
	}
	batch, err := s.forwardable(db, a, in.From, seqs)
	if err != nil {
		return nil, err
	}
	for i := range batch {
		batch[i].in.Silent = in.Silent
		if len(ids) > 0 {
			batch[i].in.ClientMessageID = &ids[i]
		}
	}
	kind, err := s.conversationKind(ctx, to)
	if err != nil {
		return nil, err
	}
	var sent []model.ChatMessage
	if kind == model.KindGroup {
		sent, err = s.forwardToGroup(ctx, a, to, batch)
	} else {
		sent, err = s.forwardToDirect(ctx, a, to, batch)
	}
	if errors.Is(err, errDuplicateClientID) {
		if sent, err = s.alreadyForwarded(db, a.UserID, to, ids); err == nil && sent == nil {
			err = &InvalidError{Field: "client_message_ids", Reason: "already used for other messages"}
		}
	}
	if err != nil {
		return nil, err
	}
	return s.messagesResult(ctx, a.UserID, sent)
}

func (s *Service) alreadyForwarded(db *gorm.DB, uid, to int64, ids []string) ([]model.ChatMessage, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []model.ChatMessage
	if err := db.Where("sender_id = ? AND client_message_id IN ?", uid, ids).Order("seq").Find(&rows).Error; err != nil || len(rows) == 0 {
		return nil, err
	}
	if len(rows) != len(ids) || slices.ContainsFunc(rows, func(m model.ChatMessage) bool { return m.ConversationID != to }) {
		return nil, &InvalidError{Field: "client_message_ids", Reason: "already used for other messages"}
	}
	return rows, nil
}

func (s *Service) forwardable(db *gorm.DB, a Actor, from int64, seqs []int64) ([]outgoing, error) {
	me, outside, err := s.memberOrStaff(db, from, a)
	if err != nil {
		return nil, err
	}
	if outside {
		if _, err := s.readerOf(db, from, a); err != nil {
			return nil, err
		}
	}
	if me.AcceptedAt == nil && me.NotificationLevel != nil {
		return nil, notPermitted("accept the invitation to read the group")
	}
	var rows []model.ChatMessage
	if err := visibleTo(db, me).Where("seq IN ? AND kind = ?", seqs, model.MessageKindMessage).Order("seq").Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) != len(seqs) {
		return nil, &InvalidError{Field: "seqs", Reason: "names a message that is gone or cannot be forwarded"}
	}
	var polls int64
	if err := db.Model(&model.ChatPoll{}).Where("message_id IN ?", idsOf(rows)).Count(&polls).Error; err != nil {
		return nil, err
	}
	if polls > 0 {
		return nil, notPermitted("a poll cannot be forwarded")
	}
	var public int64
	if err := db.Model(&model.ChatGroup{}).Where("conversation_id = ? AND visibility = ?", from, model.VisibilityPublic).Count(&public).Error; err != nil {
		return nil, err
	}
	albums := map[int64]int64{}
	out := make([]outgoing, len(rows))
	for i, m := range rows {
		o := outgoing{text: m.Text, entities: decodeEntities(m.Entities), media: decodeJSON[dto.Media](m.Media), card: decodeJSON[dto.ContextCard](m.Context)}
		if m.MediaGroupID != nil {
			if albums[*m.MediaGroupID] == 0 {
				albums[*m.MediaGroupID] = newAlbumID()
			}
			o.in.MediaGroupID = ptrTo(albums[*m.MediaGroupID])
		}
		if o.origin = decodeJSON[storedOrigin](m.ForwardOrigin); o.origin == nil {
			o.origin = &storedOrigin{UserID: m.SenderID, SentAt: m.CreatedAt}
			if public > 0 {
				o.origin.ConversationID, o.origin.Seq = &m.ConversationID, &m.Seq
			}
		}
		out[i] = o
	}
	return out, nil
}

func idsOf(rows []model.ChatMessage) []int64 {
	ids := make([]int64, len(rows))
	for i, m := range rows {
		ids[i] = m.ID
	}
	return ids
}

func ptrTo[T any](v T) *T { return &v }

func newAlbumID() int64 {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return int64(binary.BigEndian.Uint64(b[:])>>2) + 1
}

func (s *Service) forwardToGroup(ctx context.Context, a Actor, to int64, batch []outgoing) ([]model.ChatMessage, error) {
	if err := s.allow(ctx, "group-send:"+itoa(to), groupMessagesPerSecond, time.Second); err != nil {
		return nil, err
	}
	var sent []model.ChatMessage
	_, err := s.inGroupIn(ctx, a, to, func(g *groupTx) error {
		sent = nil
		if g.group.SlowModeSeconds > 0 && !g.exempt() && len(batch) > 1 {
			return notPermitted("slow mode lets one message through at a time")
		}
		if err := g.checkSlowMode(); err != nil {
			return err
		}
		for _, o := range batch {
			if err := g.mayWrite(o.media, o.card, o.entities); err != nil {
				return err
			}
			row := o.row(a)
			if err := g.post(row); err != nil {
				if isUniqueViolation(err) {
					return errDuplicateClientID
				}
				return err
			}
			sent = append(sent, *row)
		}
		return g.caughtUp()
	})
	if err == nil {
		s.noteOwnRead(ctx, to, a.UserID, sent[len(sent)-1].Seq)
	}
	return sent, err
}

func (s *Service) forwardToDirect(ctx context.Context, a Actor, to int64, batch []outgoing) ([]model.ChatMessage, error) {
	var (
		sent       []model.ChatMessage
		updates    [][]model.ChatUpdate
		recipients []int64
	)
	err := s.withRetry(ctx, func(tx *gorm.DB) error {
		sent, updates = nil, nil
		conv, members, me, err := lockAsMember(tx, to, a.UserID)
		if err != nil {
			return err
		}
		recipients = memberIDs(members)
		for _, o := range batch {
			extra, err := s.admitSend(ctx, tx, conv, members, me, o.entities, o.media, o.card)
			if err != nil {
				return err
			}
			msg, ups, err := s.appendMessage(tx, conv, members, o.row(a), extra)
			if err != nil {
				if isUniqueViolation(err) {
					return errDuplicateClientID
				}
				return err
			}
			sent, updates = append(sent, *msg), append(updates, ups)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for i, ups := range updates {
		s.publishMessageUpdates(ctx, ups, sent[i], recipients)
	}
	return sent, nil
}

func (s *Service) messagesResult(ctx context.Context, viewer int64, rows []model.ChatMessage) (*MessagesResult, error) {
	views, err := s.hydrate(s.db.WithContext(ctx), viewer, rows)
	if err != nil {
		return nil, err
	}
	users, err := s.userViews(ctx, messageUserIDs(views))
	return &MessagesResult{Messages: views, Users: users}, err
}
