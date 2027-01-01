package service

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"api/internal/platform/chat/dto"
	"api/internal/platform/chat/model"
)

func (r *rig) changesOf(t *testing.T, a Actor, conv int64, in GroupInput) []settingChange {
	t.Helper()
	count := func() int {
		log, err := r.svc.AdminLog(context.Background(), a, conv, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		return len(log.Items)
	}
	was := count()
	if _, err := r.svc.UpdateGroup(context.Background(), a, conv, in); err != nil {
		t.Fatalf("update group %+v: %v", in, err)
	}
	if count() == was {
		return nil
	}
	log, _ := r.svc.AdminLog(context.Background(), a, conv, 0, 0)
	var data struct{ Changes []settingChange }
	if err := json.Unmarshal(log.Items[0].Data, &data); err != nil {
		t.Fatal(err)
	}
	return data.Changes
}

func TestAGroupIsFoundByItsHandle(t *testing.T) {
	r := newRig(t, 1, 2, 3)
	ctx := context.Background()
	conv := r.group(t, GroupInput{Visibility: ptr(model.VisibilityPublic)}, 2)

	if _, err := r.svc.UpdateGroup(ctx, grouper(1), conv, GroupInput{Handle: ptr("HanHua_1")}); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"hanhua_1", "HANHUA_1", dto.ID(conv)} {
		p, err := r.svc.PublicGroup(ctx, actor(3), ref)
		if err != nil || p.ConversationID != dto.ID(conv) || valueOf(p.Handle) != "hanhua_1" {
			t.Fatalf("%s: %+v %v", ref, p, err)
		}
	}
	page, err := r.svc.Directory(ctx, actor(3), "hanhua", "", 0, false)
	if err != nil || len(page.Items) != 1 || valueOf(page.Items[0].Handle) != "hanhua_1" {
		t.Fatalf("searching by handle: %+v %v", page, err)
	}

	in := GroupInput{Title: ptr("另一个"), Visibility: ptr(model.VisibilityPublic), Handle: ptr("hanhua_1")}
	_, _, err = r.svc.CreateGroup(ctx, grouper(2), in, nil)
	wantErr(t, err, ErrHandleTaken)

	for _, bad := range []string{"ab", "1abc", "_abc", "汉化组", "a-b-c", "a b c"} {
		_, err := r.svc.UpdateGroup(ctx, grouper(1), conv, GroupInput{Handle: &bad})
		wantInvalid(t, err)
	}

	if _, err := r.svc.UpdateGroup(ctx, grouper(1), conv, GroupInput{Visibility: ptr(model.VisibilityPrivate)}); err != nil {
		t.Fatal(err)
	}
	_, err = r.svc.PublicGroup(ctx, actor(3), "hanhua_1")
	wantErr(t, err, ErrNotFound)
	_, err = r.svc.UpdateGroup(ctx, grouper(1), conv, GroupInput{Handle: ptr("hanhua_1")})
	wantInvalid(t, err)
	res, _, err := r.svc.CreateGroup(ctx, grouper(2), in, nil)
	if err != nil {
		t.Fatalf("a group made private gives its handle up: %v", err)
	}
	other, _ := dto.ParseID(res.Conversation.ID)
	if err := r.svc.DissolveGroup(ctx, grouper(2), other); err != nil {
		t.Fatal(err)
	}
	r.svc.WaitBackground()
	if _, err := r.svc.UpdateGroup(ctx, grouper(1), conv, GroupInput{Visibility: ptr(model.VisibilityPublic), Handle: ptr("hanhua_1")}); err != nil {
		t.Fatalf("a dissolved group gives its handle up: %v", err)
	}
}

func TestWhoMayChooseAHandle(t *testing.T) {
	r := newRig(t, 1, 2, 3, 9)
	ctx := context.Background()
	conv := r.group(t, GroupInput{Visibility: ptr(model.VisibilityPublic)}, 2, 3)
	r.patch(t, grouper(1), conv, 2, MemberPatch{Role: ptr(model.RoleAdmin)})
	_, err := r.svc.UpdateGroup(ctx, grouper(2), conv, GroupInput{Handle: ptr("mine")})
	wantErr(t, err, ErrNotPermitted)
	for _, kept := range []string{"kungal", "KunGal", "moyu_official", "admin", "site_admin"} {
		_, err := r.svc.UpdateGroup(ctx, grouper(1), conv, GroupInput{Handle: &kept})
		wantErr(t, err, ErrHandleTaken)
	}
	if _, err := r.svc.UpdateGroup(ctx, grouper(1), conv, GroupInput{Handle: ptr("badminton")}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.UpdateGroup(ctx, staff(9), conv, GroupInput{Handle: ptr("kungal")}); err != nil {
		t.Fatalf("a site administrator hands out a kept one: %v", err)
	}
	if _, err := r.svc.UpdateGroup(ctx, grouper(2), conv, GroupInput{Handle: ptr("kungal"), SlowModeSeconds: ptr(int32(5))}); err != nil {
		t.Fatalf("sending the same handle again changes nothing: %v", err)
	}
}

func TestTheLogSaysWhatChanged(t *testing.T) {
	r := newRig(t, 1)
	conv := r.group(t, GroupInput{Visibility: ptr(model.VisibilityPublic)})
	got := r.changesOf(t, grouper(1), conv, GroupInput{Title: ptr("新名字"), Handle: ptr("new_name"), SlowModeSeconds: ptr(int32(30)), CanPin: ptr(true)})
	want := []settingChange{{"title", "汉化组", "新名字"}, {"handle", "", "new_name"}, {"slow_mode_seconds", 0.0, 30.0}, {"permissions.pin", false, true}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if got := r.changesOf(t, grouper(1), conv, GroupInput{Title: ptr("新名字"), About: ptr(""), CanPin: ptr(true), CanEditTag: ptr(true)}); got != nil {
		t.Fatalf("saving what is already so is not a change: %+v", got)
	}
	if err := r.svc.SetMessageTTL(context.Background(), grouper(1), conv, 86400); err != nil {
		t.Fatal(err)
	}
	log, err := r.svc.AdminLog(context.Background(), grouper(1), conv, 0, 0)
	if err != nil || string(log.Items[0].Data) != `{"changes": [{"to": 86400, "from": 0, "field": "message_ttl_seconds"}]}` {
		t.Fatalf("the log of a message lifetime: %s %v", log.Items[0].Data, err)
	}
}

// Every field of GroupInput must be named in the log: a new one that
// settingsOf leaves out would be neither stored nor logged.
func TestEverySettingIsLogged(t *testing.T) {
	r := newRig(t, 1)
	conv := r.group(t, GroupInput{Visibility: ptr(model.VisibilityPublic)})
	values := map[string]any{"Title": "别的", "About": "简介", "Visibility": model.VisibilityPrivate, "Handle": "every_one"}
	typ := reflect.TypeFor[GroupInput]()
	for i := range typ.NumField() {
		name := typ.Field(i).Name
		if name == "PhotoImageHash" {
			continue
		}
		in := GroupInput{}
		f := reflect.ValueOf(&in).Elem().Field(i)
		set := func(v any) { p := reflect.New(f.Type().Elem()); p.Elem().Set(reflect.ValueOf(v)); f.Set(p) }
		logged := 0
		switch v, ok := values[name]; {
		case ok:
			set(v)
			logged = len(r.changesOf(t, grouper(1), conv, in))
		case name == "SlowModeSeconds":
			set(int32(60))
			logged = len(r.changesOf(t, grouper(1), conv, in))
		default:
			for _, on := range []bool{true, false} {
				set(on)
				logged += len(r.changesOf(t, grouper(1), conv, in))
			}
		}
		if logged == 0 {
			t.Errorf("changing %s is not in the log", name)
		}
		if name == "Visibility" {
			r.changesOf(t, grouper(1), conv, GroupInput{Visibility: ptr(model.VisibilityPublic)})
		}
	}
}
