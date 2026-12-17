package api

import (
	"slices"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"api/internal/canon/registry"
)

func TestASpecClientSeesNullCoversAndClosedVocabularies(t *testing.T) {
	_, h := New(nil)
	schemas := h.OpenAPI().Components.Schemas.Map()

	for _, owner := range []string{"Work", "Release"} {
		cover := schemas[owner].Properties["cover"]
		if cover == nil || len(cover.AnyOf) != 2 || cover.AnyOf[1].Type != "null" {
			t.Errorf("%s.cover does not admit null: %+v", owner, cover)
		}
	}

	for prop, vocab := range map[string]string{"content_rating": "content_rating", "status": "work_status", "display_safety": "display_safety"} {
		v, _ := registry.VocabularyByName(vocab)
		var want []any
		for _, term := range v.Terms {
			want = append(want, term.Key)
		}
		if got := schemas["Work"].Properties[prop].Enum; !slices.Equal(got, want) {
			t.Errorf("Work.%s enum = %v, want %v", prop, got, want)
		}
	}
}

func TestAHandlerErrorCarriesItsCode(t *testing.T) {
	p, ok := huma.Error404NotFound("work 1 does not exist").(*Problem)
	if !ok {
		t.Fatalf("huma.Error404NotFound returned %T, want *Problem", huma.Error404NotFound(""))
	}
	if p.Code != "NOT_FOUND" || p.Errors == nil {
		t.Errorf("code %q errors %v", p.Code, p.Errors)
	}
}
