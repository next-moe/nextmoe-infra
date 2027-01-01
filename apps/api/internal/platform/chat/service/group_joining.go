package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"slices"
	"strconv"
	"strings"
	"time"

	"api/internal/platform/chat/content"
	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/model"

	"gorm.io/gorm"
)

const (
	maxActiveLinks  = 50
	joinsPerHour    = 30
	JoinedNow       = "joined"
	JoinRequested   = "requested"
	maxAdminLogPage = 100
)

func (s *Service) preview(db *gorm.DB, uid int64, conv model.ChatConversation, g model.ChatGroup, approval bool) (*dto.GroupPreview, error) {
	p := previewView(s, conv, g, approval)
	rows := []*dto.GroupPreview{&p}
	return &p, fillStanding(db, uid, []int64{conv.ID}, rows)
}

func previewView(s *Service, c model.ChatConversation, g model.ChatGroup, approval bool) dto.GroupPreview {
	return dto.GroupPreview{
		Object: "group_preview", ConversationID: dto.ID(c.ID), Title: *c.Title, About: c.About, PhotoURL: s.photoURL(c),
		MemberCount: c.MemberCount, Visibility: g.Visibility, Handle: g.Handle, RequiresApproval: approval, Standing: "none",
	}
}

func fillStanding(db *gorm.DB, uid int64, ids []int64, previews []*dto.GroupPreview) error {
	var members []model.ChatMember
	if err := db.Where("user_id = ? AND conversation_id IN ? AND left_at IS NULL", uid, ids).Find(&members).Error; err != nil {
		return err
	}
	var asked []int64
	if err := db.Model(&model.ChatJoinRequest{}).Where("user_id = ? AND conversation_id IN ?", uid, ids).Pluck("conversation_id", &asked).Error; err != nil {
		return err
	}
	standing := map[string]string{}
	for _, id := range asked {
		standing[dto.ID(id)] = "requested"
	}
	for _, m := range members {
		standing[dto.ID(m.ConversationID)] = "invited"
		if m.AcceptedAt != nil {
			standing[dto.ID(m.ConversationID)] = "member"
		}
	}
	for _, p := range previews {
		if st := standing[p.ConversationID]; st != "" {
			p.Standing = st
		}
	}
	return nil
}

type GroupDirectoryPage struct {
	Items      []dto.GroupPreview
	NextCursor string
}

// Directory lists the public groups; all adds the private and the suspended
// ones, for a site administrator.
func (s *Service) Directory(ctx context.Context, a Actor, query, cursor string, limit int, all bool) (*GroupDirectoryPage, error) {
	if all && !a.MayModerate {
		return nil, notPermitted("only site administrators can list every group")
	}
	limit = clampLimit(limit)
	db := s.db.WithContext(ctx)
	type row struct {
		model.ChatConversation
		JoinRequiresApproval bool    `gorm:"column:join_requires_approval"`
		Visibility           string  `gorm:"column:visibility"`
		Handle               *string `gorm:"column:handle"`
		Suspended            bool    `gorm:"column:suspended"`
	}
	q := db.Table("chat_group g").Select("c.*, g.join_requires_approval, g.visibility, g.handle, g.suspended_at IS NOT NULL AS suspended").
		Joins("JOIN chat_conversation c ON c.id = g.conversation_id").Where("c.deleted_at IS NULL")
	if !all {
		q = q.Where("g.visibility = 'public' AND g.suspended_at IS NULL")
	}
	if query = strings.TrimSpace(query); query != "" {
		like := likePattern(query)
		q = q.Where("(c.title ILIKE ? OR c.about ILIKE ? OR g.handle ILIKE ?)", like, like, like)
	}
	if cursor != "" {
		count, id, ok := strings.Cut(cursor, ":")
		n, err1 := strconv.ParseInt(count, 10, 64)
		last, err2 := strconv.ParseInt(id, 10, 64)
		if !ok || err1 != nil || err2 != nil {
			return nil, &InvalidError{Field: "cursor", Reason: "not a cursor this face issued"}
		}
		q = q.Where("(c.member_count, c.id) < (?, ?)", n, last)
	}
	var rows []row
	if err := q.Order("c.member_count DESC, c.id DESC").Limit(limit + 1).Scan(&rows).Error; err != nil {
		return nil, err
	}
	page := &GroupDirectoryPage{Items: []dto.GroupPreview{}}
	if len(rows) > limit {
		rows = rows[:limit]
		page.NextCursor = strconv.FormatInt(int64(rows[limit-1].MemberCount), 10) + ":" + itoa(rows[limit-1].ID)
	}
	if len(rows) == 0 {
		return page, nil
	}
	ids := make([]int64, len(rows))
	page.Items = make([]dto.GroupPreview, len(rows))
	ptrs := make([]*dto.GroupPreview, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
		page.Items[i] = previewView(s, r.ChatConversation, model.ChatGroup{Visibility: r.Visibility, Handle: r.Handle}, r.JoinRequiresApproval)
		page.Items[i].Suspended = r.Suspended
		ptrs[i] = &page.Items[i]
	}
	return page, fillStanding(db, a.UserID, ids, ptrs)
}

func (s *Service) publicGroup(db *gorm.DB, id int64) (*model.ChatConversation, *model.ChatGroup, error) {
	var convs []model.ChatConversation
	if err := db.Where("id = ? AND kind = ? AND deleted_at IS NULL", id, model.KindGroup).Limit(1).Find(&convs).Error; err != nil {
		return nil, nil, err
	}
	var groups []model.ChatGroup
	if err := db.Where("conversation_id = ? AND visibility = ? AND suspended_at IS NULL", id, model.VisibilityPublic).Limit(1).Find(&groups).Error; err != nil {
		return nil, nil, err
	}
	if len(convs) == 0 || len(groups) == 0 {
		return nil, nil, ErrNotFound
	}
	return &convs[0], &groups[0], nil
}

func (s *Service) PublicGroup(ctx context.Context, a Actor, ref string) (*dto.GroupPreview, error) {
	db := s.db.WithContext(ctx)
	id, err := groupIDOf(db, ref)
	if err != nil {
		return nil, err
	}
	conv, group, err := s.publicGroup(db, id)
	if err != nil {
		return nil, err
	}
	return s.preview(db, a.UserID, *conv, *group, group.JoinRequiresApproval)
}

func (s *Service) JoinPublicGroup(ctx context.Context, a Actor, id int64) (string, error) {
	if _, _, err := s.publicGroup(s.db.WithContext(ctx), id); err != nil {
		return "", err
	}
	return s.join(ctx, a, id, func(g *groupTx) (bool, *int64, error) {
		if g.group.Visibility != model.VisibilityPublic {
			return false, nil, ErrNotFound
		}
		return g.group.JoinRequiresApproval, nil, nil
	})
}

func (s *Service) join(ctx context.Context, a Actor, id int64, terms func(g *groupTx) (approval bool, link *int64, err error)) (string, error) {
	if err := s.allow(ctx, "group-join:"+itoa(a.UserID), joinsPerHour, time.Hour); err != nil {
		return "", err
	}
	// One joiner at a time stands in line with those sending: when a link went
	// round, the joiners filled the line and most messages were turned away.
	leave, err := s.joiners.enter(ctx, id, s.groupWait)
	if err != nil {
		return "", err
	}
	defer leave()
	outcome := JoinedNow
	g, err := s.inGroup(ctx, id, 0, func(g *groupTx) error {
		if err := g.writable(); err != nil {
			return err
		}
		m, err := g.anyMember(a.UserID)
		if err != nil {
			return err
		}
		if m != nil && m.AcceptedAt != nil {
			return nil
		}
		approval, link, err := terms(g)
		if err != nil {
			return err
		}
		if m == nil && approval {
			outcome = JoinRequested
			return g.request(s, a.UserID, link)
		}
		return g.admit(s, ctx, a.UserID, entry{by: a.UserID, site: a.Site, action: joinedVia(link)})
	})
	if err != nil {
		return "", err
	}
	s.rosters.changed(g)
	if outcome == JoinRequested {
		s.tellAdmins(ctx, id)
	}
	return outcome, nil
}

func (g *groupTx) request(s *Service, uid int64, link *int64) error {
	if banned, err := g.bannedAmong([]int64{uid}); err != nil {
		return err
	} else if len(banned) > 0 {
		return ErrBanned
	}
	return g.tx.Clauses(onConflictNothing).Create(&model.ChatJoinRequest{ConversationID: g.conv.ID, UserID: uid, InviteLinkID: link, CreatedAt: g.now}).Error
}

func joinRequestCounts(db *gorm.DB, ids []int64) (map[int64]int64, error) {
	out := map[int64]int64{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ConversationID int64 `gorm:"column:conversation_id"`
		N              int64 `gorm:"column:n"`
	}
	if err := db.Raw(`SELECT conversation_id, count(*) AS n FROM chat_join_request WHERE conversation_id IN ? GROUP BY conversation_id`, ids).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ConversationID] = r.N
	}
	return out, nil
}

func (s *Service) tellAdmins(ctx context.Context, conversationID int64) {
	if s.pub == nil {
		return
	}
	db := s.db.WithContext(ctx)
	counts, err := joinRequestCounts(db, []int64{conversationID})
	if err != nil {
		return
	}
	var admins []int64
	if db.Model(&model.ChatMember{}).Where("conversation_id = ? AND role <> ? AND left_at IS NULL", conversationID, model.RoleMember).Pluck("user_id", &admins).Error != nil {
		return
	}
	out := make([]Delivery, len(admins))
	for i, id := range admins {
		out[i] = Delivery{UserID: id, Groups: true, Data: map[string]any{"type": "group_join_requests", "conversation_id": dto.ID(conversationID), "count": counts[conversationID]}}
	}
	s.pub.Publish(context.WithoutCancel(ctx), out)
}

type JoinRequestPage struct {
	Items []dto.JoinRequest
	Users []dto.User
}

func (s *Service) JoinRequests(ctx context.Context, a Actor, conversationID int64) (*JoinRequestPage, error) {
	db := s.db.WithContext(ctx)
	if err := s.adminOf(db, conversationID, a); err != nil {
		return nil, err
	}
	var rows []model.ChatJoinRequest
	if err := db.Where("conversation_id = ?", conversationID).Order("created_at, user_id").Limit(maxPageLimit).Find(&rows).Error; err != nil {
		return nil, err
	}
	page := &JoinRequestPage{Items: make([]dto.JoinRequest, len(rows))}
	ids := make([]int64, len(rows))
	for i, r := range rows {
		ids[i] = r.UserID
		page.Items[i] = dto.JoinRequest{UserID: dto.ID(r.UserID), InviteLinkID: dto.IDPtr(r.InviteLinkID), CreatedAt: r.CreatedAt}
	}
	var err error
	page.Users, err = s.userViews(ctx, ids)
	return page, err
}

func (s *Service) adminOf(db *gorm.DB, conversationID int64, a Actor) error {
	v, err := s.viewerOf(db, conversationID, a)
	if err != nil {
		return err
	}
	if !a.MayModerate && !isAdmin(&v.me) {
		return notPermitted("only the group's owner and administrators can do this")
	}
	return nil
}

func (s *Service) DecideJoinRequest(ctx context.Context, a Actor, conversationID, uid int64, approve bool) error {
	g, err := s.inGroupAs(ctx, a, conversationID, func(g *groupTx) error {
		if err := g.require(RightInvite); err != nil {
			return err
		}
		var asked []model.ChatJoinRequest
		if err := g.tx.Raw(`DELETE FROM chat_join_request WHERE conversation_id = ? AND user_id = ? RETURNING *`, g.conv.ID, uid).Scan(&asked).Error; err != nil {
			return err
		}
		if len(asked) == 0 {
			return ErrNotFound
		}
		if !approve {
			return g.log(model.AdminJoinDeclined, &uid, nil)
		}
		if err := g.log(model.AdminJoinApproved, &uid, nil); err != nil {
			return err
		}
		if m, err := g.member(uid); err != nil || m != nil {
			return err
		}
		return g.admit(s, ctx, uid, entry{by: a.UserID, site: a.Site, action: joinedVia(asked[0].InviteLinkID)})
	})
	if err != nil {
		return err
	}
	s.rosters.changed(g)
	s.tellAdmins(ctx, conversationID)
	return nil
}

type LinkInput struct {
	Title            *string
	RequiresApproval bool
	UsageLimit       *int32
	ExpiresAt        *time.Time
}

func (s *Service) CreateInviteLink(ctx context.Context, a Actor, conversationID int64, in LinkInput) (*dto.InviteLink, error) {
	if in.Title != nil {
		t := strings.TrimSpace(*in.Title)
		if content.UTF16Len(t) > 32 {
			return nil, &InvalidError{Field: "title", Reason: "at most 32 characters"}
		}
		in.Title = &t
	}
	if in.UsageLimit != nil && (*in.UsageLimit < 1 || *in.UsageLimit > maxGroupMembers) {
		return nil, &InvalidError{Field: "usage_limit", Reason: "must be 1-10000"}
	}
	raw := make([]byte, 12)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	link := model.ChatInviteLink{ConversationID: conversationID, Code: base64.RawURLEncoding.EncodeToString(raw), CreatorID: a.UserID,
		Title: in.Title, RequiresApproval: in.RequiresApproval, UsageLimit: in.UsageLimit, ExpiresAt: in.ExpiresAt}
	_, err := s.inGroupIn(ctx, a, conversationID, func(g *groupTx) error {
		if err := g.require(RightInvite); err != nil {
			return err
		}
		if in.ExpiresAt != nil && !in.ExpiresAt.After(g.now) {
			return &InvalidError{Field: "expires_at", Reason: "must be in the future"}
		}
		var active int64
		if err := usableLinks(g.tx, g.now).Where("conversation_id = ?", g.conv.ID).Count(&active).Error; err != nil {
			return err
		}
		if active >= maxActiveLinks {
			return notPermitted("a group can have at most 50 invite links in use")
		}
		link.CreatedAt = g.now
		link.ID = 0
		if err := g.tx.Create(&link).Error; err != nil {
			return err
		}
		return g.log(model.AdminLinkCreated, nil, map[string]any{"invite_link_id": dto.ID(link.ID)})
	})
	if err != nil {
		return nil, err
	}
	v := linkView(link)
	return &v, nil
}

func usableLinks(db *gorm.DB, now time.Time) *gorm.DB {
	return db.Model(&model.ChatInviteLink{}).
		Where("revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?) AND (usage_limit IS NULL OR usage_count < usage_limit)", now)
}

func linkView(l model.ChatInviteLink) dto.InviteLink {
	return dto.InviteLink{Object: "invite_link", ID: dto.ID(l.ID), Code: l.Code, CreatorID: dto.ID(l.CreatorID), Title: l.Title,
		RequiresApproval: l.RequiresApproval, UsageLimit: l.UsageLimit, UsageCount: l.UsageCount, ExpiresAt: l.ExpiresAt, CreatedAt: l.CreatedAt}
}

func (s *Service) InviteLinks(ctx context.Context, a Actor, conversationID int64) ([]dto.InviteLink, []dto.User, error) {
	db := s.db.WithContext(ctx)
	if err := s.adminOf(db, conversationID, a); err != nil {
		return nil, nil, err
	}
	var rows []model.ChatInviteLink
	if err := usableLinks(db, s.now()).Where("conversation_id = ?", conversationID).Order("id DESC").Find(&rows).Error; err != nil {
		return nil, nil, err
	}
	out := make([]dto.InviteLink, len(rows))
	ids := make([]int64, len(rows))
	for i, l := range rows {
		out[i], ids[i] = linkView(l), l.CreatorID
	}
	users, err := s.userViews(ctx, ids)
	return out, users, err
}

func (s *Service) RevokeInviteLink(ctx context.Context, a Actor, conversationID, linkID int64) error {
	_, err := s.inGroupAs(ctx, a, conversationID, func(g *groupTx) error {
		if err := g.require(RightInvite); err != nil {
			return err
		}
		res := g.tx.Model(&model.ChatInviteLink{}).Where("id = ? AND conversation_id = ? AND revoked_at IS NULL", linkID, g.conv.ID).Update("revoked_at", g.now)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		return g.log(model.AdminLinkRevoked, nil, map[string]any{"invite_link_id": dto.ID(linkID)})
	})
	return err
}

func (s *Service) usableLink(db *gorm.DB, code string) (*model.ChatInviteLink, error) {
	var links []model.ChatInviteLink
	if err := usableLinks(db, s.now()).Where("code = ?", code).Limit(1).Find(&links).Error; err != nil {
		return nil, err
	}
	if len(links) == 0 {
		return nil, ErrNotFound
	}
	return &links[0], nil
}

func (s *Service) Invite(ctx context.Context, a Actor, code string) (*dto.GroupPreview, error) {
	db := s.db.WithContext(ctx)
	link, err := s.usableLink(db, code)
	if err != nil {
		return nil, err
	}
	var conv model.ChatConversation
	var group model.ChatGroup
	if err := db.Where("id = ? AND deleted_at IS NULL", link.ConversationID).Limit(1).Find(&conv).Error; err != nil {
		return nil, err
	}
	if err := db.Where("conversation_id = ? AND suspended_at IS NULL", link.ConversationID).Limit(1).Find(&group).Error; err != nil {
		return nil, err
	}
	if conv.ID == 0 || group.ConversationID == 0 {
		return nil, ErrNotFound
	}
	return s.preview(db, a.UserID, conv, group, link.RequiresApproval)
}

func (s *Service) JoinByInvite(ctx context.Context, a Actor, code string) (int64, string, error) {
	link, err := s.usableLink(s.db.WithContext(ctx), code)
	if err != nil {
		return 0, "", err
	}
	outcome, err := s.join(ctx, a, link.ConversationID, func(g *groupTx) (bool, *int64, error) {
		var waiting int64
		if err := g.tx.Model(&model.ChatJoinRequest{}).Where("conversation_id = ? AND user_id = ?", g.conv.ID, a.UserID).Count(&waiting).Error; err != nil {
			return false, nil, err
		}
		if waiting > 0 && link.RequiresApproval {
			return true, &link.ID, nil
		}
		// Counted under the group's lock, so a link for one is used by one.
		res := usableLinks(g.tx, g.now).Where("id = ?", link.ID).Update("usage_count", gorm.Expr("usage_count + 1"))
		if res.Error != nil {
			return false, nil, res.Error
		}
		if res.RowsAffected == 0 {
			return false, nil, ErrNotFound
		}
		return link.RequiresApproval, &link.ID, nil
	})
	return link.ConversationID, outcome, err
}

type BanInput struct {
	UserID      int64
	Reason      *string
	ExpiresAt   *time.Time
	DeleteHours int
}

func (s *Service) Ban(ctx context.Context, a Actor, conversationID int64, in BanInput) error {
	if in.UserID <= 0 {
		return &InvalidError{Field: "user_id", Reason: "must be positive"}
	}
	if in.Reason != nil && content.UTF16Len(*in.Reason) > 200 {
		return &InvalidError{Field: "reason", Reason: "at most 200 characters"}
	}
	if in.DeleteHours < 0 || in.DeleteHours > 168 {
		return &InvalidError{Field: "delete_hours", Reason: "must be 0-168"}
	}
	g, err := s.inGroupAs(ctx, a, conversationID, func(g *groupTx) error {
		m, err := g.outranked(in.UserID, RightBanMembers)
		if err != nil {
			return err
		}
		if m != nil {
			if err := g.depose(m); err != nil {
				return err
			}
		}
		if in.ExpiresAt != nil && !in.ExpiresAt.After(g.now) {
			return &InvalidError{Field: "expires_at", Reason: "must be in the future"}
		}
		ban := model.ChatBan{ConversationID: g.conv.ID, UserID: in.UserID, BannedByID: a.UserID, Reason: in.Reason, ExpiresAt: in.ExpiresAt, CreatedAt: g.now}
		if err := g.tx.Omit("Conversation").Save(&ban).Error; err != nil {
			return err
		}
		if err := g.log(model.AdminMemberBanned, &in.UserID, map[string]any{"expires_at": in.ExpiresAt, "reason": in.Reason}); err != nil {
			return err
		}
		if err := g.tx.Where("conversation_id = ? AND user_id = ?", g.conv.ID, in.UserID).Delete(&model.ChatJoinRequest{}).Error; err != nil {
			return err
		}
		if m != nil {
			if err := g.expel(s, ctx, m, a.UserID, a.Site, ReasonBanned); err != nil {
				return err
			}
		}
		if in.DeleteHours == 0 {
			return nil
		}
		var recent []model.ChatMessage
		if err := g.tx.Where("conversation_id = ? AND sender_id = ? AND kind = ? AND deleted_at IS NULL AND created_at > ?",
			g.conv.ID, in.UserID, model.MessageKindMessage, g.now.Add(-time.Duration(in.DeleteHours)*time.Hour)).
			Order("seq").Limit(5000).Find(&recent).Error; err != nil {
			return err
		}
		_, err = g.erase(recent)
		return err
	})
	if err == nil {
		s.rosters.changed(g)
	}
	return err
}

func (s *Service) Unban(ctx context.Context, a Actor, conversationID, uid int64) error {
	_, err := s.inGroupAs(ctx, a, conversationID, func(g *groupTx) error {
		if err := g.require(RightBanMembers); err != nil {
			return err
		}
		res := g.tx.Where("conversation_id = ? AND user_id = ?", g.conv.ID, uid).Delete(&model.ChatBan{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrNotFound
		}
		return g.log(model.AdminMemberUnbanned, &uid, nil)
	})
	return err
}

type BanPage struct {
	Items []dto.Ban
	Users []dto.User
}

func (s *Service) Bans(ctx context.Context, a Actor, conversationID int64) (*BanPage, error) {
	db := s.db.WithContext(ctx)
	if err := s.adminOf(db, conversationID, a); err != nil {
		return nil, err
	}
	var rows []model.ChatBan
	if err := db.Where("conversation_id = ? AND (expires_at IS NULL OR expires_at > ?)", conversationID, s.now()).
		Order("created_at DESC, user_id").Limit(1000).Find(&rows).Error; err != nil {
		return nil, err
	}
	page := &BanPage{Items: make([]dto.Ban, len(rows))}
	var ids []int64
	for i, b := range rows {
		ids = append(ids, b.UserID, b.BannedByID)
		page.Items[i] = dto.Ban{UserID: dto.ID(b.UserID), BannedByID: dto.ID(b.BannedByID), Reason: b.Reason, ExpiresAt: b.ExpiresAt, CreatedAt: b.CreatedAt}
	}
	slices.Sort(ids)
	var err error
	page.Users, err = s.userViews(ctx, slices.Compact(ids))
	return page, err
}

type AdminLogPage struct {
	Items      []dto.AdminAction
	Users      []dto.User
	NextCursor string
}

func (s *Service) AdminLog(ctx context.Context, a Actor, conversationID, before int64, limit int) (*AdminLogPage, error) {
	limit = min(clampLimit(limit), maxAdminLogPage)
	db := s.db.WithContext(ctx)
	if err := s.adminOf(db, conversationID, a); err != nil {
		return nil, err
	}
	q := db.Where("conversation_id = ?", conversationID)
	if before > 0 {
		q = q.Where("id < ?", before)
	}
	var rows []model.ChatAdminAction
	if err := q.Order("id DESC").Limit(limit + 1).Find(&rows).Error; err != nil {
		return nil, err
	}
	page := &AdminLogPage{}
	if len(rows) > limit {
		rows = rows[:limit]
		page.NextCursor = itoa(rows[limit-1].ID)
	}
	page.Items = make([]dto.AdminAction, len(rows))
	var ids []int64
	for i, r := range rows {
		ids = append(ids, r.ActorID)
		if r.TargetUserID != nil {
			ids = append(ids, *r.TargetUserID)
		}
		page.Items[i] = dto.AdminAction{ID: dto.ID(r.ID), ActorID: dto.ID(r.ActorID), Action: r.Action, TargetUserID: dto.IDPtr(r.TargetUserID),
			Data: []byte(r.Data), CreatedAt: r.CreatedAt}
	}
	var err error
	page.Users, err = s.userViews(ctx, ids)
	return page, err
}
