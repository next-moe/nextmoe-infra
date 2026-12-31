package service

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	ActionJoined      = "joined"
	ActionLeft        = "left"
	ActionRemoved     = "removed"
	ActionRoleChanged = "role_changed"

	ReasonLeft      = "left"
	ReasonRemoved   = "removed"
	ReasonBanned    = "banned"
	ReasonDissolved = "dissolved"

	InviteAdded   = "added"
	InviteInvited = "invited"
	InviteRefused = "refused"

	inviteCallsPerDay = 50
)

func memberViews(ms []model.ChatMember) []dto.Member {
	out := make([]dto.Member, len(ms))
	for i, m := range ms {
		out[i] = dto.Member{UserID: dto.ID(m.UserID), Role: m.Role, JoinedAt: m.JoinedAt, RestrictedUntil: m.RestrictedUntil, Tag: m.Tag, AdminRights: rightsView(m)}
	}
	return out
}

// seat writes the membership row. A member with acceptedAt nil is only invited:
// not counted, not subscribed, and shown none of the messages.
func (g *groupTx) seat(uid int64, role string, accepted bool) error {
	from := int64(1)
	if !g.group.HistoryVisibleToNewMembers {
		from = g.conv.LastSeq + 1
	}
	level := model.NotifyAll
	if g.conv.MemberCount > noticeGroupSize {
		level = model.NotifyMentions
	}
	m := newMember(g.conv.ID, uid, role, g.now, nil)
	m.VisibleFromSeq, m.LastReadSeq, m.NotificationLevel = from, g.conv.LastSeq, &level
	if accepted {
		m.AcceptedAt = &g.now
		*g.conv.MaxVisibleFromSeq = max(*g.conv.MaxVisibleFromSeq, from)
	}
	// restricted_until and last_sent_at stay as they were: a member who was
	// stopped from sending must not be free again by leaving and coming back.
	return g.tx.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "conversation_id"}, {Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"role", "joined_at", "visible_from_seq", "left_at", "accepted_at", "last_read_seq",
			"unread_count", "marked_unread", "cleared_through_seq", "last_message_at", "muted_until", "archived_at", "pinned_rank",
			"draft", "notification_level", "updated_at"}),
	}).Create(&m).Error
}

func (g *groupTx) bannedAmong(uids []int64) ([]int64, error) {
	if len(uids) == 0 {
		return nil, nil
	}
	var out []int64
	err := g.tx.Model(&model.ChatBan{}).
		Where("conversation_id = ? AND user_id IN ? AND (expires_at IS NULL OR expires_at > ?)", g.conv.ID, uids, g.now).Pluck("user_id", &out).Error
	return out, err
}

const (
	joinedAdded  = "members_added"
	joinedByLink = "joined_by_link"
	joinedItself = "member_joined"
)

func joinedVia(link *int64) string {
	if link != nil {
		return joinedByLink
	}
	return joinedItself
}

type entry struct {
	by     int64
	site   string
	action string
}

// admit makes uid a member. The caller has decided that they may join.
func (g *groupTx) admit(s *Service, ctx context.Context, uid int64, e entry) error {
	if err := g.writable(); err != nil {
		return err
	}
	if g.conv.MemberCount >= maxGroupMembers {
		return ErrGroupFull
	}
	if banned, err := g.bannedAmong([]int64{uid}); err != nil {
		return err
	} else if len(banned) > 0 {
		return ErrBanned
	}
	var joined int64
	if err := g.tx.Model(&model.ChatMember{}).
		Where("user_id = ? AND left_at IS NULL AND notification_level IS NOT NULL AND accepted_at IS NOT NULL", uid).Count(&joined).Error; err != nil {
		return err
	}
	if joined >= maxGroupsPerUser {
		return notPermitted("a person can be in at most 200 groups")
	}
	if err := g.seat(uid, model.RoleMember, true); err != nil {
		return err
	}
	if err := g.tx.Where("conversation_id = ? AND user_id = ?", g.conv.ID, uid).Delete(&model.ChatJoinRequest{}).Error; err != nil {
		return err
	}
	g.conv.MemberCount++
	g.changed = true
	g.subscribe = append(g.subscribe, uid)
	g.notify(uid, model.UpdateGroupJoined, map[string]any{"accepted": true, "by_user_id": dto.ID(e.by)})
	if g.conv.MemberCount > noticeGroupSize {
		s.noticeCount(ctx, g)
		return nil
	}
	action := storedAction{Type: e.action}
	if e.action == joinedAdded {
		action.UserIDs = []int64{uid}
	}
	actor := e.by
	if e.action != joinedAdded {
		actor = uid
	}
	if err := g.postAction(actor, e.site, action); err != nil {
		return err
	}
	g.emitMember(uid, ActionJoined, model.RoleMember)
	return nil
}

func (g *groupTx) emitMember(uid int64, action, role string) {
	data := map[string]any{"user_id": dto.ID(uid), "action": action, "role": role, "member_count": g.conv.MemberCount}
	if action == ActionJoined && groupFeatures(g.conv.MemberCount) != groupFeatures(g.conv.MemberCount-1) ||
		action != ActionJoined && action != ActionRoleChanged && groupFeatures(g.conv.MemberCount) != groupFeatures(g.conv.MemberCount+1) {
		data["group"] = g.nextView()
	}
	g.emit(model.UpdateMember, data)
}

// nextView is the group part as of the update about to be emitted, whose own
// number it carries.
func (g *groupTx) nextView() *dto.GroupInfo {
	v := groupView(*g.conv, *g.group)
	v.LastUpdateSeq++
	return v
}

func (s *Service) noticeCount(ctx context.Context, g *groupTx) {
	if s.allow(ctx, "group-count:"+itoa(g.conv.ID), 1, countNoticeEvery) == nil {
		g.emit(model.UpdateConversation, map[string]any{"member_count": g.conv.MemberCount})
	}
}

func (g *groupTx) expel(s *Service, ctx context.Context, m *model.ChatMember, by int64, site, reason string) error {
	if err := g.vacate(m.UserID); err != nil {
		return err
	}
	g.notify(m.UserID, model.UpdateGroupLeft, map[string]any{"reason": reason})
	if m.AcceptedAt == nil {
		return nil
	}
	g.conv.MemberCount--
	g.changed = true
	g.unsubscribe = append(g.unsubscribe, m.UserID)
	if g.conv.MemberCount > noticeGroupSize {
		s.noticeCount(ctx, g)
		return nil
	}
	action, told := storedAction{Type: "member_left"}, ActionLeft
	if reason != ReasonLeft {
		action, told = storedAction{Type: "member_removed", UserID: &m.UserID}, ActionRemoved
	}
	if err := g.postAction(by, site, action); err != nil {
		return err
	}
	g.emitMember(m.UserID, told, m.Role)
	return nil
}

func (g *groupTx) vacate(uid int64) error {
	if err := g.tx.Model(&model.ChatMember{}).Where("conversation_id = ? AND user_id = ?", g.conv.ID, uid).
		Updates(map[string]any{"left_at": g.now, "role": model.RoleMember, "draft": nil, "pinned_rank": nil, "archived_at": nil,
			"tag": nil, "admin_rights": 0, "updated_at": g.now}).Error; err != nil {
		return err
	}
	if err := g.tx.Where("conversation_id = ? AND user_id = ?", g.conv.ID, uid).Delete(&model.ChatUnreadMention{}).Error; err != nil {
		return err
	}
	return g.revokeLinksOf(uid)
}

func (g *groupTx) revokeLinksOf(uid int64) error {
	return g.tx.Model(&model.ChatInviteLink{}).Where("conversation_id = ? AND creator_id = ? AND revoked_at IS NULL", g.conv.ID, uid).
		Update("revoked_at", g.now).Error
}

type InviteResult struct {
	UserID int64
	Status string
}

func checkUserIDs(ids []int64) ([]int64, error) {
	if len(ids) > maxInvitesPerCall {
		return nil, &InvalidError{Field: "user_ids", Reason: "at most 100 people at a time"}
	}
	ids = slices.Clone(ids)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	for _, id := range ids {
		if id <= 0 {
			return nil, &InvalidError{Field: "user_ids", Reason: "must be positive"}
		}
	}
	return ids, nil
}

// sortInvitees decides, by each person's own settings, who joins at once, who
// is only asked, and who cannot be invited by the caller at all.
func (s *Service) sortInvitees(ctx context.Context, inviter int64, ids []int64) (map[int64]string, error) {
	out := make(map[int64]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	profiles := map[int64]Profile{}
	var blocked, follows map[int64]bool
	var err error
	if s.users != nil {
		if profiles, err = s.users.Profiles(ctx, ids); err != nil {
			return nil, err
		}
	}
	if s.rel != nil {
		if blocked, err = s.rel.BlockersOf(ctx, inviter, ids); err != nil {
			return nil, err
		}
		if follows, err = s.rel.FollowersOf(ctx, inviter, ids); err != nil {
			return nil, err
		}
	}
	var saved []model.ChatUser
	if err := s.db.WithContext(ctx).Where("user_id IN ?", ids).Find(&saved).Error; err != nil {
		return nil, err
	}
	allow := map[int64]string{}
	for _, u := range saved {
		allow[u.UserID] = u.AllowGroupInvites
	}
	for _, id := range ids {
		p, known := profiles[id]
		setting := allow[id]
		if setting == "" {
			setting = model.AllowFollowing
		}
		switch {
		case s.users != nil && (!known || p.Deleted), blocked[id]:
			out[id] = InviteRefused
		case setting == model.AllowAll, setting == model.AllowFollowing && follows[id]:
			out[id] = InviteAdded
		default:
			out[id] = InviteInvited
		}
	}
	return out, nil
}

func (g *groupTx) bring(s *Service, ctx context.Context, a Actor, ids []int64, status map[int64]string) ([]InviteResult, error) {
	var there []model.ChatMember
	if len(ids) > 0 {
		if err := g.tx.Where("conversation_id = ? AND user_id IN ? AND left_at IS NULL", g.conv.ID, ids).Find(&there).Error; err != nil {
			return nil, err
		}
	}
	banned, err := g.bannedAmong(ids)
	if err != nil {
		return nil, err
	}
	in := map[int64]*model.ChatMember{}
	for i := range there {
		in[there[i].UserID] = &there[i]
	}
	out := make([]InviteResult, 0, len(ids))
	for _, id := range ids {
		st := status[id]
		switch {
		case in[id] != nil && in[id].AcceptedAt != nil:
			st = InviteAdded
		case slices.Contains(banned, id):
			st = InviteRefused
		case in[id] != nil:
			st = InviteInvited
		case st == InviteAdded:
			switch err := g.admit(s, ctx, id, entry{by: a.UserID, site: a.Site, action: joinedAdded}); {
			case err == nil:
			case isNotPermitted(err):
				st = InviteRefused
			default:
				return nil, err
			}
		case st == InviteInvited:
			if err := g.seat(id, model.RoleMember, false); err != nil {
				return nil, err
			}
			g.notify(id, model.UpdateGroupJoined, map[string]any{"accepted": false, "by_user_id": dto.ID(a.UserID)})
		}
		out = append(out, InviteResult{UserID: id, Status: st})
	}
	return out, nil
}

func (s *Service) allowInvite(ctx context.Context, uid int64) error {
	return s.allow(ctx, "group-invite:"+itoa(uid), inviteCallsPerDay, 24*time.Hour)
}

func (s *Service) AddMembers(ctx context.Context, a Actor, conversationID int64, userIDs []int64) ([]InviteResult, error) {
	ids, err := checkUserIDs(userIDs)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, &InvalidError{Field: "user_ids", Reason: "names nobody"}
	}
	if err := s.allowInvite(ctx, a.UserID); err != nil {
		return nil, err
	}
	status, err := s.sortInvitees(ctx, a.UserID, ids)
	if err != nil {
		return nil, err
	}
	var out []InviteResult
	g, err := s.inGroupIn(ctx, a, conversationID, func(g *groupTx) error {
		if err := g.writable(); err != nil {
			return err
		}
		if !g.may(RightInvite) && !g.group.MembersCanInvite {
			return notPermitted("members cannot invite people to this group")
		}
		out, err = g.bring(s, ctx, a, ids, status)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.rosters.changed(g)
	return out, nil
}

func (s *Service) acceptGroupInvite(ctx context.Context, a Actor, conversationID int64) error {
	g, err := s.inGroup(ctx, conversationID, 0, func(g *groupTx) error {
		m, err := g.anyMember(a.UserID)
		if err != nil {
			return err
		}
		if m == nil {
			return ErrNotFound
		}
		if m.AcceptedAt != nil {
			return nil
		}
		return g.admit(s, ctx, a.UserID, entry{by: a.UserID, site: a.Site, action: joinedItself})
	})
	if err == nil {
		s.rosters.changed(g)
	}
	return err
}

func (s *Service) declineGroupInvite(ctx context.Context, a Actor, conversationID int64) error {
	_, err := s.inGroup(ctx, conversationID, 0, func(g *groupTx) error {
		m, err := g.anyMember(a.UserID)
		if err != nil {
			return err
		}
		if m == nil {
			return ErrNotFound
		}
		if m.AcceptedAt != nil {
			return &InvalidError{Field: "remove", Reason: "leave the group instead"}
		}
		return g.expel(s, ctx, m, a.UserID, a.Site, ReasonLeft)
	})
	return err
}

func (g *groupTx) anyMember(uid int64) (*model.ChatMember, error) {
	var ms []model.ChatMember
	if err := g.tx.Where("conversation_id = ? AND user_id = ? AND left_at IS NULL", g.conv.ID, uid).Limit(1).Find(&ms).Error; err != nil || len(ms) == 0 {
		return nil, err
	}
	return &ms[0], nil
}

func (s *Service) LeaveGroup(ctx context.Context, a Actor, conversationID int64) error {
	g, err := s.inGroup(ctx, conversationID, a.UserID, func(g *groupTx) error {
		if g.me.Role == model.RoleOwner {
			return notPermitted("the owner must hand the group over or dissolve it before leaving")
		}
		return g.expel(s, ctx, g.me, a.UserID, a.Site, ReasonLeft)
	})
	if err == nil {
		s.rosters.changed(g)
	}
	return err
}

// outranked finds the target and makes sure the caller stands above them.
func (g *groupTx) outranked(uid int64, right int32) (*model.ChatMember, error) {
	if err := g.require(right); err != nil {
		return nil, err
	}
	if uid == g.me.UserID {
		return nil, &InvalidError{Field: "user_id", Reason: "not on yourself"}
	}
	m, err := g.anyMember(uid)
	if err != nil {
		return nil, err
	}
	if m != nil && isAdmin(m) && !g.commands() {
		return nil, notPermitted("only the owner can act on an administrator")
	}
	return m, nil
}

func (s *Service) RemoveMember(ctx context.Context, a Actor, conversationID, uid int64) error {
	g, err := s.inGroupAs(ctx, a, conversationID, func(g *groupTx) error {
		m, err := g.outranked(uid, RightBanMembers)
		if err != nil {
			return err
		}
		if m == nil {
			return ErrNotFound
		}
		if err := g.depose(m); err != nil {
			return err
		}
		if err := g.log(model.AdminMemberRemoved, &uid, nil); err != nil {
			return err
		}
		return g.expel(s, ctx, m, a.UserID, a.Site, ReasonRemoved)
	})
	if err == nil {
		s.rosters.changed(g)
	}
	return err
}

type MemberPatch struct {
	Role            *string
	AdminRights     *dto.AdminRights
	Tag             *string
	Restricted      *bool
	RestrictedUntil *time.Time
}

func (s *Service) UpdateMember(ctx context.Context, a Actor, conversationID, uid int64, p MemberPatch) (*dto.Member, error) {
	if p == (MemberPatch{}) {
		return nil, &InvalidError{Field: "body", Reason: "changes nothing"}
	}
	if uid == a.UserID && p.Tag != nil && p == (MemberPatch{Tag: p.Tag}) {
		return s.setOwnTag(ctx, a, conversationID, *p.Tag)
	}
	needs := int32(0)
	for _, one := range []struct {
		asked bool
		right int32
	}{{p.Role != nil || p.AdminRights != nil, RightAddAdmins}, {p.Tag != nil, RightManageTags}, {p.Restricted != nil, RightBanMembers}} {
		if one.asked {
			needs |= one.right
		}
	}
	var out dto.Member
	g, err := s.inGroupAs(ctx, a, conversationID, func(g *groupTx) error {
		for right := int32(1); right < allRights; right <<= 1 {
			if needs&right != 0 {
				if err := g.require(right); err != nil {
					return err
				}
			}
		}
		m, err := g.outranked(uid, needs)
		if err != nil {
			return err
		}
		if m == nil || m.AcceptedAt == nil {
			return ErrNotFound
		}
		set := map[string]any{"updated_at": g.now}
		if p.Role != nil && *p.Role != m.Role {
			if m.Role == model.RoleOwner {
				return &InvalidError{Field: "role", Reason: "hand the group over to change its owner"}
			}
			switch *p.Role {
			case model.RoleMember:
				if err := g.revokeLinksOf(uid); err != nil {
					return err
				}
				set["admin_rights"], m.AdminRights = 0, 0
			case model.RoleAdmin:
				rights, err := g.appoint(m, p.AdminRights)
				if err != nil {
					return err
				}
				set["admin_rights"], m.AdminRights, p.AdminRights = rights, rights, nil
				if err := g.roomForAdmin(); err != nil {
					return err
				}
				set["restricted_until"], m.RestrictedUntil = nil, nil
			default:
				return &InvalidError{Field: "role", Reason: "must be admin or member; hand the group over to change its owner"}
			}
			set["role"], m.Role = *p.Role, *p.Role
			if err := g.log(model.AdminRoleChanged, &uid, map[string]any{"role": *p.Role}); err != nil {
				return err
			}
			g.emitStanding(ActionRoleChanged, *m)
		}
		if p.AdminRights != nil {
			if m.Role != model.RoleAdmin {
				return &InvalidError{Field: "admin_rights", Reason: "only an administrator has them"}
			}
			rights, err := g.appoint(m, p.AdminRights)
			if err != nil {
				return err
			}
			if rights != m.AdminRights {
				set["admin_rights"], m.AdminRights = rights, rights
				if err := g.log(model.AdminRightsChanged, &uid, map[string]any{"admin_rights": rightsView(*m)}); err != nil {
					return err
				}
				g.emitStanding(ActionRights, *m)
			}
		}
		if p.Tag != nil {
			if err := g.tag(m, *p.Tag); err != nil {
				return err
			}
		}
		if p.Restricted != nil {
			var until *time.Time
			if *p.Restricted {
				if isAdmin(m) {
					return &InvalidError{Field: "restricted", Reason: "an administrator cannot be restricted"}
				}
				t := MutedForever
				if p.RestrictedUntil != nil {
					if !p.RestrictedUntil.After(g.now) {
						return &InvalidError{Field: "restricted_until", Reason: "must be in the future"}
					}
					t = p.RestrictedUntil.UTC()
				}
				until = &t
			}
			set["restricted_until"], m.RestrictedUntil = until, until
			if err := g.log(model.AdminMemberRestricted, &uid, map[string]any{"restricted_until": until}); err != nil {
				return err
			}
			g.notify(uid, model.UpdateDialog, map[string]any{"restricted_until": until})
		}
		out = memberViews([]model.ChatMember{*m})[0]
		return g.tx.Model(&model.ChatMember{}).Where("conversation_id = ? AND user_id = ?", g.conv.ID, uid).Updates(set).Error
	})
	if err != nil {
		return nil, err
	}
	s.rosters.changed(g)
	return &out, nil
}

func (g *groupTx) emitStanding(action string, m model.ChatMember) {
	g.emit(model.UpdateMember, map[string]any{"user_id": dto.ID(m.UserID), "action": action, "role": m.Role, "tag": m.Tag,
		"admin_rights": rightsView(m), "member_count": g.conv.MemberCount})
}

func (g *groupTx) roomForAdmin() error {
	var admins int64
	if err := g.tx.Model(&model.ChatMember{}).Where("conversation_id = ? AND role = ? AND left_at IS NULL", g.conv.ID, model.RoleAdmin).Count(&admins).Error; err != nil {
		return err
	}
	if admins >= maxGroupAdmins {
		return notPermitted("a group can have at most 20 administrators")
	}
	return nil
}

// roomToOwn holds the person's chat_user row, or two groups at once would each
// count the ones they own before the other's.
func roomToOwn(tx *gorm.DB, uid int64, now time.Time) error {
	if err := lockChatUser(tx, uid, now); err != nil {
		return err
	}
	var owned int64
	if err := tx.Model(&model.ChatMember{}).Where("user_id = ? AND role = ? AND left_at IS NULL", uid, model.RoleOwner).Count(&owned).Error; err != nil {
		return err
	}
	if owned >= maxOwnedGroups {
		return notPermitted("a person can own at most 20 groups")
	}
	return nil
}

func (s *Service) TransferGroup(ctx context.Context, a Actor, conversationID, uid int64) error {
	g, err := s.inGroupAs(ctx, a, conversationID, func(g *groupTx) error {
		if err := g.requireOwner(); err != nil {
			return err
		}
		owner, err := g.ownerID()
		if err != nil {
			return err
		}
		if uid == owner {
			return &InvalidError{Field: "user_id", Reason: "already the owner"}
		}
		m, err := g.member(uid)
		if err != nil {
			return err
		}
		if m == nil {
			return ErrNotFound
		}
		if m.Role != model.RoleAdmin {
			if err := g.roomForAdmin(); err != nil {
				return err
			}
		}
		if err := roomToOwn(g.tx, uid, g.now); err != nil {
			return err
		}
		if err := g.setOwner(uid, &owner); err != nil {
			return err
		}
		return g.log(model.AdminOwnerChanged, &uid, nil)
	})
	if err == nil {
		s.rosters.changed(g)
	}
	return err
}

func (g *groupTx) setOwner(uid int64, from *int64) error {
	roles := g.tx.Model(&model.ChatMember{})
	if from != nil {
		if err := roles.Where("conversation_id = ? AND user_id = ?", g.conv.ID, *from).
			Updates(map[string]any{"role": model.RoleAdmin, "admin_rights": defaultRights, "updated_at": g.now}).Error; err != nil {
			return err
		}
		if err := g.tellStanding(*from); err != nil {
			return err
		}
	}
	if err := g.tx.Model(&model.ChatMember{}).Where("conversation_id = ? AND user_id = ?", g.conv.ID, uid).
		Updates(map[string]any{"role": model.RoleOwner, "admin_rights": 0, "restricted_until": nil, "updated_at": g.now}).Error; err != nil {
		return err
	}
	return g.tellStanding(uid)
}

func (g *groupTx) tellStanding(uid int64) error {
	m, err := g.anyMember(uid)
	if err != nil || m == nil {
		return err
	}
	g.emitStanding(ActionRoleChanged, *m)
	return nil
}

type MemberPage struct {
	Members    []dto.Member
	Users      []dto.User
	NextCursor string
}

const roleRank = "CASE role WHEN 'owner' THEN 0 WHEN 'admin' THEN 1 ELSE 2 END"

func (s *Service) Members(ctx context.Context, a Actor, conversationID int64, role, cursor string, limit int) (*MemberPage, error) {
	limit = clampLimit(limit)
	db := s.db.WithContext(ctx)
	if _, err := s.viewerOf(db, conversationID, a); err != nil {
		return nil, err
	}
	q := db.Where("conversation_id = ? AND left_at IS NULL AND accepted_at IS NOT NULL", conversationID)
	switch role {
	case "":
	case "admin":
		q = q.Where("role <> ?", model.RoleMember)
	default:
		return nil, &InvalidError{Field: "role", Reason: "must be admin, which also lists the owner"}
	}
	if cursor != "" {
		rank, at, id, err := decodeMemberCursor(cursor)
		if err != nil {
			return nil, err
		}
		q = q.Where("("+roleRank+", joined_at, user_id) > (?, ?, ?)", rank, at, id)
	}
	var rows []model.ChatMember
	if err := q.Order(roleRank + ", joined_at, user_id").Limit(limit + 1).Find(&rows).Error; err != nil {
		return nil, err
	}
	page := &MemberPage{}
	if len(rows) > limit {
		rows = rows[:limit]
		page.NextCursor = encodeMemberCursor(rows[limit-1])
	}
	page.Members = memberViews(rows)
	var err error
	page.Users, err = s.userViews(ctx, memberIDs(rows))
	return page, err
}

func encodeMemberCursor(m model.ChatMember) string {
	rank := map[string]int{model.RoleOwner: 0, model.RoleAdmin: 1, model.RoleMember: 2}[m.Role]
	return fmt.Sprintf("%d:%d:%d", rank, m.JoinedAt.UnixMicro(), m.UserID)
}

func decodeMemberCursor(c string) (int, time.Time, int64, error) {
	parts := strings.Split(c, ":")
	bad := &InvalidError{Field: "cursor", Reason: "not a cursor this face issued"}
	if len(parts) != 3 {
		return 0, time.Time{}, 0, bad
	}
	rank, err1 := strconv.Atoi(parts[0])
	at, err2 := strconv.ParseInt(parts[1], 10, 64)
	id, err3 := strconv.ParseInt(parts[2], 10, 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, time.Time{}, 0, bad
	}
	return rank, time.UnixMicro(at), id, nil
}

func isNotPermitted(err error) bool {
	_, ok := err.(*NotPermittedError)
	return ok
}

// SearchMembers answers from the group's roster in memory: looking the names up
// in the main database took 24 ms for a group of 10,000, on every keystroke.
func (s *Service) SearchMembers(ctx context.Context, a Actor, conversationID int64, query string, limit int) (*MemberPage, error) {
	db := s.db.WithContext(ctx)
	if _, err := s.viewerOf(db, conversationID, a); err != nil {
		return nil, err
	}
	ids, err := s.rosters.search(ctx, s, conversationID, query, min(clampLimit(limit), maxRosterHits))
	if err != nil {
		return nil, err
	}
	page := &MemberPage{Members: []dto.Member{}, Users: []dto.User{}}
	if len(ids) == 0 {
		return page, nil
	}
	var rows []model.ChatMember
	if err := db.Where("conversation_id = ? AND user_id IN ? AND left_at IS NULL AND accepted_at IS NOT NULL", conversationID, ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	slices.SortFunc(rows, func(x, y model.ChatMember) int { return slices.Index(ids, x.UserID) - slices.Index(ids, y.UserID) })
	page.Members = memberViews(rows)
	page.Users, err = s.userViews(ctx, memberIDs(rows))
	return page, err
}

func activeMemberIDs(db *gorm.DB, conversationID int64) ([]int64, error) {
	var ids []int64
	err := db.Model(&model.ChatMember{}).Where("conversation_id = ? AND left_at IS NULL AND accepted_at IS NOT NULL", conversationID).
		Order("user_id").Pluck("user_id", &ids).Error
	return ids, err
}
