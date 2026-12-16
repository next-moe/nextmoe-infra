package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
)

// HostedImage maps archived bytes canon cites by their sha256
// (release.cover_image) to the image service's copy of them.
type HostedImage struct{ ent.Schema }

func (HostedImage) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Table("hosted_image")}
}

func (HostedImage) Fields() []ent.Field {
	return []ent.Field{
		field.String("source_hash").Unique().Immutable(),
		field.String("image_hash"),
		field.Int("width"),
		field.Int("height"),
		field.Time("created_at").Default(timeNow).Immutable(),
	}
}
