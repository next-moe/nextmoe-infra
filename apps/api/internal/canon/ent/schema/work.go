package schema

import (
	r "api/internal/canon/registry"

	"entgo.io/ent"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

type Work struct{ ent.Schema }

func (Work) Annotations() []schema.Annotation { return []schema.Annotation{entsql.Table("work")} }

func (Work) Fields() []ent.Field {
	return append([]ent.Field{
		publicID("work"),
		with(field.String("medium"), r.ProgramScoped("medium", "Medium by form (D15); the writing program's medium, fixed when the work is created.", "R1.1")),
		with(field.String("olang").Optional(), r.Fact(r.ShapeLang, "BCP-47 language of the original edition.", "R4.1")),
		with(field.String("status").Default("unknown"), r.VocabFact("work_status", "Publication status of the whole work.", "R4.3")),
		with(field.String("content_rating").Default("unrated"), r.VocabFact("content_rating", "Age rating of the work: the mark its publisher printed, or a person's judgement; unrated when there is neither.", "R1.3")),
		with(field.String("synopsis").Optional(), r.Fact(r.ShapeText, "Official or publisher synopsis text; subject to notice-and-takedown.", "R2.2")),
		with(field.String("display_safety").Default("unjudged"), r.InternalVocab("display_safety", "Whether the titles may show on a safe-for-work page; set by the safety pipeline or a person, never by ingest. unjudged is not safe.")),
	}, stamps()...)
}

func (Work) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("titles", WorkTitle.Type).Annotations(noAction),
		edge.To("parts", WorkPart.Type).Annotations(noAction),
		edge.To("contents", ReleaseContent.Type).Annotations(noAction),
		edge.To("book", BookWork.Type).Unique().Annotations(noAction),
		edge.To("credits", Credit.Type).Annotations(noAction),
	}
}

type WorkTitle struct{ ent.Schema }

func (WorkTitle) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Table("work_title")}
}

func (WorkTitle) Fields() []ent.Field {
	return append([]ent.Field{
		with(field.Int64("work_id"), r.RefFact("work", "The work this title names.", "R3.1")),
		with(field.String("text").NotEmpty(), r.Fact(r.ShapeTitle, "A title exactly as printed.", "R3.1")),
		with(field.String("lang"), r.Fact(r.ShapeLang, "BCP-47 language of the title.", "R3.1")),
		with(field.String("kind"), r.VocabFact("title_kind", "Official, alternative, romanized or translated.", "R3.2")),
		with(field.Bool("machine").Default(false), r.Internal(r.ShapeBool, "True when the title is a machine translation.")),
		with(field.Int("position").Default(0), r.Internal(r.ShapeInteger, "Display order among siblings; set by people and the system, not by agents.")),
	}, stamps()...)
}

func (WorkTitle) Edges() []ent.Edge {
	return []ent.Edge{edge.From("work", Work.Type).Ref("titles").Field("work_id").Unique().Required()}
}

type WorkPart struct{ ent.Schema }

func (WorkPart) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Table("work_part"), entsql.Checks(map[string]string{"work_part_released_shape": partialDateCheck("released")})}
}

func (WorkPart) Fields() []ent.Field {
	return append([]ent.Field{
		publicID("work_part"),
		with(field.Int64("work_id"), r.RefFact("work", "The work this part belongs to.", "R4.2")),
		with(field.Int64("parent_id").Optional().Nillable(), r.RefFact("work_part", "The enclosing part, e.g. the volume of a chapter.", "R4.2")),
		with(field.String("kind"), r.VocabFact("part_kind", "Volume, chapter, season, episode or disc.", "R4.2")),
		with(field.Float("ordinal").Optional().Nillable().SchemaType(numeric("10,2")), r.Fact(r.ShapeOrdinal, "Sort position within the parent: the number the part prints, 8.5 allowed. Parts that share a printed number step by 0.1 in the series page's order: 03〈上〉 is 3, 03〈下〉 is 3.1. It may cite the part's label evidence instead of its own. A part that prints no number has none; readers place it by release date.", "R4.4")),
		with(field.String("label").Optional(), r.Fact(r.ShapeText, "The mark the publisher prints to tell this part from the others, e.g. 「3」, 「03〈上〉」, 「8.5」 or 「外伝」; counter words such as 「第」 and 「巻」 are left out. Empty when no mark is printed.", "R4.4")),
		with(field.String("subtitle").Optional(), r.Fact(r.ShapeText, "Volume or part subtitle exactly as printed.", "R3.1")),
		with(partialDate("released"), r.Fact(r.ShapePartialDate, "First release of this part; precision as stated, never completed.", "R8.1")),
	}, stamps()...)
}

func (WorkPart) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("work", Work.Type).Ref("parts").Field("work_id").Unique().Required(),
		edge.To("children", WorkPart.Type).Annotations(noAction).From("parent").Field("parent_id").Unique(),
		edge.To("contents", ReleaseContent.Type).Annotations(noAction),
		edge.To("credits", Credit.Type).Annotations(noAction),
		edge.To("progress", LibraryPartProgress.Type).Annotations(noAction),
	}
}
