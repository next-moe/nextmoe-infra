package handler

import (
	"context"
	"net/http"
	"time"

	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/service"

	"github.com/danielgtaylor/huma/v2"
)

func (h *Handler) registerExtras(api huma.API) {
	const conv, msg = "/v2/chat/conversations/{id}", "/v2/chat/messages/{id}"
	op := func(id, method, path, summary string) huma.Operation {
		o := huma.Operation{OperationID: id, Method: method, Path: path, Tags: []string{"chat"}, Errors: writeErrs, Summary: summary}
		if method == http.MethodGet {
			o.Errors = readErrs
		}
		return o
	}
	created := func(o huma.Operation) huma.Operation { o.DefaultStatus = http.StatusCreated; return o }
	empty := func(o huma.Operation) huma.Operation { o.DefaultStatus = http.StatusNoContent; return o }

	huma.Register(api, op("voteChatPoll", http.MethodPut, msg+"/vote", "Answer a poll, replacing any earlier answer; no options takes it back"), h.vote)
	huma.Register(api, op("closeChatPoll", http.MethodPost, msg+"/poll/close", "Close a poll for good: whoever asked, or an administrator"), h.closePoll)
	huma.Register(api, op("listChatVoters", http.MethodGet, msg+"/voters", "Who chose an option of a poll that is not anonymous"), h.voters)
	huma.Register(api, created(op("scheduleChatMessage", http.MethodPost, conv+"/scheduled", "Send a message later")), h.schedule)
	huma.Register(api, op("listScheduledChatMessages", http.MethodGet, conv+"/scheduled", "The caller's messages waiting to be sent in this conversation, and those that could not be"), h.scheduled)
	huma.Register(api, empty(op("deleteScheduledChatMessage", http.MethodDelete, "/v2/chat/scheduled/{id}", "Drop a message waiting to be sent")), h.unschedule)
	huma.Register(api, op("sendScheduledChatMessage", http.MethodPost, "/v2/chat/scheduled/{id}/send", "Send a waiting message now"), h.sendScheduled)
	huma.Register(api, empty(op("setChatMessageTTL", http.MethodPut, conv+"/message-ttl", "Make messages sent from now on delete themselves; in a group it needs the change_info right")), h.setTTL)
}

type voteInput struct {
	MessagePath
	Body struct {
		Options []int16 `json:"options" maxItems:"12" doc:"option ids; empty takes the answer back"`
	}
}

func (h *Handler) vote(ctx context.Context, in *voteInput) (*messageOutput, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	return messageBody(ctx, "vote", func() (*service.MessageResult, error) { return h.opt.Chat.Vote(ctx, a, id, in.Body.Options) })
}

func (h *Handler) closePoll(ctx context.Context, in *MessagePath) (*messageOutput, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	return messageBody(ctx, "close poll", func() (*service.MessageResult, error) { return h.opt.Chat.ClosePoll(ctx, a, id) })
}

func messageBody(ctx context.Context, op string, do func() (*service.MessageResult, error)) (*messageOutput, error) {
	res, err := do()
	if err != nil {
		return nil, fail(ctx, op, err)
	}
	return &messageOutput{Body: MessageBody{Message: res.Message, Users: res.Users}}, nil
}

type votersInput struct {
	MessagePath
	Option int16  `query:"option" required:"true" minimum:"1"`
	Cursor string `query:"cursor" maxLength:"64" doc:"next_cursor from the previous page"`
	Limit  int    `query:"limit" minimum:"0" maximum:"100" doc:"page size, default 50"`
}

type VoterListBody struct {
	Object     string      `json:"object" enum:"list"`
	Items      []dto.Voter `json:"items"`
	Users      []dto.User  `json:"users"`
	NextCursor *string     `json:"next_cursor,omitempty"`
}

type votersOutput struct{ Body VoterListBody }

func (h *Handler) voters(ctx context.Context, in *votersInput) (*votersOutput, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	p, err := h.opt.Chat.Voters(ctx, a, id, in.Option, in.Cursor, in.Limit)
	if err != nil {
		return nil, fail(ctx, "voters", err)
	}
	return &votersOutput{Body: VoterListBody{Object: "list", Items: p.Items, Users: p.Users, NextCursor: nextCursor(p.NextCursor)}}, nil
}

type scheduleInput struct {
	IDPath
	Body struct {
		SendBody
		SendAt time.Time `json:"send_at" doc:"within the next year; sent within about 5 seconds of it"`
	}
}

type scheduledOutput struct{ Body dto.ScheduledMessage }

func (h *Handler) schedule(ctx context.Context, in *scheduleInput) (*scheduledOutput, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	msg, err := in.Body.SendBody.input(ctx)
	if err != nil {
		return nil, err
	}
	msg.ClientMessageID = nil
	res, err := h.opt.Chat.Schedule(ctx, a, id, msg, in.Body.SendAt)
	if err != nil {
		return nil, fail(ctx, "schedule", err)
	}
	return &scheduledOutput{Body: *res}, nil
}

type ScheduledListBody struct {
	Object string                 `json:"object" enum:"list"`
	Items  []dto.ScheduledMessage `json:"items"`
}

type scheduledListOutput struct{ Body ScheduledListBody }

func (h *Handler) scheduled(ctx context.Context, in *IDPath) (*scheduledListOutput, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	items, err := h.opt.Chat.Scheduled(ctx, a, id)
	if err != nil {
		return nil, fail(ctx, "scheduled", err)
	}
	return &scheduledListOutput{Body: ScheduledListBody{Object: "list", Items: items}}, nil
}

type ScheduledPath struct {
	ID string `path:"id" pattern:"^[0-9]+$" maxLength:"20" doc:"Scheduled message id."`
}

func (h *Handler) unschedule(ctx context.Context, in *ScheduledPath) (*struct{}, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	return done(ctx, "unschedule", h.opt.Chat.Unschedule(ctx, a, id))
}

func (h *Handler) sendScheduled(ctx context.Context, in *ScheduledPath) (*messageOutput, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	return messageBody(ctx, "send scheduled", func() (*service.MessageResult, error) { return h.opt.Chat.SendScheduledNow(ctx, a, id) })
}

type ttlInput struct {
	IDPath
	Body struct {
		Seconds int32 `json:"seconds" enum:"0,86400,604800,2592000" doc:"0 = never"`
	}
}

func (h *Handler) setTTL(ctx context.Context, in *ttlInput) (*struct{}, error) {
	a, id, err := h.target(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	return done(ctx, "message ttl", h.opt.Chat.SetMessageTTL(ctx, a, id, in.Body.Seconds))
}
