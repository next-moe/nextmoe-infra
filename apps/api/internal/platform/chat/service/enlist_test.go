package service

import (
	"context"
	"testing"

	"api/internal/platform/chat/model"
)

func TestEnlistingFillsAGroupQuietly(t *testing.T) {
	uids := []int64{1, 2, 3, 4, 5, 6}
	for id := int64(1000); id < 1250; id++ {
		uids = append(uids, id)
	}
	r := newRig(t, uids...)
	ctx := context.Background()
	conv := r.group(t, GroupInput{Visibility: ptr(model.VisibilityPublic)}, 2, 3, 4)
	if err := r.svc.LeaveGroup(ctx, grouper(3), conv); err != nil {
		t.Fatal(err)
	}
	if err := r.svc.Ban(ctx, grouper(1), conv, BanInput{UserID: 5}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.UpdateSettings(ctx, actor(6), SettingsPatch{AllowGroupInvites: ptr(model.AllowNone)}); err != nil {
		t.Fatal(err)
	}
	list := append([]int64{9999, 1000}, uids...)
	want := EnlistReport{Asked: 257, Enlisted: 250, Already: 3, Left: 1, Banned: 1, Unwilling: 1, Gone: 1}

	rep, err := r.svc.Enlist(ctx, conv, list, false)
	if err != nil || *rep != want {
		t.Fatalf("dry run: %+v %v", rep, err)
	}
	if n := convRow(t, conv).MemberCount; n != 3 {
		t.Fatalf("the dry run seated people: %d", n)
	}
	before := convRow(t, conv).LastSeq
	if rep, err = r.svc.Enlist(ctx, conv, list, true); err != nil || *rep != want {
		t.Fatalf("enlist: %+v %v", rep, err)
	}
	if c := convRow(t, conv); c.MemberCount != 253 || c.LastSeq != before {
		t.Fatalf("%d members, %d messages about it", c.MemberCount, c.LastSeq-before)
	}
	again, err := r.svc.Enlist(ctx, conv, list, true)
	if err != nil || again.Enlisted != 0 || again.Already != 253 {
		t.Fatalf("a second run: %+v %v", again, err)
	}

	st := stateOf(t, r, 1000)
	if len(st.Groups) != 1 || st.UnreadConversationCount != 0 {
		t.Fatalf("the group is in the list and lights nothing: %+v", st)
	}
	r.send(t, 1, conv, "hello")
	page, err := r.svc.ListConversations(ctx, grouper(1000), FolderInbox, "", 0)
	if err != nil || len(page.Conversations) != 1 || page.Conversations[0].Me.MutedUntil == nil {
		t.Fatalf("list: %+v %v", page, err)
	}
	if st := stateOf(t, r, 1000); st.UnreadConversationCount != 0 {
		t.Fatalf("a message in the muted group lit the badge: %+v", st)
	}
}
