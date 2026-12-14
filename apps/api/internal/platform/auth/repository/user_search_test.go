package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"api/internal/platform/auth/model"
)

func TestSearchByNameAnchorsQueriesTooShortForTrigrams(t *testing.T) {
	db := openActivityDB(t)
	repo := NewUserRepository(db)
	tag := time.Now().UnixNano() % 1e8

	seed := func(name string) *model.User {
		u := &model.User{Name: name, Email: fmt.Sprintf("%s@test.local", name)}
		if err := db.Create(u).Error; err != nil {
			t.Fatalf("seed %q: %v", name, err)
		}
		t.Cleanup(func() { db.Exec("DELETE FROM users WHERE id = ?", u.ID) })
		return u
	}
	starts := seed(fmt.Sprintf("鳰鵺%08d", tag))
	inner := seed(fmt.Sprintf("x%08d鳰鵺", tag))

	found := func(q string) map[uint]bool {
		t.Helper()
		users, err := repo.SearchByName(context.Background(), q, 50)
		if err != nil {
			t.Fatalf("search %q: %v", q, err)
		}
		ids := map[uint]bool{}
		for _, u := range users {
			ids[u.ID] = true
		}
		return ids
	}

	if got := found("鳰鵺"); !got[starts.ID] || got[inner.ID] {
		t.Errorf("two-character query: prefix hit %v, inner hit %v; want only the prefix", got[starts.ID], got[inner.ID])
	}
	if got := found(fmt.Sprintf("%08d", tag)); !got[starts.ID] || !got[inner.ID] {
		t.Errorf("longer query: hits %v %v; want both mid-name matches", got[starts.ID], got[inner.ID])
	}
}
