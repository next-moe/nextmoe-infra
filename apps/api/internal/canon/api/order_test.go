package api

import (
	"testing"

	"api/internal/canon/store"
)

func TestOrderPartsPlacesUnnumberedByRelease(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	s := func(v string) *string { return &v }
	parts := []store.WorkPart{
		{ID: 1, Ordinal: f(3), Released: s("2025-09-10")},
		{ID: 2, Ordinal: f(2), Released: s("2025-05-10")},
		{ID: 3, Released: s("2025-01-10")},
		{ID: 4, Released: s("2025-07-01")},
		{ID: 5, Ordinal: f(3.1), Released: s("2025-12-10")},
		{ID: 6},
	}
	var got []int64
	for _, p := range orderParts(parts) {
		got = append(got, p.ID)
	}
	want := []int64{3, 2, 4, 1, 5, 6}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}
