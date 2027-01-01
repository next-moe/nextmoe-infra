package service

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"api/internal/platform/chat/content"
	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/model"

	"gorm.io/gorm"
)

const (
	dissolveBatch = 500
	eraseBatch    = 5000

	groupEditsPerWindow  = 60
	memberEditsPerWindow = 10
	groupEditWindow      = 10 * time.Minute
)

type GroupInput struct {
	Title                *string
	About                *string
	PhotoImageHash       *string
	Visibility           *string
	Handle               *string
	JoinRequiresApproval *bool
	HistoryVisible       *bool
	NewMemberLimits      *bool
	SlowModeSeconds      *int32

	CanSend, CanSendMedia, CanSendLinks, CanReact, CanInvite, CanPin, CanEditInfo, CanEditTag *bool
}

func (in GroupInput) infoOnly() bool {
	in.Title, in.About, in.PhotoImageHash = nil, nil, nil
	return in == GroupInput{}
}

func cleanTitle(raw string) (string, error) {
	t := strings.Join(strings.Fields(raw), " ")
	if n := content.UTF16Len(t); n < 1 || n > 128 {
		return "", &InvalidError{Field: "title", Reason: "must be 1-128 characters"}
	}
	return t, nil
}

func (s *Service) checkGroupPhoto(ctx context.Context, hash *string) error {
	if hash == nil || *hash == "" {
		return nil
	}
	_, err := s.buildMedia(ctx, &MediaInput{Type: MediaPhoto, ImageHash: *hash})
	if ie, ok := err.(*InvalidError); ok {
		ie.Field = "photo_image_hash"
	}
	return err
}

// apply checks and stores the changed settings, and returns what to tell the
// members: the changed fields of the conversation, and its group part whole.
func (g *groupTx) apply(s *Service, a Actor, in GroupInput) (map[string]any, []settingChange, error) {
	var changes []settingChange
	conv, told := map[string]any{}, map[string]any{}
	if in.Title != nil {
		t, err := cleanTitle(*in.Title)
		if err != nil {
			return nil, nil, err
		}
		if g.conv.Title == nil || *g.conv.Title != t {
			changes = append(changes, settingChange{"title", g.conv.Title, t})
			g.conv.Title = &t
			conv["title"], told["title"] = t, t
		}
	}
	if in.About != nil {
		about := strings.TrimSpace(*in.About)
		if content.UTF16Len(about) > 255 {
			return nil, nil, &InvalidError{Field: "about", Reason: "at most 255 characters"}
		}
		if about != valueOf(g.conv.About) {
			was := g.conv.About
			g.conv.About = nil
			if about != "" {
				g.conv.About = &about
			}
			changes = append(changes, settingChange{"about", was, g.conv.About})
			conv["about"], told["about"] = g.conv.About, g.conv.About
		}
	}
	if in.PhotoImageHash != nil && *in.PhotoImageHash != valueOf(g.conv.PhotoImageHash) {
		had := g.conv.PhotoImageHash != nil
		g.conv.PhotoImageHash = nil
		if *in.PhotoImageHash != "" {
			g.conv.PhotoImageHash = in.PhotoImageHash
		}
		changes = append(changes, settingChange{"photo", had, g.conv.PhotoImageHash != nil})
		conv["photo_image_hash"], told["photo_image_hash"] = g.conv.PhotoImageHash, g.conv.PhotoImageHash
		told["photo_url"] = s.photoURL(*g.conv)
	}
	before := *g.group
	if in.CanEditTag != nil {
		g.group.MembersCanEditTag = in.CanEditTag
	}
	if in.Visibility != nil {
		if *in.Visibility != model.VisibilityPrivate && *in.Visibility != model.VisibilityPublic {
			return nil, nil, &InvalidError{Field: "visibility", Reason: "must be private or public"}
		}
		g.group.Visibility = *in.Visibility
	}
	if err := g.setHandle(a, in.Handle); err != nil {
		return nil, nil, err
	}
	if in.SlowModeSeconds != nil {
		if !slices.Contains(slowModeSteps, *in.SlowModeSeconds) {
			return nil, nil, &InvalidError{Field: "slow_mode_seconds", Reason: "must be 0, 5, 10, 30, 60, 300, 900 or 3600"}
		}
		g.group.SlowModeSeconds = *in.SlowModeSeconds
	}
	for _, f := range []struct {
		to   *bool
		from *bool
	}{
		{&g.group.JoinRequiresApproval, in.JoinRequiresApproval}, {&g.group.HistoryVisibleToNewMembers, in.HistoryVisible},
		{&g.group.NewMemberLimits, in.NewMemberLimits}, {&g.group.MembersCanSend, in.CanSend},
		{&g.group.MembersCanSendMedia, in.CanSendMedia}, {&g.group.MembersCanSendLinks, in.CanSendLinks},
		{&g.group.MembersCanReact, in.CanReact}, {&g.group.MembersCanInvite, in.CanInvite},
		{&g.group.MembersCanPin, in.CanPin}, {&g.group.MembersCanEditInfo, in.CanEditInfo},
	} {
		if f.from != nil {
			*f.to = *f.from
		}
	}
	if len(conv) > 0 {
		if err := g.tx.Model(&model.ChatConversation{}).Where("id = ?", g.conv.ID).Updates(conv).Error; err != nil {
			return nil, nil, err
		}
	}
	if of := groupChanges(before, *g.group); len(of) > 0 {
		changes = append(changes, of...)
		g.group.UpdatedAt = g.now
		if err := g.tx.Omit("Conversation").Save(g.group).Error; err != nil {
			if isUniqueViolation(err) {
				return nil, nil, ErrHandleTaken
			}
			return nil, nil, err
		}
		told["group"] = true
	}
	return told, changes, nil
}

func (g *groupTx) emitSettings(told map[string]any) {
	if told["group"] != nil {
		told["group"] = g.nextView()
	}
	g.emit(model.UpdateConversation, told)
}

func (s *Service) CreateGroup(ctx context.Context, a Actor, in GroupInput, memberIDs []int64) (*ConversationResult, []InviteResult, error) {
	if !a.MayCreateGroups {
		return nil, nil, notPermitted("the caller may not create groups")
	}
	if in.Title == nil {
		return nil, nil, &InvalidError{Field: "title", Reason: "must be 1-128 characters"}
	}
	ids, err := checkUserIDs(memberIDs)
	if err != nil {
		return nil, nil, err
	}
	ids = slices.DeleteFunc(ids, func(id int64) bool { return id == a.UserID })
	if len(ids) > 0 {
		if err := s.allowInvite(ctx, a.UserID); err != nil {
			return nil, nil, err
		}
	}
	if err := s.checkGroupPhoto(ctx, in.PhotoImageHash); err != nil {
		return nil, nil, err
	}
	status, err := s.sortInvitees(ctx, a.UserID, ids)
	if err != nil {
		return nil, nil, err
	}
	var (
		g        *groupTx
		personal []model.ChatUpdate
		invited  []InviteResult
	)
	err = s.withRetry(ctx, func(tx *gorm.DB) error {
		now := s.now()
		if err := roomToOwn(tx, a.UserID, now); err != nil {
			return err
		}
		conv := &model.ChatConversation{Kind: model.KindGroup, CreatorID: a.UserID, OriginSite: a.Site,
			LastUpdateSeq: new(int64), MaxVisibleFromSeq: new(int64), CreatedAt: now, UpdatedAt: now}
		*conv.MaxVisibleFromSeq = 1
		if err := tx.Create(conv).Error; err != nil {
			return err
		}
		g = &groupTx{tx: tx, now: now, conv: conv, group: &model.ChatGroup{
			ConversationID: conv.ID, Visibility: model.VisibilityPrivate, HistoryVisibleToNewMembers: true, NewMemberLimits: true,
			MembersCanSend: true, MembersCanSendMedia: true, MembersCanSendLinks: true, MembersCanReact: true, UpdatedAt: now,
		}}
		if err := tx.Omit("Conversation").Create(g.group).Error; err != nil {
			return err
		}
		if _, _, err := g.apply(s, a, in); err != nil {
			return err
		}
		if err := g.seat(a.UserID, model.RoleOwner, true); err != nil {
			return err
		}
		conv.MemberCount = 1
		if g.me, err = g.member(a.UserID); err != nil {
			return err
		}
		g.subscribe = append(g.subscribe, a.UserID)
		g.notify(a.UserID, model.UpdateGroupJoined, map[string]any{"accepted": true, "by_user_id": dto.ID(a.UserID)})
		if err := g.postAction(a.UserID, a.Site, storedAction{Type: "group_created", Title: conv.Title}); err != nil {
			return err
		}
		if invited, err = g.bring(s, ctx, a, ids, status); err != nil {
			return err
		}
		personal, err = g.flush()
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	s.announce(ctx, g, personal)
	a.Groups = true
	res, err := s.Conversation(ctx, a, g.conv.ID)
	return res, invited, err
}

func (s *Service) UpdateGroup(ctx context.Context, a Actor, conversationID int64, in GroupInput) (*ConversationResult, error) {
	if in == (GroupInput{}) {
		return nil, &InvalidError{Field: "body", Reason: "changes nothing"}
	}
	if err := s.allow(ctx, "group-edit:"+itoa(a.UserID), groupEditsPerWindow, groupEditWindow); err != nil {
		return nil, err
	}
	if err := s.checkGroupPhoto(ctx, in.PhotoImageHash); err != nil {
		return nil, err
	}
	_, err := s.inGroupAs(ctx, a, conversationID, func(g *groupTx) error {
		if err := g.writable(); err != nil {
			return err
		}
		if !g.may(RightChangeInfo) && !(g.group.MembersCanEditInfo && in.infoOnly()) {
			return notPermitted("only the group's owner and administrators can do this")
		}
		if !g.staff && g.me.RestrictedUntil != nil && g.me.RestrictedUntil.After(g.now) {
			return ErrRestricted
		}
		if !g.exempt() {
			if err := s.allow(ctx, "group-member-edit:"+itoa(a.UserID), memberEditsPerWindow, groupEditWindow); err != nil {
				return err
			}
		}
		if in.Visibility != nil && *in.Visibility != g.group.Visibility && !g.commands() {
			return notPermitted("only the owner can make a group public or private")
		}
		if in.Handle != nil && !strings.EqualFold(*in.Handle, valueOf(g.group.Handle)) && !g.commands() {
			return notPermitted("only the owner can choose the group's address")
		}
		told, changes, err := g.apply(s, a, in)
		if err != nil || len(changes) == 0 {
			return err
		}
		if err := g.log(model.AdminGroupChanged, nil, map[string]any{"changes": changes}); err != nil {
			return err
		}
		if t, ok := told["title"].(string); ok {
			if err := g.postAction(a.UserID, a.Site, storedAction{Type: "title_changed", Title: &t}); err != nil {
				return err
			}
		}
		if _, ok := told["photo_image_hash"]; ok {
			if err := g.postAction(a.UserID, a.Site, storedAction{Type: "photo_changed"}); err != nil {
				return err
			}
		}
		g.emitSettings(told)
		return nil
	})
	if err != nil {
		return nil, err
	}
	a.Groups = true
	return s.Conversation(ctx, a, conversationID)
}

func (s *Service) DissolveGroup(ctx context.Context, a Actor, conversationID int64) error {
	_, err := s.inGroupAs(ctx, a, conversationID, func(g *groupTx) error {
		if !g.commands() {
			return notPermitted("only the group's owner can do this")
		}
		if g.me.Role != model.RoleOwner {
			slog.Info("chat group dissolved by a site administrator", "conversation_id", g.conv.ID, "title", *g.conv.Title, "by", a.UserID)
		}
		g.emit(model.UpdateConversation, map[string]any{"deleted": true})
		return g.tx.Model(&model.ChatConversation{}).Where("id = ?", g.conv.ID).Update("deleted_at", g.now).Error
	})
	if err != nil {
		return err
	}
	s.background(func(ctx context.Context) error { return s.finishDissolving(ctx, conversationID) })
	return nil
}

func (s *Service) background(fn func(ctx context.Context) error) {
	s.bg.Add(1)
	go func() {
		defer s.bg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		if err := fn(ctx); err != nil {
			slog.Error("chat background work", "err", err)
		}
	}()
}

// WaitBackground returns once the work started behind finished requests is done.
func (s *Service) WaitBackground() { s.bg.Wait() }

// FinishDissolved picks up groups the process stopped in the middle of.
func (s *Service) FinishDissolved(ctx context.Context) error {
	var ids []int64
	if err := s.db.WithContext(ctx).Raw(`
		SELECT id FROM chat_conversation WHERE kind = 'group' AND deleted_at IS NOT NULL`).Scan(&ids).Error; err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.finishDissolving(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) finishDissolving(ctx context.Context, conversationID int64) error {
	for {
		var (
			gone     []int64
			personal []model.ChatUpdate
		)
		err := s.withRetry(ctx, func(tx *gorm.DB) error {
			now := s.now()
			gone = nil
			if err := tx.Raw(`
				UPDATE chat_member SET left_at = ?, draft = NULL, pinned_rank = NULL, updated_at = ?
				 WHERE conversation_id = ? AND user_id IN (
				       SELECT user_id FROM chat_member WHERE conversation_id = ? AND left_at IS NULL ORDER BY user_id LIMIT ?)
				RETURNING user_id`, now, now, conversationID, conversationID, dissolveBatch).Scan(&gone).Error; err != nil {
				return err
			}
			ups := make([]pendingUpdate, len(gone))
			for i, id := range gone {
				ups[i] = pendingUpdate{userID: id, kind: model.UpdateGroupLeft, conversationID: conversationID, data: map[string]any{"reason": ReasonDissolved}}
			}
			var err error
			personal, err = appendUpdates(tx, now, ups)
			return err
		})
		if err != nil {
			return err
		}
		if len(gone) == 0 {
			return s.eraseDissolved(ctx, conversationID)
		}
		if s.pub != nil {
			s.publishUpdates(ctx, personal, nil)
			s.pub.Unsubscribe(ctx, conversationID, gone)
		}
	}
}

// eraseDissolved removes what the group held. Kept, it would be out of reach of
// the purge that erases a deleted account's messages.
func (s *Service) eraseDissolved(ctx context.Context, conversationID int64) error {
	db := s.db.WithContext(ctx)
	for {
		res := db.Exec(`DELETE FROM chat_message WHERE id IN (SELECT id FROM chat_message WHERE conversation_id = ? LIMIT ?)`, conversationID, eraseBatch)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected < eraseBatch {
			return db.Where("deleted_at IS NOT NULL").Delete(&model.ChatConversation{}, conversationID).Error
		}
	}
}

// SuspendGroup is done by a site administrator, or with by nil on a decision of
// the review inbox.
func (s *Service) SuspendGroup(ctx context.Context, by *Actor, conversationID int64, suspended bool) error {
	run := func(fn func(g *groupTx) error) (*groupTx, error) {
		if by == nil {
			return s.inGroup(ctx, conversationID, 0, fn)
		}
		return s.inGroupAs(ctx, *by, conversationID, fn)
	}
	_, err := run(func(g *groupTx) error {
		if (g.group.SuspendedAt != nil) == suspended {
			return nil
		}
		g.group.SuspendedAt = nil
		if suspended {
			g.group.SuspendedAt = &g.now
		}
		g.group.UpdatedAt = g.now
		if err := g.tx.Omit("Conversation").Save(g.group).Error; err != nil {
			return err
		}
		if g.me != nil {
			action := model.AdminGroupReinstated
			if suspended {
				action = model.AdminGroupSuspended
			}
			if err := g.log(action, nil, nil); err != nil {
				return err
			}
		}
		g.emitSettings(map[string]any{"group": true})
		return nil
	})
	return err
}
