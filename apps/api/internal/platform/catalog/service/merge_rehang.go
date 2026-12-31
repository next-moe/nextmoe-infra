package service

import (
	"fmt"

	"api/internal/platform/catalog/editspec"
	"api/internal/platform/catalog/model"
	"api/internal/platform/editing"

	"gorm.io/gorm"
)

type mergeStmt struct {
	sql          string
	args         []any
	collectWorks bool
}

type mergeStep int

const (
	stepRehang mergeStep = iota
	stepExternalRefs
	stepUsage
)

type mergeRef struct {
	table, column string
	typeSQL       string
	families      []int16
	step          mergeStep
}

// THE LIST IS THE CONTRACT: every column that holds the id of a merge-able
// entity is in mergeRefs, which the merge moves and SweepStragglers audits, or in
// mergeRefExclusions, with the reason it stays on the retired id. A column in
// neither strands its rows on the retired id, where nothing reads them and no
// constraint complains: catalog_work_cover did it with 12 rows (wave 170b), and
// catalog_release_label, born after the prose list this replaced, with 2,536
// rows on 11 merged labels. TestMergeRefsCoverTheSchema fails when the schema
// grows a column neither list names; TestRehangNamesEveryRef fails when a
// rehang ref has no statement for its family. Columns that do not follow the
// <family>_id naming (catalog_character.instance_of) are invisible to that walk
// and must be added here by hand.
var mergeRefs = []mergeRef{
	rehangRef("catalog_character", "instance_of", model.EntityTypeCharacter),
	rehangRef("catalog_character_alias", "character_id", model.EntityTypeCharacter),
	rehangRef("catalog_character_intro", "character_id", model.EntityTypeCharacter),
	rehangRef("catalog_character_intro_panel_verdict", "character_id", model.EntityTypeCharacter),
	rehangRef("catalog_character_intro_panel_verdict", "work_id", model.EntityTypeWork),
	rehangRef("catalog_character_trait_link", "character_id", model.EntityTypeCharacter),
	rehangRef("catalog_cover_vote", "work_id", model.EntityTypeWork),
	rehangRef("catalog_credit", "character_id", model.EntityTypeCharacter),
	rehangRef("catalog_credit", "credit_name_id", model.EntityTypeCreditName),
	rehangRef("catalog_credit", "label_id", model.EntityTypeLabel),
	rehangRef("catalog_credit", "work_id", model.EntityTypeWork),
	rehangRef("catalog_credit_name", "person_id", model.EntityTypePerson),
	{"catalog_entity_relation", "a_id", "t.entity_type", []int16{model.EntityTypePerson, model.EntityTypeCreditName, model.EntityTypeLabel, model.EntityTypeCharacter}, stepRehang},
	{"catalog_entity_relation", "b_id", "t.entity_type", []int16{model.EntityTypePerson, model.EntityTypeCreditName, model.EntityTypeLabel, model.EntityTypeCharacter}, stepRehang},
	{"catalog_entity_usage", "entity_id", "t.entity_type", nil, stepUsage},
	{"catalog_external_ref", "entity_id", "t.entity_type", nil, stepExternalRefs},
	rehangRef("catalog_label_alias", "label_id", model.EntityTypeLabel),
	rehangRef("catalog_label_intro", "label_id", model.EntityTypeLabel),
	rehangRef("catalog_label_relation", "label_id", model.EntityTypeLabel),
	rehangRef("catalog_label_relation", "other_label_id", model.EntityTypeLabel),
	rehangRef("catalog_name_alias", "credit_name_id", model.EntityTypeCreditName),
	rehangRef("catalog_person", "primary_credit_name_id", model.EntityTypeCreditName),
	rehangRef("catalog_person_intro", "person_id", model.EntityTypePerson),
	rehangRef("catalog_release", "work_id", model.EntityTypeWork),
	rehangRef("catalog_release_label", "label_id", model.EntityTypeLabel),
	rehangRef("catalog_series_member", "work_id", model.EntityTypeWork),
	{"catalog_user_entity_follow", "entity_id", "t.entity_type", []int16{model.EntityTypeLabel}, stepRehang},
	rehangRef("catalog_user_folder_item", "work_id", model.EntityTypeWork),
	rehangRef("catalog_user_playtime", "work_id", model.EntityTypeWork),
	rehangRef("catalog_user_save", "work_id", model.EntityTypeWork),
	rehangRef("catalog_user_work_rating", "work_id", model.EntityTypeWork),
	rehangRef("catalog_user_work_state", "work_id", model.EntityTypeWork),
	rehangRef("catalog_walkthrough", "work_id", model.EntityTypeWork),
	rehangRef("catalog_walkthrough_character", "character_id", model.EntityTypeCharacter),
	rehangRef("catalog_work_character", "character_id", model.EntityTypeCharacter),
	rehangRef("catalog_work_character", "work_id", model.EntityTypeWork),
	rehangRef("catalog_work_cover", "work_id", model.EntityTypeWork),
	rehangRef("catalog_work_engine", "work_id", model.EntityTypeWork),
	rehangRef("catalog_work_intro", "work_id", model.EntityTypeWork),
	rehangRef("catalog_work_label", "label_id", model.EntityTypeLabel),
	rehangRef("catalog_work_label", "work_id", model.EntityTypeWork),
	rehangRef("catalog_work_platform", "work_id", model.EntityTypeWork),
	rehangRef("catalog_work_playtime", "work_id", model.EntityTypeWork),
	rehangRef("catalog_work_popularity", "work_id", model.EntityTypeWork),
	rehangRef("catalog_work_rating", "work_id", model.EntityTypeWork),
	rehangRef("catalog_work_relation", "a_work_id", model.EntityTypeWork),
	rehangRef("catalog_work_relation", "b_work_id", model.EntityTypeWork),
	rehangRef("catalog_work_screenshot", "work_id", model.EntityTypeWork),
	rehangRef("catalog_work_tag", "work_id", model.EntityTypeWork),
	rehangRef("catalog_work_title", "work_id", model.EntityTypeWork),
	{"edit_suppressed_row", "entity_id",
		fmt.Sprintf("CASE t.entity_type WHEN '%s' THEN %d WHEN '%s' THEN %d WHEN '%s' THEN %d WHEN '%s' THEN %d WHEN '%s' THEN %d END",
			editspec.TypeWork, model.EntityTypeWork, editspec.TypeCharacter, model.EntityTypeCharacter,
			editspec.TypeLabel, model.EntityTypeLabel,
			editspec.TypePerson, model.EntityTypePerson, editspec.TypeCreditName, model.EntityTypeCreditName),
		[]int16{model.EntityTypeWork, model.EntityTypeCharacter, model.EntityTypeLabel, model.EntityTypePerson, model.EntityTypeCreditName}, stepRehang},
}

var mergeRefExclusions = map[string]string{
	"catalog_activity_item.work_id":              "a feed item already pushed to community names the work the user acted on; a reader resolving its object_ref follows the merge redirect",
	"catalog_claim_event.work_id":                "append-only claim history, addressed to the id that was claimed",
	"catalog_revision.entity_id":                 "append-only history; the merge writes its own revision rows on both sides",
	"edit_proposal.entity_id":                    "editing history, addressed to the id that was actually edited; ExecuteMerge declines the open ones",
	"edit_revision.entity_id":                    "editing history, addressed to the id that was actually edited",
	"catalog_match_candidate.a_id":               "reconciliation queue about the source id; the matcher regenerates it",
	"catalog_match_candidate.b_id":               "reconciliation queue about the source id; the matcher regenerates it",
	"catalog_match_rejection.entity_id":          "audit trail of what was actually compared",
	"catalog_merge_proposal.source_entity_id":    "the merge's own record of its source",
	"catalog_merge_proposal.target_entity_id":    "the merge's own record of its target",
	"catalog_deletion_request.entity_id":         "the request's own record of what it asked to delete; an executor that finds the entry merged away closes the request",
	"catalog_split_request.entity_id":            "the split's own record of the work it split; an executor that finds the work merged away closes the request",
	"catalog_split_request.new_work_id":          "the split's own record of the work it created; undo merges that work back into entity_id",
	"catalog_work.product_work_id":               "a product-side claim id, not a catalog entity id; retireSource frees it",
	"catalog_user_work_rating_tombstone.work_id": "deletion log, addressed to the work the rating was on when it was deleted",
	"catalog_user_work_view.work_id":             "browsing history; a moved row would leave its copy in catalog_merge_movement, which survives the user clearing or switching off history. The retired id drops out of reads and the 90-day sweep deletes the row",
	"catalog_work_media_order.work_id":           "the order of the source work's own images; the target keeps its own order, merged-in images sort after it, and an unmerge revives the source with its order intact",
}

func rehangRef(table, column string, family int16) mergeRef {
	return mergeRef{table, column, fmt.Sprint(family), []int16{family}, stepRehang}
}

// rehangEntity repoints every child/reference of source onto target,
// deleting rows that would violate the target's unique constraints (the
// child already exists on the target — a true duplicate). It returns the work
// ids whose rendered content changed, per the wave-118 touch matrix: a work
// renders credits[], its roster and its brand labels, so credit / character /
// label merges rewrite works that are not themselves part of the merge; person
// and org ids never reach the work face, so those merges touch nothing.
//
// Suppression identity keys that contain a merge-able id (wave 09/D13) are not
// columns mergeRefs could name: a credit_name merge rewrites keys hanging off
// works that are not in the merge at all. Those rewrites come from the editing
// registry, where every field declares its IdentitySpec.
func rehangEntity(tx *gorm.DB, reg *editing.Registry, p mergePlan) ([]int64, error) {
	stmts, err := rehangStmts(reg, p)
	if err != nil {
		return nil, err
	}
	return execAll(tx, stmts)
}

func rehangStmts(reg *editing.Registry, p mergePlan) ([]mergeStmt, error) {
	src, dst := p.src, p.dst
	switch p.entityType {
	case model.EntityTypePerson:
		stmts := []mergeStmt{
			{`UPDATE catalog_credit_name SET person_id = ? WHERE person_id = ?`, []any{dst, src}, false},
		}
		stmts = append(stmts, introStmts(p, "catalog_person_intro", "person_id")...)
		stmts = append(stmts, suppressedRowStmts(p, editspec.TypePerson)...)
		stmts = append(stmts, identityFollowStmts(reg, editspec.TagPerson, src, dst)...)
		return append(stmts, entityRelationStmts(p)...), nil

	case model.EntityTypeCreditName:
		stmts := []mergeStmt{
			archiveDeleteReturning(p, "catalog_credit", `t.credit_name_id = ? AND `+editspec.NotCuratedLaneSQL("t.source_id")+`
			     AND EXISTS (SELECT 1 FROM catalog_credit c
			                  WHERE c.credit_name_id = ? AND `+curatedCreditC+`
			                    AND c.work_id = t.work_id AND c.role_id = t.role_id
			                    AND COALESCE(c.character_id, 0) = COALESCE(t.character_id, 0))`,
				[]any{dst, src}, "work_id"),
			{`UPDATE catalog_credit c SET credit_name_id = ? WHERE c.credit_name_id = ?
			    AND NOT EXISTS (SELECT 1 FROM catalog_credit d
			                     WHERE d.work_id = c.work_id AND d.credit_name_id = ?
			                       AND d.role_id = c.role_id
			                       AND COALESCE(d.character_id, 0) = COALESCE(c.character_id, 0))
			  RETURNING c.work_id`, []any{dst, src, dst}, true},
			creditStampCarryStmt(`d.credit_name_id = ? AND s.credit_name_id = ?
			    AND s.work_id = d.work_id AND s.role_id = d.role_id
			    AND COALESCE(s.character_id, 0) = COALESCE(d.character_id, 0)`, dst, src),
			archiveDeleteReturning(p, "catalog_credit", "t.credit_name_id = ?", []any{src}, "work_id"),
		}
		stmts = append(stmts, aliasDemoteStmts(p, nameAliasTable)...)
		stmts = append(stmts,
			archiveDelete(p, "catalog_name_alias", `t.credit_name_id = ? AND `+editspec.NotCuratedLaneSQL("t.source_id")+`
			     AND EXISTS (SELECT 1 FROM catalog_name_alias a
			                  WHERE a.credit_name_id = ? AND `+editspec.CuratedLaneSQL("a.source_id")+`
			                    AND a.name = t.name AND a.lang = t.lang)`, dst, src),
			mergeStmt{`UPDATE catalog_name_alias a SET credit_name_id = ? WHERE a.credit_name_id = ?
			    AND NOT EXISTS (SELECT 1 FROM catalog_name_alias b
			                     WHERE b.credit_name_id = ? AND b.name = a.name AND b.lang = a.lang)`, []any{dst, src, dst}, false},
			archiveDelete(p, "catalog_name_alias", "t.credit_name_id = ?", src),
			mergeStmt{`UPDATE catalog_person SET primary_credit_name_id = ? WHERE primary_credit_name_id = ?`, []any{dst, src}, false},
		)
		stmts = append(stmts, suppressedRowStmts(p, editspec.TypeCreditName)...)
		stmts = append(stmts, identityFollowStmts(reg, editspec.TagCreditName, src, dst)...)
		return append(stmts, entityRelationStmts(p)...), nil

	case model.EntityTypeLabel:
		stmts := []mergeStmt{
			{`UPDATE catalog_credit SET label_id = ? WHERE label_id = ? RETURNING work_id`, []any{dst, src}, true},
		}
		stmts = append(stmts, aliasDemoteStmts(p, labelAliasTable)...)
		stmts = append(stmts,
			archiveDelete(p, "catalog_label_alias", `t.label_id = ? AND `+editspec.NotCuratedLaneSQL("t.source_id")+`
			     AND EXISTS (SELECT 1 FROM catalog_label_alias a
			                  WHERE a.label_id = ? AND `+editspec.CuratedLaneSQL("a.source_id")+`
			                    AND a.name = t.name AND a.lang = t.lang)`, dst, src),
			mergeStmt{`UPDATE catalog_label_alias a SET label_id = ? WHERE a.label_id = ?
			    AND NOT EXISTS (SELECT 1 FROM catalog_label_alias b
			                     WHERE b.label_id = ? AND b.name = a.name AND b.lang = a.lang)`, []any{dst, src, dst}, false},
			archiveDelete(p, "catalog_label_alias", "t.label_id = ?", src),
		)
		stmts = append(stmts, introStmts(p, "catalog_label_intro", "label_id")...)
		stmts = append(stmts,
			mergeStmt{`UPDATE catalog_work_label e SET label_id = ? WHERE e.label_id = ?
			    AND NOT EXISTS (SELECT 1 FROM catalog_work_label x
			                     WHERE x.work_id = e.work_id AND x.label_id = ? AND x.kind = e.kind)
			  RETURNING e.work_id`, []any{dst, src, dst}, true},
			archiveDeleteReturning(p, "catalog_work_label", "t.label_id = ?", []any{src}, "work_id"),
			mergeStmt{`UPDATE catalog_release_label e SET label_id = ? WHERE e.label_id = ?
			    AND NOT EXISTS (SELECT 1 FROM catalog_release_label x
			                     WHERE x.release_id = e.release_id AND x.label_id = ? AND x.kind = e.kind)
			  RETURNING (SELECT r.work_id FROM catalog_release r WHERE r.id = e.release_id)`, []any{dst, src, dst}, true},
			archiveDeleteReturning(p, "catalog_release_label", "t.label_id = ?", []any{src},
				"(SELECT r.work_id FROM catalog_release r WHERE r.id = gone.release_id)"),
			mergeStmt{`UPDATE catalog_user_entity_follow f SET entity_id = ? WHERE f.entity_type = ? AND f.entity_id = ?
			    AND NOT EXISTS (SELECT 1 FROM catalog_user_entity_follow x
			                     WHERE x.actor_uid = f.actor_uid AND x.entity_type = ? AND x.entity_id = ?)`,
				[]any{dst, model.EntityTypeLabel, src, model.EntityTypeLabel, dst}, false},
			mergeStmt{`DELETE FROM catalog_user_entity_follow WHERE entity_type = ? AND entity_id = ?`,
				[]any{model.EntityTypeLabel, src}, false},
		)
		stmts = append(stmts, labelRelationStmts(p)...)
		stmts = append(stmts, suppressedRowStmts(p, editspec.TypeLabel)...)
		stmts = append(stmts, identityFollowStmts(reg, editspec.TagLabel, src, dst)...)
		stmts = append(stmts, mergeStmt{editspec.PurgeSuppressedLabelRelationsSQL, []any{dst, dst}, false})
		return append(stmts, entityRelationStmts(p)...), nil

	case model.EntityTypeCharacter:
		stmts := []mergeStmt{
			archiveDeleteReturning(p, "catalog_credit", `t.character_id = ? AND `+editspec.NotCuratedLaneSQL("t.source_id")+`
			     AND EXISTS (SELECT 1 FROM catalog_credit c
			                  WHERE c.character_id = ? AND `+curatedCreditC+`
			                    AND c.work_id = t.work_id AND c.credit_name_id = t.credit_name_id
			                    AND c.role_id = t.role_id)`, []any{dst, src}, "work_id"),
		}
		stmts = append(stmts, aliasDemoteStmts(p, characterAliasTable)...)
		stmts = append(stmts,
			archiveDelete(p, "catalog_character_alias", `t.character_id = ? AND `+editspec.NotCuratedLaneSQL("t.source_id")+`
			     AND EXISTS (SELECT 1 FROM catalog_character_alias a
			                  WHERE a.character_id = ? AND `+editspec.CuratedLaneSQL("a.source_id")+`
			                    AND a.name = t.name AND a.lang = t.lang)`, dst, src),
			mergeStmt{`UPDATE catalog_credit c SET character_id = ? WHERE c.character_id = ?
			    AND NOT EXISTS (SELECT 1 FROM catalog_credit d
			                     WHERE d.work_id = c.work_id AND d.credit_name_id = c.credit_name_id
			                       AND d.role_id = c.role_id AND COALESCE(d.character_id, 0) = ?)
			  RETURNING c.work_id`, []any{dst, src, dst}, true},
			creditStampCarryStmt(`d.character_id = ? AND s.character_id = ?
			    AND s.work_id = d.work_id AND s.credit_name_id = d.credit_name_id
			    AND s.role_id = d.role_id`, dst, src),
			archiveDeleteReturning(p, "catalog_credit", "t.character_id = ?", []any{src}, "work_id"),
			mergeStmt{`UPDATE catalog_character_alias a SET character_id = ? WHERE a.character_id = ?
			    AND NOT EXISTS (SELECT 1 FROM catalog_character_alias b
			                     WHERE b.character_id = ? AND b.name = a.name AND b.lang = a.lang)`, []any{dst, src, dst}, false},
			archiveDelete(p, "catalog_character_alias", "t.character_id = ?", src),
			mergeStmt{`UPDATE catalog_work_character d
			    ` + rosterSurvivorshipSet + `
			    FROM catalog_work_character s
			    WHERE d.character_id = ? AND s.character_id = ? AND s.work_id = d.work_id`, []any{dst, src}, false},
			mergeStmt{`UPDATE catalog_work_character e SET character_id = ?, updated_at = now() WHERE e.character_id = ?
			    AND NOT EXISTS (SELECT 1 FROM catalog_work_character x
			                     WHERE x.work_id = e.work_id AND x.character_id = ?)
			  RETURNING e.work_id`, []any{dst, src, dst}, true},
			archiveDeleteReturning(p, "catalog_work_character", "t.character_id = ?", []any{src}, "work_id"),
		)
		stmts = append(stmts, introStmts(p, "catalog_character_intro", "character_id")...)
		stmts = append(stmts,
			// Kept-verdict cache, not data: dropped rather than repointed.
			mergeStmt{`DELETE FROM catalog_character_intro_panel_verdict WHERE character_id = ?`, []any{src}, false},
			archiveDelete(p, "catalog_character_trait_link", `t.character_id = ? AND `+editspec.NotCuratedLaneSQL("t.source_id")+`
			     AND EXISTS (SELECT 1 FROM catalog_character_trait_link c
			                  WHERE c.character_id = ? AND `+editspec.CuratedLaneSQL("c.source_id")+`
			                    AND c.trait_id = t.trait_id)`, dst, src),
			mergeStmt{`UPDATE catalog_character_trait_link t SET character_id = ? WHERE t.character_id = ?
			    AND NOT EXISTS (SELECT 1 FROM catalog_character_trait_link x
			                     WHERE x.character_id = ? AND x.trait_id = t.trait_id)`,
				[]any{dst, src, dst}, false},
			archiveDelete(p, "catalog_character_trait_link", "t.character_id = ?", src),
			mergeStmt{`UPDATE catalog_character SET instance_of = ? WHERE instance_of = ?`, []any{dst, src}, false},
			mergeStmt{`UPDATE catalog_walkthrough_character SET character_id = ? WHERE character_id = ?`, []any{dst, src}, false},
		)
		stmts = append(stmts, suppressedRowStmts(p, editspec.TypeCharacter)...)
		stmts = append(stmts, mergeStmt{editspec.PurgeSuppressedCharacterTraitsSQL, []any{dst}, false})
		stmts = append(stmts, identityFollowStmts(reg, editspec.TagCharacter, src, dst)...)
		return append(stmts, entityRelationStmts(p)...), nil

	case model.EntityTypeWork:
		return workRehangStmts(reg, p), nil
	}
	return nil, fmt.Errorf("catalog merge: unsupported entity type %d", p.entityType)
}

// rehangEntity's `NOT EXISTS` + unconditional DELETE pairs settle a unique-key
// collision by keeping whatever the target already had, which for
// catalog_credit and catalog_character_alias silently threw away the human
// lane's row: credit rows never enter a catalog_revision snapshot and
// edit_revision records intentions rather than machine deletes, so a curated
// credit lost to a merge left no retrievable trace anywhere. Pillar 6 ("what a
// person wrote outranks a machine refresh") decides it at row level, so each of
// those pairs is preceded by a statement that removes the upstream row standing
// on the key instead. Both tables hold 0 curated rows today (2026-08), which is
// exactly why this is cheap now.
var (
	curatedCreditC = editspec.CuratedLaneSQL("c.source_id")

	// catalog_work_character has no source column: one (work, character) pair is
	// a single consensus row every importer and every merge writes into, and the
	// only record of who set a column is its field_provenance stamp. The two
	// machine rules stay as they were; a stamped column simply keeps what the
	// person put there. Both axes of the merge share this clause because they
	// were copy-pasted from each other.
	rosterSurvivorshipSet = `SET kind = CASE
		        WHEN ` + editspec.HumanFieldProvenanceSQL("d.field_provenance", "kind") + ` THEN d.kind
		        WHEN d.kind = 0 THEN s.kind
		        ELSE d.kind END,
		    spoiler = CASE
		        WHEN ` + editspec.HumanFieldProvenanceSQL("d.field_provenance", "spoiler") + ` THEN d.spoiler
		        ELSE GREATEST(d.spoiler, s.spoiler) END,
		    updated_at = now()`
)

// The NOT EXISTS + archive pairs above keep the survivor's row on a credit key
// collision; this runs between them so a person's correction on the archived
// imported row is not lost with it.
func creditStampCarryStmt(pairing string, args ...any) mergeStmt {
	return mergeStmt{sql: `UPDATE catalog_credit d
		    ` + editspec.CreditStampCarrySet("d", "s") + `
		    FROM catalog_credit s
		    WHERE ` + pairing + `
		      AND ` + editspec.NotCuratedLaneSQL("d.source_id") + `
		      AND ` + editspec.NotCuratedLaneSQL("s.source_id") + `
		      AND ` + editspec.CreditHumanStampedSQL("s"), args: args}
}

func identityFollowStmts(reg *editing.Registry, entityTag string, src, dst int64) []mergeStmt {
	follow := reg.IdentityFollowStmts(entityTag, src, dst, nil)
	out := make([]mergeStmt, 0, len(follow))
	for _, s := range follow {
		out = append(out, mergeStmt{sql: s.SQL, args: s.Args})
	}
	return out
}

// Unmerge rebuilds the loser only from its snapshot and the archive, and every
// suppression row here moves or is dropped, so a rebuilt work lost them all:
// the archive keeps a copy of each, moved ones included (restoreSuppressedRow).
func suppressedRowStmts(p mergePlan, entityType string) []mergeStmt {
	src, dst := p.src, p.dst
	return []mergeStmt{
		{`INSERT INTO catalog_merge_archive (proposal_id, table_name, row)
		    SELECT ?, '` + suppressedRowTable + `', to_jsonb(s) FROM edit_suppressed_row s
		    WHERE s.entity_type = ? AND s.entity_id = ?`,
			[]any{p.proposalID, entityType, src}, false},
		{`UPDATE edit_suppressed_row s SET entity_id = ?
		    WHERE s.entity_type = ? AND s.entity_id = ?
		    AND NOT EXISTS (SELECT 1 FROM edit_suppressed_row x
		                     WHERE x.entity_type = s.entity_type AND x.entity_id = ?
		                       AND x.field_key = s.field_key AND x.identity_key = s.identity_key)`,
			[]any{dst, entityType, src, dst}, false},
		{`DELETE FROM edit_suppressed_row WHERE entity_type = ? AND entity_id = ?`,
			[]any{entityType, src}, false},
	}
}

func labelRelationStmts(p mergePlan) []mergeStmt {
	src, dst := p.src, p.dst
	return []mergeStmt{
		archiveDelete(p, "catalog_label_relation",
			"(t.label_id = ? AND t.other_label_id = ?) OR (t.label_id = ? AND t.other_label_id = ?)", src, dst, dst, src),
		{`UPDATE catalog_label_relation r SET label_id = ? WHERE r.label_id = ?
		    AND NOT EXISTS (SELECT 1 FROM catalog_label_relation x
		                     WHERE x.label_id = ? AND x.other_label_id = r.other_label_id
		                       AND x.relation = r.relation AND x.source_id = r.source_id)`,
			[]any{dst, src, dst}, false},
		archiveDelete(p, "catalog_label_relation", "t.label_id = ?", src),
		{`UPDATE catalog_label_relation r SET other_label_id = ? WHERE r.other_label_id = ?
		    AND NOT EXISTS (SELECT 1 FROM catalog_label_relation x
		                     WHERE x.other_label_id = ? AND x.label_id = r.label_id
		                       AND x.relation = r.relation AND x.source_id = r.source_id)`,
			[]any{dst, src, dst}, false},
		archiveDelete(p, "catalog_label_relation", "t.other_label_id = ?", src),
	}
}

func entityRelationStmts(p mergePlan) []mergeStmt {
	et, src, dst := p.entityType, p.src, p.dst
	return []mergeStmt{
		archiveDelete(p, "catalog_entity_relation",
			"t.entity_type = ? AND ((t.a_id = ? AND t.b_id = ?) OR (t.a_id = ? AND t.b_id = ?))", et, src, dst, dst, src),
		{`UPDATE catalog_entity_relation e SET a_id = ? WHERE e.entity_type = ? AND e.a_id = ?
		    AND NOT EXISTS (SELECT 1 FROM catalog_entity_relation x
		                     WHERE x.entity_type = e.entity_type AND x.a_id = ? AND x.b_id = e.b_id
		                       AND x.relation_type_id = e.relation_type_id)`,
			[]any{dst, et, src, dst}, false},
		archiveDelete(p, "catalog_entity_relation", "t.entity_type = ? AND t.a_id = ?", et, src),
		{`UPDATE catalog_entity_relation e SET b_id = ? WHERE e.entity_type = ? AND e.b_id = ?
		    AND NOT EXISTS (SELECT 1 FROM catalog_entity_relation x
		                     WHERE x.entity_type = e.entity_type AND x.b_id = ? AND x.a_id = e.a_id
		                       AND x.relation_type_id = e.relation_type_id)`,
			[]any{dst, et, src, dst}, false},
		archiveDelete(p, "catalog_entity_relation", "t.entity_type = ? AND t.b_id = ?", et, src),
	}
}

func execAll(tx *gorm.DB, stmts []mergeStmt) ([]int64, error) {
	var touched []int64
	for _, s := range stmts {
		if !s.collectWorks {
			if err := tx.Exec(s.sql, s.args...).Error; err != nil {
				return nil, err
			}
			continue
		}
		var ids []int64
		if err := tx.Raw(s.sql, s.args...).Scan(&ids).Error; err != nil {
			return nil, err
		}
		touched = append(touched, ids...)
	}
	return touched, nil
}
