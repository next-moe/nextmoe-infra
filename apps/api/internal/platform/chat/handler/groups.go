package handler

import (
	"context"
	"net/http"
	"time"

	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/service"

	"github.com/danielgtaylor/huma/v2"
)

func (h *Handler) registerGroups(api huma.API) {
	op := func(id, method, path, summary, description string) huma.Operation {
		o := huma.Operation{OperationID: id, Method: method, Path: path, Tags: []string{"groups"}, Errors: writeErrs, Summary: summary, Description: description}
		if method == http.MethodGet {
			o.Errors = readErrs
		}
		return o
	}
	created := func(o huma.Operation) huma.Operation { o.DefaultStatus = http.StatusCreated; return o }
	empty := func(o huma.Operation) huma.Operation { o.DefaultStatus = http.StatusNoContent; return o }
	const conv = "/v2/chat/conversations/{id}"

	huma.Register(api, created(op("createChatGroup", http.MethodPost, "/v2/chat/conversations", "Create a group and invite people to it",
		"Needs may_create_group (GET /v2/chat/state). Each person named joins at once or is only invited, by their own allow_group_invites setting.")), h.createGroup)
	huma.Register(api, op("updateChatGroup", http.MethodPatch, conv, "Change a group's title, description, photo and settings", ""), h.updateGroup)
	huma.Register(api, empty(op("dissolveChatGroup", http.MethodDelete, conv, "Dissolve a group; only its owner can, and it cannot be undone", "")), h.dissolveGroup)
	huma.Register(api, op("listChatGroupUpdates", http.MethodGet, conv+"/updates", "The group's own update stream after a position",
		"Every update carries all it takes to apply it. too_long means the position is older than the kept stream (30 days): reload the newest messages instead."), h.groupUpdates)
	huma.Register(api, op("listChatMembers", http.MethodGet, conv+"/members", "A group's members: the owner, then administrators, then everyone by joining time",
		"With q: up to 20 members whose name contains it, those starting with it first, for completing a mention. A changed name is found within 5 minutes."), h.members)
	huma.Register(api, op("addChatMembers", http.MethodPost, conv+"/members", "Invite people to a group; the answer says what became of each", ""), h.addMembers)
	huma.Register(api, op("updateChatMember", http.MethodPatch, conv+"/members/{user_id}", "Change a member's role, or stop them from sending", ""), h.updateMember)
	huma.Register(api, empty(op("removeChatMember", http.MethodDelete, conv+"/members/{user_id}", "Remove a member; they may come back unless banned", "")), h.removeMember)
	huma.Register(api, empty(op("leaveChatGroup", http.MethodPost, conv+"/leave", "Leave a group; its owner hands it over or dissolves it first", "")), h.leaveGroup)
	huma.Register(api, empty(op("transferChatGroup", http.MethodPut, conv+"/owner", "Hand the group over to another member; the caller stays on as an administrator", "")), h.transferGroup)
	huma.Register(api, op("listChatBans", http.MethodGet, conv+"/bans", "Who is banned from the group", ""), h.bans)
	huma.Register(api, empty(op("banChatMember", http.MethodPost, conv+"/bans", "Ban someone, member or not: they are removed and cannot join by any route", "")), h.ban)
	huma.Register(api, empty(op("unbanChatMember", http.MethodDelete, conv+"/bans/{user_id}", "Lift a ban", "")), h.unban)
	huma.Register(api, op("listChatInviteLinks", http.MethodGet, conv+"/invite-links", "The group's invite links in use", ""), h.inviteLinks)
	huma.Register(api, created(op("createChatInviteLink", http.MethodPost, conv+"/invite-links", "Create an invite link", "")), h.createInviteLink)
	huma.Register(api, empty(op("revokeChatInviteLink", http.MethodDelete, conv+"/invite-links/{link_id}", "Revoke an invite link", "")), h.revokeInviteLink)
	huma.Register(api, op("listChatJoinRequests", http.MethodGet, conv+"/join-requests", "People waiting to be let in, the longest waiting first; at most 100", ""), h.joinRequests)
	huma.Register(api, empty(op("decideChatJoinRequest", http.MethodPost, conv+"/join-requests/{user_id}", "Let someone in or turn them down; they are not told of a refusal", "")), h.decideJoinRequest)
	huma.Register(api, op("listChatMentions", http.MethodGet, conv+"/mentions", "Where the caller is mentioned or answered and has not read it, oldest first; at most 100", ""), h.mentions)
	huma.Register(api, op("readChatMentions", http.MethodPost, conv+"/mentions/read", "Mark single mentions read without moving the read position", ""), h.readMentions)
	huma.Register(api, op("listChatAdminLog", http.MethodGet, conv+"/admin-log", "What the group's administrators did, newest first; kept for 90 days", ""), h.adminLog)
	huma.Register(api, op("reportChatGroup", http.MethodPost, conv+"/report", "Report a group for its name, description, photo or purpose", ""), h.reportGroup)
	huma.Register(api, op("listChatMessageReaders", http.MethodGet, "/v2/chat/messages/{id}/read-by", "Who has read a message", "Only while group.features.read_by is on, and for 7 days after the message."), h.readBy)
	huma.Register(api, op("listChatGroups", http.MethodGet, "/v2/chat/groups", "The public groups, largest first", ""), h.directory)
	huma.Register(api, op("getChatGroup", http.MethodGet, "/v2/chat/groups/{id}", "A public group, by conversation id or by handle, as someone outside it sees it", ""), h.publicGroup)
	huma.Register(api, op("joinChatGroup", http.MethodPost, "/v2/chat/groups/{id}/join", "Join a public group, or ask to", ""), h.joinPublicGroup)
	huma.Register(api, empty(op("suspendChatGroup", http.MethodPut, "/v2/chat/groups/{id}/suspension", "Suspend or restore any group",
		"For platform staff holding chat.group_moderate. It does not let them read the group.")), h.suspendGroup)
	huma.Register(api, op("getChatInvite", http.MethodGet, "/v2/chat/invites/{code}", "The group an invite code leads to", "404 when the code was revoked, has expired or is used up."), h.invite)
	huma.Register(api, op("joinChatInvite", http.MethodPost, "/v2/chat/invites/{code}/join", "Join by an invite code, or ask to", ""), h.joinInvite)
}

// UserPath is exported for huma, like IDPath.
type UserPath struct {
	UserID string `path:"user_id" pattern:"^[0-9]+$" maxLength:"20" doc:"User id."`
}

func (h *Handler) target(ctx context.Context, conversation string) (service.Actor, int64, error) {
	a, err := actorFrom(ctx)
	if err != nil {
		return a, 0, err
	}
	id, err := parseID(ctx, "id", conversation)
	return a, id, err
}

func (h *Handler) targetUser(ctx context.Context, conversation, user string) (service.Actor, int64, int64, error) {
	a, id, err := h.target(ctx, conversation)
	if err != nil {
		return a, 0, 0, err
	}
	uid, err := parseID(ctx, "user_id", user)
	return a, id, uid, err
}

func done(ctx context.Context, op string, err error) (*struct{}, error) {
	if err != nil {
		return nil, fail(ctx, op, err)
	}
	return nil, nil
}

func nextCursor(c string) *string {
	if c == "" {
		return nil
	}
	return &c
}

func userIDs(ctx context.Context, raw []string) ([]int64, error) {
	ids := make([]int64, len(raw))
	for i, r := range raw {
		id, ok := dto.ParseID(r)
		if !ok {
			return nil, fail(ctx, "user ids", &service.InvalidError{Field: "user_ids", Reason: "must be positive decimal ids"})
		}
		ids[i] = id
	}
	return ids, nil
}

type PermissionsPatch struct {
	Send      *bool `json:"send,omitempty"`
	SendMedia *bool `json:"send_media,omitempty"`
	SendLinks *bool `json:"send_links,omitempty"`
	React     *bool `json:"react,omitempty"`
	Invite    *bool `json:"invite,omitempty"`
	Pin       *bool `json:"pin,omitempty"`
	EditInfo  *bool `json:"edit_info,omitempty"`
	EditTag   *bool `json:"edit_tag,omitempty"`
}

type GroupPatch struct {
	About                      *string           `json:"about,omitempty" maxLength:"1024" doc:"at most 255 UTF-16 code units; empty clears it"`
	PhotoImageHash             *string           `json:"photo_image_hash,omitempty" pattern:"^([0-9a-f]{64})?$" doc:"an image uploaded with POST /v2/chat/images; empty clears it"`
	Visibility                 *string           `json:"visibility,omitempty" enum:"private,public" doc:"default private; only the owner can change it"`
	Handle                     *string           `json:"handle,omitempty" pattern:"^([A-Za-z][A-Za-z0-9_]{2,31})?$" doc:"the name in a public group's address, case ignored; empty gives it up, as making the group private does. Only the owner can change it"`
	JoinRequiresApproval       *bool             `json:"join_requires_approval,omitempty"`
	HistoryVisibleToNewMembers *bool             `json:"history_visible_to_new_members,omitempty" doc:"default true"`
	NewMemberLimits            *bool             `json:"new_member_limits,omitempty" doc:"default true"`
	SlowModeSeconds            *int32            `json:"slow_mode_seconds,omitempty" enum:"0,5,10,30,60,300,900,3600"`
	Permissions                *PermissionsPatch `json:"permissions,omitempty"`
}

func (p GroupPatch) input(title *string) service.GroupInput {
	in := service.GroupInput{Title: title, About: p.About, PhotoImageHash: p.PhotoImageHash, Visibility: p.Visibility, Handle: p.Handle,
		JoinRequiresApproval: p.JoinRequiresApproval, HistoryVisible: p.HistoryVisibleToNewMembers, NewMemberLimits: p.NewMemberLimits, SlowModeSeconds: p.SlowModeSeconds}
	if m := p.Permissions; m != nil {
		in.CanSend, in.CanSendMedia, in.CanSendLinks, in.CanReact = m.Send, m.SendMedia, m.SendLinks, m.React
		in.CanInvite, in.CanPin, in.CanEditInfo, in.CanEditTag = m.Invite, m.Pin, m.EditInfo, m.EditTag
	}
	return in
}

type InviteOutcome struct {
	UserID string `json:"user_id"`
	Status string `json:"status" enum:"added,invited,refused" doc:"invited: they decide in their message requests; refused: they cannot be invited by the caller"`
}

func outcomes(rs []service.InviteResult) []InviteOutcome {
	out := make([]InviteOutcome, len(rs))
	for i, r := range rs {
		out[i] = InviteOutcome{UserID: dto.ID(r.UserID), Status: r.Status}
	}
	return out
}

type createGroupInput struct {
	Body struct {
		Title     string   `json:"title" minLength:"1" maxLength:"512" doc:"1-128 UTF-16 code units"`
		MemberIDs []string `json:"member_ids,omitempty" maxItems:"100"`
		GroupPatch
	}
}

type CreatedGroupBody struct {
	dto.ConversationDetail
	Users   []dto.User      `json:"users"`
	Invited []InviteOutcome `json:"invited"`
}

type createdGroupOutput struct{ Body CreatedGroupBody }

func (h *Handler) createGroup(ctx context.Context, in *createGroupInput) (*createdGroupOutput, error) {
	a, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	ids, err := userIDs(ctx, in.Body.MemberIDs)
	if err != nil {
		return nil, err
	}
	res, invited, err := h.opt.Chat.CreateGroup(ctx, a, in.Body.input(&in.Body.Title), ids)
	if err != nil {
		return nil, fail(ctx, "create group", err)
	}
	return &createdGroupOutput{Body: CreatedGroupBody{ConversationDetail: res.Conversation, Users: res.Users, Invited: outcomes(invited)}}, nil
}

type updateGroupInput struct {
	IDPath
	Body struct {
		Title *string `json:"title,omitempty" minLength:"1" maxLength:"512" doc:"1-128 UTF-16 code units"`
		GroupPatch
	}
}

func (h *Handler) updateGroup(ctx context.Context, in *updateGroupInput) (*conversationOutput, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	res, err := h.opt.Chat.UpdateGroup(ctx, a, id, in.Body.input(in.Body.Title))
	if err != nil {
		return nil, fail(ctx, "update group", err)
	}
	return &conversationOutput{Body: ConversationBody{ConversationDetail: res.Conversation, Users: res.Users}}, nil
}

func (h *Handler) dissolveGroup(ctx context.Context, in *IDPath) (*struct{}, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	return done(ctx, "dissolve group", h.opt.Chat.DissolveGroup(ctx, a, id))
}

type groupUpdatesInput struct {
	IDPath
	After int64 `query:"after" minimum:"0" doc:"the last of the group's update_seq the client has applied"`
	Limit int   `query:"limit" minimum:"0" maximum:"100" doc:"page size, default 50"`
}

type GroupUpdatesBody struct {
	Object        string            `json:"object" enum:"group_update_list"`
	Updates       []dto.GroupUpdate `json:"updates"`
	Users         []dto.User        `json:"users"`
	LastUpdateSeq int64             `json:"last_update_seq"`
	HasMore       bool              `json:"has_more" doc:"more updates follow; ask again after the last one"`
	TooLong       bool              `json:"too_long" doc:"the position is older than the kept stream: reload instead"`
}

type groupUpdatesOutput struct{ Body GroupUpdatesBody }

func (h *Handler) groupUpdates(ctx context.Context, in *groupUpdatesInput) (*groupUpdatesOutput, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	p, err := h.opt.Chat.GroupUpdates(ctx, a, id, in.After, in.Limit)
	if err != nil {
		return nil, fail(ctx, "group updates", err)
	}
	return &groupUpdatesOutput{Body: GroupUpdatesBody{Object: "group_update_list", Updates: p.Updates, Users: p.Users,
		LastUpdateSeq: p.LastUpdateSeq, HasMore: p.HasMore, TooLong: p.TooLong}}, nil
}

type mentionsOutput struct {
	Body struct {
		Object string  `json:"object" enum:"mention_list"`
		Seqs   []int64 `json:"seqs"`
	}
}

func (h *Handler) mentions(ctx context.Context, in *IDPath) (*mentionsOutput, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	out := &mentionsOutput{}
	out.Body.Object = "mention_list"
	if out.Body.Seqs, err = h.opt.Chat.Mentions(ctx, a, id); err != nil {
		return nil, fail(ctx, "mentions", err)
	}
	return out, nil
}

type readMentionsInput struct {
	IDPath
	Body struct {
		Seqs []int64 `json:"seqs" minItems:"1" maxItems:"100"`
	}
}

func (h *Handler) readMentions(ctx context.Context, in *readMentionsInput) (*readOutput, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	res, err := h.opt.Chat.ReadMentions(ctx, a, id, in.Body.Seqs)
	if err != nil {
		return nil, fail(ctx, "read mentions", err)
	}
	return &readOutput{Body: readBody(in.ID, *res)}, nil
}

type reportGroupInput struct {
	IDPath
	Body struct {
		Reason string  `json:"reason" enum:"spam,harassment,sexual,violence,illegal,other"`
		Note   *string `json:"note,omitempty" maxLength:"2000" doc:"at most 500 characters"`
	}
}

func (h *Handler) reportGroup(ctx context.Context, in *reportGroupInput) (*reportOutput, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	res, err := h.opt.Chat.ReportGroup(ctx, a, id, in.Body.Reason, in.Body.Note)
	if err != nil {
		return nil, fail(ctx, "report group", err)
	}
	return &reportOutput{Body: ReportBody{Object: "report", ID: dto.ID(res.ReportID), Created: res.Created}}, nil
}

type suspendInput struct {
	IDPath
	Body struct {
		Suspended bool `json:"suspended"`
	}
}

func (h *Handler) suspendGroup(ctx context.Context, in *suspendInput) (*struct{}, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	if !a.MayModerate {
		return nil, fail(ctx, "suspend group", service.ErrNotPermitted)
	}
	return done(ctx, "suspend group", h.opt.Chat.SuspendGroup(ctx, &a, id, in.Body.Suspended))
}

func timePtr(t *time.Time) *time.Time {
	if t == nil || t.IsZero() {
		return nil
	}
	u := t.UTC()
	return &u
}
