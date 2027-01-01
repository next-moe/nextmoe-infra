package service

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"api/internal/platform/chat/model"

	"gorm.io/gorm"
)

var (
	// A handle starts with a letter, so it is never taken for a conversation id.
	handleShape = regexp.MustCompile(`^[a-z][a-z0-9_]{2,31}$`)

	siteHandles = []string{"kungal", "moyu", "moyumoe", "letmoe", "nextmoe", "kunui"}
	siteWords   = []string{"official", "admin", "administrator", "moderator", "staff", "support", "system"}
)

func handleIsKept(h string) bool {
	return slices.Contains(siteHandles, h) ||
		slices.ContainsFunc(strings.Split(h, "_"), func(w string) bool { return slices.Contains(siteWords, w) })
}

// setHandle runs once the visibility is settled: a private group has no address.
func (g *groupTx) setHandle(a Actor, want *string) error {
	if g.group.Visibility != model.VisibilityPublic {
		if want != nil && *want != "" {
			return &InvalidError{Field: "handle", Reason: "only a public group has one"}
		}
		g.group.Handle = nil
		return nil
	}
	if want == nil {
		return nil
	}
	h := strings.ToLower(*want)
	switch {
	case h == valueOf(g.group.Handle):
		return nil
	case h == "":
		g.group.Handle = nil
		return nil
	case !handleShape.MatchString(h):
		return &InvalidError{Field: "handle", Reason: "must be 3-32 letters, digits or underscores, starting with a letter"}
	case handleIsKept(h) && !a.MayModerate:
		return ErrHandleTaken
	}
	g.group.Handle = &h
	return nil
}

func groupIDOf(db *gorm.DB, ref string) (int64, error) {
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil {
		return id, nil
	}
	var ids []int64
	if err := db.Model(&model.ChatGroup{}).Where("handle = ?", strings.ToLower(ref)).Pluck("conversation_id", &ids).Error; err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, ErrNotFound
	}
	return ids[0], nil
}

func valueOf[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}

type settingChange struct {
	Field string `json:"field"`
	From  any    `json:"from"`
	To    any    `json:"to"`
}

type setting struct {
	field string
	value any
}

func settingsOf(g model.ChatGroup) []setting {
	return []setting{
		{"visibility", g.Visibility}, {"handle", valueOf(g.Handle)}, {"join_requires_approval", g.JoinRequiresApproval},
		{"history_visible_to_new_members", g.HistoryVisibleToNewMembers}, {"new_member_limits", g.NewMemberLimits},
		{"slow_mode_seconds", g.SlowModeSeconds}, {"permissions.send", g.MembersCanSend},
		{"permissions.send_media", g.MembersCanSendMedia}, {"permissions.send_links", g.MembersCanSendLinks},
		{"permissions.react", g.MembersCanReact}, {"permissions.invite", g.MembersCanInvite},
		{"permissions.pin", g.MembersCanPin}, {"permissions.edit_info", g.MembersCanEditInfo},
		{"permissions.edit_tag", g.MembersCanEditTag == nil || *g.MembersCanEditTag},
	}
}

func groupChanges(before, after model.ChatGroup) []settingChange {
	var out []settingChange
	to := settingsOf(after)
	for i, from := range settingsOf(before) {
		if from.value != to[i].value {
			out = append(out, settingChange{from.field, from.value, to[i].value})
		}
	}
	return out
}
