// Package model declares the tables a changeset may write: what each column
// holds and the registry property it answers to. The ingest contract, the
// commit service's checks, the edit desk's forms and the merge service read it;
// the columns themselves are created by the goose migrations, and
// TestTheModelMatchesTheMigrations holds the two together.
package model

import (
	"fmt"

	r "api/internal/canon/registry"
)

type Type string

const (
	Text  Type = "text"
	Int   Type = "int"
	Float Type = "float"
	Bool  Type = "bool"
	JSON  Type = "json"
	// Decimal is kept as text on the way in and out: a price is never a float.
	Decimal Type = "decimal"
)

type Column struct {
	Name string
	Type Type
	// Optional is a column that may be NULL.
	Optional bool
	// Default is what the database writes when a changeset gives no value.
	Default  string
	Property r.Property
}

type Entity struct {
	Name string
	// Family names the id sequence in canon_ids; empty for a child row, whose
	// id is its own table's.
	Family  string
	Columns []Column
}

func (e Entity) Column(name string) (Column, bool) {
	for _, c := range e.Columns {
		if c.Name == name {
			return c, true
		}
	}
	return Column{}, false
}

var byName = func() map[string]Entity {
	m := map[string]Entity{}
	for _, e := range Entities {
		if _, dup := m[e.Name]; dup {
			panic(fmt.Sprintf("model: %s is declared twice", e.Name))
		}
		m[e.Name] = e
	}
	return m
}()

func ByName(name string) (Entity, bool) {
	e, ok := byName[name]
	return e, ok
}

func col(name string, t Type, p r.Property) Column { return Column{Name: name, Type: t, Property: p} }

func def(value string, c Column) Column {
	c.Default = value
	return c
}

func opt(name string, t Type, p r.Property) Column {
	return Column{Name: name, Type: t, Optional: true, Property: p}
}

// entity adds the two bookkeeping columns every writable table has.
func entity(name, family string, columns ...Column) Entity {
	return Entity{Name: name, Family: family, Columns: append(columns,
		col("field_state", JSON, r.Internal(r.ShapeText, "Who wrote each field and on what grade (plan 03 §4).")),
		def("1", col("version", Int, r.Internal(r.ShapeInteger, "Optimistic concurrency version, bumped by every commit."))),
	)}
}

func unique(p r.Property) r.Property {
	p.Unique = r.UniqueGlobal
	return p
}
