// Package contract builds the ingest contract (plan 05 §16) from the declarations
// in internal/canon/model. contract.json is its committed output;
// the ingest repository syncs that file and never edits it.
package contract

import (
	"encoding/json"
	"reflect"
	"sort"

	"api/internal/canon/model"
	"api/internal/canon/registry"

	"github.com/danielgtaylor/huma/v2"
)

const Version = "0.7.0"

type Property struct {
	Key      string `json:"key"`
	Optional bool   `json:"optional"`
	registry.Property
}

type Entity struct {
	Name       string     `json:"name"`
	Properties []Property `json:"properties"`
}

type Contract struct {
	Version      string                  `json:"version"`
	Entities     []Entity                `json:"entities"`
	Vocabularies []registry.Vocabulary   `json:"vocabularies"`
	RefusalCodes []registry.Code         `json:"refusal_codes"`
	Sources      []registry.Source       `json:"sources"`
	Programs     []registry.Program      `json:"programs"`
	Pool         map[string]*huma.Schema `json:"pool"`
	PoolAPI      map[string]string       `json:"pool_api"`
	Defs         map[string]*huma.Schema `json:"$defs"`
}

func Build() (Contract, error) {
	c := Contract{Version: Version, Vocabularies: registry.Vocabularies, RefusalCodes: registry.RefusalCodes}
	for _, e := range model.Entities {
		c.Entities = append(c.Entities, entity(e))
	}
	sort.Slice(c.Entities, func(i, j int) bool { return c.Entities[i].Name < c.Entities[j].Name })

	reg := huma.NewMapRegistry("#/$defs/", huma.DefaultSchemaNamer)
	c.Pool = map[string]*huma.Schema{
		"outbox":      reg.Schema(reflect.TypeFor[OutboxRow](), true, ""),
		"inbox":       reg.Schema(reflect.TypeFor[InboxRow](), true, ""),
		"outbox_page": reg.Schema(reflect.TypeFor[OutboxPage](), true, ""),
		"snapshot":    reg.Schema(reflect.TypeFor[Snapshot](), true, ""),
		"record":      reg.Schema(reflect.TypeFor[Record](), true, ""),
		"inbox_batch": reg.Schema(reflect.TypeFor[InboxBatch](), true, ""),
		"block_batch": reg.Schema(reflect.TypeFor[BlockBatch](), true, ""),
		"ref_batch":   reg.Schema(reflect.TypeFor[RefBatch](), true, ""),
	}
	c.PoolAPI = map[string]string{
		"outbox":   "GET " + PathOutbox + "?after=<id>&limit=<n>",
		"snapshot": "GET " + PathSnapshot,
		"asset":    "GET " + PathSnapshot + " for an archived image: the body is its bytes; Content-Type image/*, " + HeaderSourceURL + ", " + HeaderFinalURL,
		"record":   "GET " + PathRecord,
		"inbox":    "POST " + PathInbox,
		"block":    "POST " + PathBlock,
		"refs":     "POST " + PathRefs,
		"auth":     "Authorization: Bearer <pool token>",
	}
	c.Sources = registry.Sources
	c.Programs = registry.Programs
	c.Defs = reg.Map()
	pinEnums(c.Defs)
	return c, nil
}

// entity leaves out what ingest may not write: canon's own columns.
func entity(m model.Entity) Entity {
	e := Entity{Name: m.Name}
	for _, c := range m.Columns {
		if c.Property.Agent {
			e.Properties = append(e.Properties, Property{Key: c.Name, Optional: c.Optional, Property: c.Property})
		}
	}
	return e
}

func pinEnums(defs map[string]*huma.Schema) {
	var tiers, codes []any
	for _, t := range registry.FactTiers {
		tiers = append(tiers, string(t))
	}
	for _, c := range registry.RefusalCodes {
		codes = append(codes, c.Code)
	}
	if s := defs["Candidate"]; s != nil {
		s.Properties["tier"].Enum = tiers
	}
	if s := defs["InboxRow"]; s != nil {
		s.Properties["code"].Enum = codes
	}
	if s := defs["OutboxRow"]; s != nil {
		s.Properties["contract_version"].Enum = []any{Version}
	}
}

func Marshal(c Contract) ([]byte, error) {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// Index maps entity → property key → declaration, internal properties
// included; the commit service validates every write against it.
func Index() map[string]map[string]registry.Property {
	out := map[string]map[string]registry.Property{}
	for _, e := range model.Entities {
		props := map[string]registry.Property{}
		for _, c := range e.Columns {
			props[c.Name] = c.Property
		}
		out[e.Name] = props
	}
	return out
}
