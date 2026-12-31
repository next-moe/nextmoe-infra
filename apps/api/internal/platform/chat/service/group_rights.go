package service

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/model"

	"gorm.io/gorm"
)

const (
	RightChangeInfo int32 = 1 << iota
	RightDeleteMessages
	RightBanMembers
	RightInvite
	RightPin
	RightManageTags
	RightAddAdmins

	allRights     = RightAddAdmins<<1 - 1
	defaultRights = allRights &^ RightAddAdmins

	maxTagLength    = 16
	tagEditsPerHour = 10

	ActionTagged = "tag_changed"
	ActionRights = "rights_changed"
)

func rightsOf(m model.ChatMember) int32 {
	switch m.Role {
	case model.RoleOwner:
		return allRights
	case model.RoleAdmin:
		return m.AdminRights
	}
	return 0
}

func rightsView(m model.ChatMember) *dto.AdminRights {
	if !isAdmin(&m) {
		return nil
	}
	r := rightsOf(m)
	return &dto.AdminRights{
		ChangeInfo: r&RightChangeInfo != 0, DeleteMessages: r&RightDeleteMessages != 0, BanMembers: r&RightBanMembers != 0,
		Invite: r&RightInvite != 0, Pin: r&RightPin != 0, ManageTags: r&RightManageTags != 0, AddAdmins: r&RightAddAdmins != 0,
	}
}

func rightsFrom(v dto.AdminRights) int32 {
	var r int32
	for _, one := range []struct {
		on  bool
		bit int32
	}{
		{v.ChangeInfo, RightChangeInfo}, {v.DeleteMessages, RightDeleteMessages}, {v.BanMembers, RightBanMembers},
		{v.Invite, RightInvite}, {v.Pin, RightPin}, {v.ManageTags, RightManageTags}, {v.AddAdmins, RightAddAdmins},
	} {
		if one.on {
			r |= one.bit
		}
	}
	return r
}

// inGroupAs runs fn as a member of the group. A site administrator may act in
// any group, above its owner, without being in it.
func (s *Service) inGroupAs(ctx context.Context, a Actor, conversationID int64, fn func(g *groupTx) error) (*groupTx, error) {
	return s.inGroup(ctx, conversationID, 0, func(g *groupTx) error {
		m, err := g.member(a.UserID)
		if err != nil {
			return err
		}
		g.staff = a.MayModerate
		if m == nil {
			if !g.staff {
				return ErrNotFound
			}
			m, g.outside = outsider(*g.conv, a.UserID), true
		}
		g.me = m
		return fn(g)
	})
}

// inGroupIn is inGroupAs for what only someone in the group can do.
func (s *Service) inGroupIn(ctx context.Context, a Actor, conversationID int64, fn func(g *groupTx) error) (*groupTx, error) {
	return s.inGroupAs(ctx, a, conversationID, func(g *groupTx) error {
		if g.outside {
			return ErrNotFound
		}
		return fn(g)
	})
}

func outsider(conv model.ChatConversation, uid int64) *model.ChatMember {
	level := model.NotifyMentions
	return &model.ChatMember{ConversationID: conv.ID, UserID: uid, Role: model.RoleMember, JoinedAt: conv.CreatedAt, AcceptedAt: &conv.CreatedAt,
		VisibleFromSeq: 1, LastReadSeq: conv.LastSeq, NotificationLevel: &level}
}

func (g *groupTx) may(right int32) bool { return g.staff || rightsOf(*g.me)&right != 0 }

func (g *groupTx) commands() bool { return g.staff || g.me.Role == model.RoleOwner }

func (g *groupTx) exempt() bool { return g.staff || isAdmin(g.me) }

func (g *groupTx) require(right int32) error {
	if err := g.writable(); err != nil {
		return err
	}
	if !g.may(right) {
		return notPermitted("only the group's owner and administrators with this right can do this")
	}
	return nil
}

// readable keeps a private group's messages from a site administrator who is
// not in it: they can act on the group, not read along.
func (g *groupTx) readable() error {
	if g.outside && g.group.Visibility != model.VisibilityPublic {
		return errPrivateToStaff
	}
	return nil
}

var errPrivateToStaff = notPermitted("the messages of a private group are only for its members")

type groupViewer struct {
	conv    model.ChatConversation
	me      model.ChatMember
	outside bool
}

func (s *Service) viewerOf(db *gorm.DB, conversationID int64, a Actor) (*groupViewer, error) {
	conv, me, err := s.groupMember(db, conversationID, a.UserID)
	if err == nil {
		return &groupViewer{conv: *conv, me: *me}, nil
	}
	if !errors.Is(err, ErrNotFound) || !a.MayModerate {
		return nil, err
	}
	var convs []model.ChatConversation
	if err := db.Where("id = ? AND kind = ? AND deleted_at IS NULL", conversationID, model.KindGroup).Limit(1).Find(&convs).Error; err != nil {
		return nil, err
	}
	if len(convs) == 0 {
		return nil, ErrNotFound
	}
	return &groupViewer{conv: convs[0], me: *outsider(convs[0], a.UserID), outside: true}, nil
}

// readerOf is viewerOf for the messages themselves.
func (s *Service) readerOf(db *gorm.DB, conversationID int64, a Actor) (*groupViewer, error) {
	v, err := s.viewerOf(db, conversationID, a)
	if err != nil || !v.outside {
		return v, err
	}
	var public int64
	if err := db.Model(&model.ChatGroup{}).Where("conversation_id = ? AND visibility = ?", conversationID, model.VisibilityPublic).Count(&public).Error; err != nil {
		return nil, err
	}
	if public == 0 {
		return nil, errPrivateToStaff
	}
	return v, nil
}

func markStaff(a Actor, views []dto.Conversation) {
	for i := range views {
		views[i].Me.Staff = a.MayModerate && views[i].Kind == model.KindGroup
	}
}

func (g *groupTx) ownerID() (int64, error) {
	var ids []int64
	err := g.tx.Model(&model.ChatMember{}).Where("conversation_id = ? AND role = ? AND left_at IS NULL", g.conv.ID, model.RoleOwner).Pluck("user_id", &ids).Error
	if err != nil || len(ids) == 0 {
		return 0, err
	}
	return ids[0], nil
}

// passOn gives the group a new owner when the present one is being taken out:
// the longest-serving administrator, else member. False = nobody is left.
func (g *groupTx) passOn(from int64) (bool, error) {
	var heirs []int64
	if err := g.tx.Model(&model.ChatMember{}).Where("conversation_id = ? AND user_id <> ? AND left_at IS NULL AND accepted_at IS NOT NULL", g.conv.ID, from).
		Order(roleRank+", joined_at, user_id").Limit(1).Pluck("user_id", &heirs).Error; err != nil {
		return false, err
	}
	if len(heirs) == 0 {
		return false, nil
	}
	return true, g.setOwner(heirs[0], nil)
}

func (g *groupTx) depose(m *model.ChatMember) error {
	if m.Role != model.RoleOwner {
		return nil
	}
	left, err := g.passOn(m.UserID)
	if err != nil {
		return err
	}
	if !left {
		return notPermitted("the owner is the only one left; dissolve the group instead")
	}
	m.Role = model.RoleMember
	return nil
}

var (
	groupTitles = regexp.MustCompile(`(?i)群主|管理|\bowner\b|\badmin`)
	siteTitles  = regexp.MustCompile(`(?i)站长|官方|版主|\bstaff\b|\bofficial\b|\bmoderator\b`)
)

func (g *groupTx) cleanTag(raw string, of *model.ChatMember) (*string, error) {
	t := strings.Join(strings.Fields(raw), " ")
	if t == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(t) > maxTagLength {
		return nil, &InvalidError{Field: "tag", Reason: "at most 16 characters"}
	}
	if strings.ContainsFunc(t, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return nil, &InvalidError{Field: "tag", Reason: "has a character that cannot be shown"}
	}
	if !g.staff && (siteTitles.MatchString(t) || !isAdmin(of) && groupTitles.MatchString(t)) {
		return nil, &InvalidError{Field: "tag", Reason: "would pass for a title the person does not hold"}
	}
	return &t, nil
}

func (s *Service) setOwnTag(ctx context.Context, a Actor, conversationID int64, tag string) (*dto.Member, error) {
	if err := s.allow(ctx, "group-tag:"+itoa(a.UserID), tagEditsPerHour, time.Hour); err != nil {
		return nil, err
	}
	var out dto.Member
	_, err := s.inGroupIn(ctx, a, conversationID, func(g *groupTx) error {
		if err := g.writable(); err != nil {
			return err
		}
		if !g.exempt() {
			if g.group.MembersCanEditTag != nil && !*g.group.MembersCanEditTag {
				return notPermitted("members cannot choose their own tag in this group")
			}
			if g.me.RestrictedUntil != nil && g.me.RestrictedUntil.After(g.now) {
				return ErrRestricted
			}
		}
		if err := g.tag(g.me, tag); err != nil {
			return err
		}
		out = memberViews([]model.ChatMember{*g.me})[0]
		return nil
	})
	return &out, err
}

func (g *groupTx) tag(m *model.ChatMember, raw string) error {
	t, err := g.cleanTag(raw, m)
	if err != nil {
		return err
	}
	if t == m.Tag || t != nil && m.Tag != nil && *t == *m.Tag {
		return nil
	}
	m.Tag = t
	if err := g.tx.Model(&model.ChatMember{}).Where("conversation_id = ? AND user_id = ?", g.conv.ID, m.UserID).
		Updates(map[string]any{"tag": t, "updated_at": g.now}).Error; err != nil {
		return err
	}
	if m.UserID != g.me.UserID {
		if err := g.log(model.AdminTagChanged, &m.UserID, map[string]any{"tag": t}); err != nil {
			return err
		}
	}
	g.emit(model.UpdateMember, map[string]any{"user_id": dto.ID(m.UserID), "action": ActionTagged, "role": m.Role, "tag": t, "member_count": g.conv.MemberCount})
	return nil
}

// appoint makes someone an administrator, or changes what one may do.
func (g *groupTx) appoint(m *model.ChatMember, want *dto.AdminRights) (int32, error) {
	rights := defaultRights
	if want != nil {
		rights = rightsFrom(*want)
	}
	if g.commands() {
		return rights, nil
	}
	if m.Role == model.RoleAdmin || rightsOf(*g.me)&RightAddAdmins == 0 {
		return 0, notPermitted("only the owner can do this")
	}
	if want == nil {
		return rights & rightsOf(*g.me), nil
	}
	if rights&^rightsOf(*g.me) != 0 {
		return 0, notPermitted("a right the caller does not hold cannot be given")
	}
	return rights, nil
}
