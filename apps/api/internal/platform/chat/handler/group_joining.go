package handler

import (
	"context"
	"time"

	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/service"
)

type directoryInput struct {
	Q      string `query:"q" maxLength:"64" doc:"in the title, the description or the handle"`
	Cursor string `query:"cursor" maxLength:"64" doc:"next_cursor from the previous page"`
	Limit  int    `query:"limit" minimum:"0" maximum:"100" doc:"page size, default 50"`
	All    bool   `query:"all" doc:"also private and suspended groups; only for site administrators"`
}

type GroupListBody struct {
	Object     string             `json:"object" enum:"list"`
	Items      []dto.GroupPreview `json:"items"`
	NextCursor *string            `json:"next_cursor,omitempty"`
}

type directoryOutput struct{ Body GroupListBody }

func (h *Handler) directory(ctx context.Context, in *directoryInput) (*directoryOutput, error) {
	a, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	p, err := h.opt.Chat.Directory(ctx, a, in.Q, in.Cursor, in.Limit, in.All)
	if err != nil {
		return nil, fail(ctx, "group directory", err)
	}
	return &directoryOutput{Body: GroupListBody{Object: "list", Items: p.Items, NextCursor: nextCursor(p.NextCursor)}}, nil
}

type previewOutput struct{ Body dto.GroupPreview }

type groupRefInput struct {
	ID string `path:"id" pattern:"^([0-9]{1,20}|[A-Za-z][A-Za-z0-9_]{2,31})$" doc:"Conversation id, or the group's handle with case ignored."`
}

func (h *Handler) publicGroup(ctx context.Context, in *groupRefInput) (*previewOutput, error) {
	a, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	p, err := h.opt.Chat.PublicGroup(ctx, a, in.ID)
	if err != nil {
		return nil, fail(ctx, "public group", err)
	}
	return &previewOutput{Body: *p}, nil
}

type JoinedBody struct {
	Object         string `json:"object" enum:"group_join"`
	ConversationID string `json:"conversation_id"`
	Status         string `json:"status" enum:"joined,requested" doc:"requested: an administrator decides; the caller gets a group_joined update when let in"`
}

type joinedOutput struct{ Body JoinedBody }

func joinedBody(id int64, status string) *joinedOutput {
	return &joinedOutput{Body: JoinedBody{Object: "group_join", ConversationID: dto.ID(id), Status: status}}
}

func (h *Handler) joinPublicGroup(ctx context.Context, in *IDPath) (*joinedOutput, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	status, err := h.opt.Chat.JoinPublicGroup(ctx, a, id)
	if err != nil {
		return nil, fail(ctx, "join group", err)
	}
	return joinedBody(id, status), nil
}

type codeInput struct {
	Code string `path:"code" pattern:"^[A-Za-z0-9_-]{8,64}$" doc:"The invite code."`
}

func (h *Handler) invite(ctx context.Context, in *codeInput) (*previewOutput, error) {
	a, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	p, err := h.opt.Chat.Invite(ctx, a, in.Code)
	if err != nil {
		return nil, fail(ctx, "invite", err)
	}
	return &previewOutput{Body: *p}, nil
}

func (h *Handler) joinInvite(ctx context.Context, in *codeInput) (*joinedOutput, error) {
	a, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, status, err := h.opt.Chat.JoinByInvite(ctx, a, in.Code)
	if err != nil {
		return nil, fail(ctx, "join by invite", err)
	}
	return joinedBody(id, status), nil
}

type InviteLinkListBody struct {
	Object string           `json:"object" enum:"list"`
	Items  []dto.InviteLink `json:"items"`
	Users  []dto.User       `json:"users"`
}

type inviteLinksOutput struct{ Body InviteLinkListBody }

func (h *Handler) inviteLinks(ctx context.Context, in *IDPath) (*inviteLinksOutput, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	links, users, err := h.opt.Chat.InviteLinks(ctx, a, id)
	if err != nil {
		return nil, fail(ctx, "invite links", err)
	}
	return &inviteLinksOutput{Body: InviteLinkListBody{Object: "list", Items: links, Users: users}}, nil
}

type createLinkInput struct {
	IDPath
	Body struct {
		Title            *string    `json:"title,omitempty" maxLength:"128" doc:"a label for administrators, at most 32 characters"`
		RequiresApproval bool       `json:"requires_approval,omitempty"`
		UsageLimit       *int32     `json:"usage_limit,omitempty" minimum:"1" maximum:"10000"`
		ExpiresAt        *time.Time `json:"expires_at,omitempty"`
	}
}

type linkOutput struct{ Body dto.InviteLink }

func (h *Handler) createInviteLink(ctx context.Context, in *createLinkInput) (*linkOutput, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	b := in.Body
	l, err := h.opt.Chat.CreateInviteLink(ctx, a, id, service.LinkInput{Title: b.Title, RequiresApproval: b.RequiresApproval, UsageLimit: b.UsageLimit, ExpiresAt: timePtr(b.ExpiresAt)})
	if err != nil {
		return nil, fail(ctx, "create invite link", err)
	}
	return &linkOutput{Body: *l}, nil
}

type linkInput struct {
	IDPath
	LinkID string `path:"link_id" pattern:"^[0-9]+$" maxLength:"20" doc:"Invite link id."`
}

func (h *Handler) revokeInviteLink(ctx context.Context, in *linkInput) (*struct{}, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	link, err := parseID(ctx, "link_id", in.LinkID)
	if err != nil {
		return nil, err
	}
	return done(ctx, "revoke invite link", h.opt.Chat.RevokeInviteLink(ctx, a, id, link))
}

type JoinRequestListBody struct {
	Object string            `json:"object" enum:"list"`
	Items  []dto.JoinRequest `json:"items"`
	Users  []dto.User        `json:"users"`
}

type joinRequestsOutput struct{ Body JoinRequestListBody }

func (h *Handler) joinRequests(ctx context.Context, in *IDPath) (*joinRequestsOutput, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	p, err := h.opt.Chat.JoinRequests(ctx, a, id)
	if err != nil {
		return nil, fail(ctx, "join requests", err)
	}
	return &joinRequestsOutput{Body: JoinRequestListBody{Object: "list", Items: p.Items, Users: p.Users}}, nil
}

type decideInput struct {
	IDPath
	UserPath
	Body struct {
		Approve bool `json:"approve"`
	}
}

func (h *Handler) decideJoinRequest(ctx context.Context, in *decideInput) (*struct{}, error) {
	a, id, uid, err := h.targetUser(ctx, in.ID, in.UserID)
	if err != nil {
		return nil, err
	}
	return done(ctx, "decide join request", h.opt.Chat.DecideJoinRequest(ctx, a, id, uid, in.Body.Approve))
}
