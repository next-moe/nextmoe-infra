package api

import (
	"reflect"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"api/internal/canon/registry"
)

// annotateSpec adds what huma's reflection leaves out: a pointer to a struct
// renders as a bare $ref, so generated clients typed Work.cover as never null,
// and a vocab-backed string rendered with no enum.
func annotateSpec(doc *huma.OpenAPI) {
	for name, s := range doc.Components.Schemas.Map() {
		if t := doc.Components.Schemas.TypeFromRef("#/components/schemas/" + name); t != nil && s != nil {
			annotateSchema(t, s)
		}
	}
}

func annotateSchema(t reflect.Type, s *huma.Schema) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return
	}
	for i := range t.NumField() {
		f := t.Field(i)
		name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		if f.Anonymous && name == "" {
			annotateSchema(f.Type, s)
			continue
		}
		p := s.Properties[name]
		if p == nil {
			continue
		}
		if v := f.Tag.Get("vocab"); v != "" {
			voc, ok := registry.VocabularyByName(v)
			if !ok {
				panic("api: " + t.Name() + "." + f.Name + " names unknown vocabulary " + v)
			}
			p.Enum = nil
			for _, term := range voc.Terms {
				p.Enum = append(p.Enum, term.Key)
			}
		}
		if f.Type.Kind() == reflect.Pointer && p.Ref != "" && !strings.Contains(opts, "omitempty") {
			s.Properties[name] = &huma.Schema{Description: p.Description, AnyOf: []*huma.Schema{{Ref: p.Ref}, {Type: "null"}}}
		}
	}
}
