package dto

import (
	"encoding/json"
	"time"
)

type GroupPermissions struct {
	Send      bool `json:"send"`
	SendMedia bool `json:"send_media" doc:"photos; an official sticker only needs send"`
	SendLinks bool `json:"send_links" doc:"links and context cards"`
	React     bool `json:"react"`
	Invite    bool `json:"invite" doc:"add people directly"`
	Pin       bool `json:"pin"`
	EditInfo  bool `json:"edit_info" doc:"change the title, description and photo"`
	EditTag   bool `json:"edit_tag" doc:"choose the tag shown beside their own name"`
}

type AdminRights struct {
	ChangeInfo     bool `json:"change_info" doc:"change the group's profile and settings; only the owner can change its visibility"`
	DeleteMessages bool `json:"delete_messages"`
	BanMembers     bool `json:"ban_members" doc:"restrict, remove and ban members"`
	Invite         bool `json:"invite" doc:"add people, manage invite links and decide join requests"`
	Pin            bool `json:"pin"`
	ManageTags     bool `json:"manage_tags" doc:"set the tags of members"`
	AddAdmins      bool `json:"add_admins" doc:"appoint administrators with rights they hold themselves"`
}

type GroupFeatures struct {
	Typing bool `json:"typing" doc:"whether typing is shown; off in a group of more than 100 people"`
	ReadBy bool `json:"read_by" doc:"whether who read a message can be asked for; off in a group of more than 100 people"`
}

type GroupInfo struct {
	Visibility                 string           `json:"visibility" enum:"private,public" doc:"public: listed in GET /v2/chat/groups and anyone signed in can join"`
	Handle                     *string          `json:"handle" doc:"public group only: the name in its address, unique and in lower case; each site builds its own address around it. null = none chosen"`
	JoinRequiresApproval       bool             `json:"join_requires_approval" doc:"public group only: joining files a request an administrator decides"`
	HistoryVisibleToNewMembers bool             `json:"history_visible_to_new_members" doc:"whether people joining from now on see what was said before; earlier members keep what they had"`
	NewMemberLimits            bool             `json:"new_member_limits" doc:"members cannot send photos or links in their first 10 minutes"`
	SlowModeSeconds            int32            `json:"slow_mode_seconds" enum:"0,5,10,30,60,300,900,3600" doc:"the shortest time between two messages of one member; 0 = off; administrators are exempt"`
	Permissions                GroupPermissions `json:"permissions" doc:"what plain members may do; administrators may do all of it"`
	Features                   GroupFeatures    `json:"features"`
	Suspended                  bool             `json:"suspended" doc:"suspended by the platform: it can be read and left, nothing else"`
	LastUpdateSeq              int64            `json:"last_update_seq" doc:"the group's own update stream position"`
}

type GroupState struct {
	ConversationID   string      `json:"conversation_id"`
	Title            string      `json:"title"`
	PhotoURL         *string     `json:"photo_url"`
	MemberCount      int32       `json:"member_count"`
	LastUpdateSeq    int64       `json:"last_update_seq"`
	LastSeq          int64       `json:"last_seq"`
	JoinRequestCount int64       `json:"join_request_count" doc:"people waiting to be let in; 0 unless the caller is an administrator"`
	Me               DialogState `json:"me"`
}

type GroupUpdate struct {
	Object      string          `json:"object" enum:"group_update"`
	UpdateSeq   int64           `json:"update_seq" doc:"position in the group's own update stream, from 1 with no gaps"`
	Kind        string          `json:"kind" enum:"new_message,edit_message,delete_messages,message_reactions,pinned_messages,member,conversation"`
	Data        json.RawMessage `json:"data" doc:"kind-specific; see the chat contract"`
	Message     *Message        `json:"message" doc:"new_message, edit_message, pinned_messages: the message; null when it is gone by now, or omitted"`
	LastMessage *Message        `json:"last_message" doc:"delete_messages: the group's newest message now; null when none is left, or omitted"`
	Reactions   []ReactionCount `json:"reactions,omitzero" doc:"message_reactions: the counts now. In a realtime push reacted is always false, because one push goes to everybody: compare data.user_id with the caller"`
	Omitted     bool            `json:"omitted" doc:"the message was left out because it is older than what some member of the group may read, or than what the caller may read"`
	CreatedAt   time.Time       `json:"created_at"`
}

type GroupPreview struct {
	Object           string  `json:"object" enum:"group_preview"`
	ConversationID   string  `json:"conversation_id"`
	Title            string  `json:"title"`
	About            *string `json:"about"`
	PhotoURL         *string `json:"photo_url"`
	MemberCount      int32   `json:"member_count"`
	Visibility       string  `json:"visibility" enum:"private,public"`
	Handle           *string `json:"handle" doc:"the name in a public group's address; null = none chosen"`
	RequiresApproval bool    `json:"requires_approval" doc:"joining this way files a request an administrator decides"`
	Standing         string  `json:"standing" enum:"none,requested,invited,member" doc:"where the caller stands with the group"`
	Suspended        bool    `json:"suspended" doc:"only ever true for a site administrator listing all groups"`
}

type InviteLink struct {
	Object           string     `json:"object" enum:"invite_link"`
	ID               string     `json:"id"`
	Code             string     `json:"code" doc:"each site builds its own address around the code"`
	CreatorID        string     `json:"creator_id"`
	Title            *string    `json:"title" doc:"a label only administrators see"`
	RequiresApproval bool       `json:"requires_approval"`
	UsageLimit       *int32     `json:"usage_limit" doc:"null = no limit"`
	UsageCount       int32      `json:"usage_count"`
	ExpiresAt        *time.Time `json:"expires_at" doc:"null = never"`
	CreatedAt        time.Time  `json:"created_at"`
}

type JoinRequest struct {
	UserID       string    `json:"user_id"`
	InviteLinkID *string   `json:"invite_link_id" doc:"the link they came by; null = the public directory"`
	CreatedAt    time.Time `json:"created_at"`
}

type Ban struct {
	UserID     string     `json:"user_id"`
	BannedByID string     `json:"banned_by_id"`
	Reason     *string    `json:"reason"`
	ExpiresAt  *time.Time `json:"expires_at" doc:"null = until lifted"`
	CreatedAt  time.Time  `json:"created_at"`
}

type AdminAction struct {
	ID           string          `json:"id"`
	ActorID      string          `json:"actor_id"`
	Action       string          `json:"action" enum:"member_removed,member_banned,member_unbanned,member_restricted,role_changed,rights_changed,tag_changed,owner_changed,group_suspended,group_reinstated,messages_deleted,message_pinned,message_unpinned,group_changed,invite_link_created,invite_link_revoked,join_approved,join_declined"`
	TargetUserID *string         `json:"target_user_id"`
	Data         json.RawMessage `json:"data" doc:"action-specific; see the chat contract"`
	CreatedAt    time.Time       `json:"created_at"`
}
