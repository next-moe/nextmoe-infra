package perm_test

import (
	"slices"
	"testing"

	"api/internal/platform/authz"
	"api/internal/platform/chat/perm"
)

func TestGoldenBundles(t *testing.T) {
	golden := map[authz.Permission][]string{
		perm.GroupCreate:   {"creator", "moderator", "admin", "ren"},
		perm.GroupModerate: {"admin", "ren"},
	}
	for p, granted := range golden {
		for _, role := range []string{"user", "editor", "creator", "moderator", "admin", "ren"} {
			if got, want := perm.Resolver.Can([]string{role}, p), slices.Contains(granted, role); got != want {
				t.Errorf("Can(%q, %q) = %v, want %v", role, p, got, want)
			}
		}
		if perm.Resolver.Can(nil, p) {
			t.Errorf("no role must not hold %q", p)
		}
	}
}
