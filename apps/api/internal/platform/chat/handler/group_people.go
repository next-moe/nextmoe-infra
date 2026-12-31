package handler

import (
	"context"
	"time"

	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/service"
)

type membersInput struct {
	IDPath
	Q      string `query:"q" maxLength:"64" doc:"search by name instead of paging"`
	Role   string `query:"role" enum:"admin" doc:"admin: only the owner and the administrators"`
	Cursor string `query:"cursor" maxLength:"128" doc:"next_cursor from the previous page"`
	Limit  int    `query:"limit" minimum:"0" maximum:"100" doc:"page size, default 50"`
}

type MemberListBody struct {
	Object     string       `json:"object" enum:"list"`
	Items      []dto.Member `json:"items"`
	Users      []dto.User   `json:"users"`
	NextCursor *string      `json:"next_cursor,omitempty"`
}

type membersOutput struct{ Body MemberListBody }

func (h *Handler) members(ctx context.Context, in *membersInput) (*membersOutput, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	var p *service.MemberPage
	if in.Q != "" {
		p, err = h.opt.Chat.SearchMembers(ctx, a, id, in.Q, in.Limit)
	} else {
		p, err = h.opt.Chat.Members(ctx, a, id, in.Role, in.Cursor, in.Limit)
	}
	if err != nil {
		return nil, fail(ctx, "members", err)
	}
	return &membersOutput{Body: MemberListBody{Object: "list", Items: p.Members, Users: p.Users, NextCursor: nextCursor(p.NextCursor)}}, nil
}

type addMembersInput struct {
	IDPath
	Body struct {
		UserIDs []string `json:"user_ids" minItems:"1" maxItems:"100"`
	}
}

type invitedOutput struct {
	Body struct {
		Object string          `json:"object" enum:"list"`
		Items  []InviteOutcome `json:"items"`
	}
}

func (h *Handler) addMembers(ctx context.Context, in *addMembersInput) (*invitedOutput, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	ids, err := userIDs(ctx, in.Body.UserIDs)
	if err != nil {
		return nil, err
	}
	rs, err := h.opt.Chat.AddMembers(ctx, a, id, ids)
	if err != nil {
		return nil, fail(ctx, "add members", err)
	}
	out := &invitedOutput{}
	out.Body.Object, out.Body.Items = "list", outcomes(rs)
	return out, nil
}

type updateMemberInput struct {
	IDPath
	UserPath
	Body struct {
		Role            *string          `json:"role,omitempty" enum:"admin,member" doc:"taken away only by the owner; given by an administrator who may add others"`
		AdminRights     *dto.AdminRights `json:"admin_rights,omitempty" doc:"what they may do as an administrator; appointing without it gives everything but add_admins"`
		Tag             *string          `json:"tag,omitempty" maxLength:"64" doc:"at most 16 characters, empty removes it; on oneself it needs the group's edit_tag"`
		Restricted      *bool            `json:"restricted,omitempty" doc:"true stops them from sending and reacting, false lifts it"`
		RestrictedUntil *time.Time       `json:"restricted_until,omitempty" doc:"with restricted=true: until when; omit to restrict until lifted"`
	}
}

type MemberBody struct {
	Object string `json:"object" enum:"member"`
	dto.Member
}

type memberOutput struct{ Body MemberBody }

func (h *Handler) updateMember(ctx context.Context, in *updateMemberInput) (*memberOutput, error) {
	a, id, uid, err := h.targetUser(ctx, in.ID, in.UserID)
	if err != nil {
		return nil, err
	}
	m, err := h.opt.Chat.UpdateMember(ctx, a, id, uid, service.MemberPatch{Role: in.Body.Role, AdminRights: in.Body.AdminRights, Tag: in.Body.Tag, Restricted: in.Body.Restricted, RestrictedUntil: timePtr(in.Body.RestrictedUntil)})
	if err != nil {
		return nil, fail(ctx, "update member", err)
	}
	return &memberOutput{Body: MemberBody{Object: "member", Member: *m}}, nil
}

type memberInput struct {
	IDPath
	UserPath
}

func (h *Handler) removeMember(ctx context.Context, in *memberInput) (*struct{}, error) {
	a, id, uid, err := h.targetUser(ctx, in.ID, in.UserID)
	if err != nil {
		return nil, err
	}
	return done(ctx, "remove member", h.opt.Chat.RemoveMember(ctx, a, id, uid))
}

func (h *Handler) leaveGroup(ctx context.Context, in *IDPath) (*struct{}, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	return done(ctx, "leave group", h.opt.Chat.LeaveGroup(ctx, a, id))
}

type transferInput struct {
	IDPath
	Body struct {
		UserID string `json:"user_id" pattern:"^[0-9]+$" maxLength:"20"`
	}
}

func (h *Handler) transferGroup(ctx context.Context, in *transferInput) (*struct{}, error) {
	a, id, uid, err := h.targetUser(ctx, in.ID, in.Body.UserID)
	if err != nil {
		return nil, err
	}
	return done(ctx, "transfer group", h.opt.Chat.TransferGroup(ctx, a, id, uid))
}

type BanListBody struct {
	Object string     `json:"object" enum:"list"`
	Items  []dto.Ban  `json:"items"`
	Users  []dto.User `json:"users"`
}

type bansOutput struct{ Body BanListBody }

func (h *Handler) bans(ctx context.Context, in *IDPath) (*bansOutput, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	p, err := h.opt.Chat.Bans(ctx, a, id)
	if err != nil {
		return nil, fail(ctx, "bans", err)
	}
	return &bansOutput{Body: BanListBody{Object: "list", Items: p.Items, Users: p.Users}}, nil
}

type banInput struct {
	IDPath
	Body struct {
		UserID      string     `json:"user_id" pattern:"^[0-9]+$" maxLength:"20"`
		Reason      *string    `json:"reason,omitempty" maxLength:"800" doc:"at most 200 characters; only administrators see it"`
		ExpiresAt   *time.Time `json:"expires_at,omitempty" doc:"omit to ban until lifted"`
		DeleteHours int        `json:"delete_hours,omitempty" minimum:"0" maximum:"168" doc:"also delete what they sent in the last so many hours"`
	}
}

func (h *Handler) ban(ctx context.Context, in *banInput) (*struct{}, error) {
	a, id, uid, err := h.targetUser(ctx, in.ID, in.Body.UserID)
	if err != nil {
		return nil, err
	}
	return done(ctx, "ban", h.opt.Chat.Ban(ctx, a, id, service.BanInput{UserID: uid, Reason: in.Body.Reason, ExpiresAt: timePtr(in.Body.ExpiresAt), DeleteHours: in.Body.DeleteHours}))
}

func (h *Handler) unban(ctx context.Context, in *memberInput) (*struct{}, error) {
	a, id, uid, err := h.targetUser(ctx, in.ID, in.UserID)
	if err != nil {
		return nil, err
	}
	return done(ctx, "unban", h.opt.Chat.Unban(ctx, a, id, uid))
}

type AdminLogBody struct {
	Object     string            `json:"object" enum:"list"`
	Items      []dto.AdminAction `json:"items"`
	Users      []dto.User        `json:"users"`
	NextCursor *string           `json:"next_cursor,omitempty"`
}

type adminLogOutput struct{ Body AdminLogBody }

type adminLogInput struct {
	IDPath
	Cursor string `query:"cursor" pattern:"^[0-9]*$" maxLength:"20" doc:"next_cursor from the previous page"`
	Limit  int    `query:"limit" minimum:"0" maximum:"100" doc:"page size, default 50"`
}

func (h *Handler) adminLog(ctx context.Context, in *adminLogInput) (*adminLogOutput, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	before, _ := dto.ParseID(in.Cursor)
	p, err := h.opt.Chat.AdminLog(ctx, a, id, before, in.Limit)
	if err != nil {
		return nil, fail(ctx, "admin log", err)
	}
	return &adminLogOutput{Body: AdminLogBody{Object: "list", Items: p.Items, Users: p.Users, NextCursor: nextCursor(p.NextCursor)}}, nil
}

type readersOutput struct{ Body MemberListBody }

func (h *Handler) readBy(ctx context.Context, in *MessagePath) (*readersOutput, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	res, err := h.opt.Chat.ReadBy(ctx, a, id)
	if err != nil {
		return nil, fail(ctx, "read by", err)
	}
	return &readersOutput{Body: MemberListBody{Object: "list", Items: res.Readers, Users: res.Users}}, nil
}
