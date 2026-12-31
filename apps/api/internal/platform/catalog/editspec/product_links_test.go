package editspec_test

import (
	"errors"
	"testing"

	"api/internal/platform/catalog/editspec"
	"api/internal/platform/catalog/model"
	"api/internal/platform/editing"
)

const heldPage = "https://www.dlsite.com/maniax/work/=/product_id/RJ01236357.html"

func seedRef(t *testing.T, entityType int16, entityID int64, linkKind int16, matchedBy string) {
	t.Helper()
	if err := testDB.Create(&model.CatalogExternalRef{
		EntityType: entityType, EntityID: entityID, SourceID: model.SourceDLsite,
		ExternalID: "RJ01236357", LinkKind: linkKind, MatchedBy: matchedBy,
	}).Error; err != nil {
		t.Fatal(err)
	}
}

func linkHeldPage(e *editing.Engine, actor editing.PolicyContext, workID int64, extra ...any) error {
	_, _, err := e.CreateProposal(testCtx, editing.CreateProposalInput{
		EntityType: editspec.TypeWork, EntityID: workID, Actor: actor,
		Patch: map[string]any{editspec.FieldWorkLinks: append([]any{heldPage}, extra...)},
	})
	return err
}

func TestLinkingAHeldProductIsRefusedWithItsHolder(t *testing.T) {
	cases := map[string]func(t *testing.T, holder *model.CatalogWork){
		"bound to a release": func(t *testing.T, holder *model.CatalogWork) {
			rel := model.CatalogRelease{WorkID: holder.ID, Kind: model.ReleaseKindDigital, Extra: []byte(`{}`)}
			if err := testDB.Create(&rel).Error; err != nil {
				t.Fatal(err)
			}
			seedRef(t, model.EntityTypeRelease, rel.ID, model.LinkKindExact, "rule:dlsite-bgm-xlink")
		},
		"linked by an editor": func(t *testing.T, holder *model.CatalogWork) {
			seedRef(t, model.EntityTypeWork, holder.ID, model.LinkKindRelated, "curated")
		},
	}
	for name, hold := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEngine(t)
			holder := createWork(t, "先に登録された作品")
			hold(t, holder)
			work := createWork(t, "後から来た作品")

			// realActor(100) has no review permission: the edit would only queue.
			for _, actor := range []editing.PolicyContext{realActor(100), realActor(200, "ren")} {
				err := linkHeldPage(e, actor, work.ID)
				var held *editspec.ProductHeldError
				if !errors.As(err, &held) || held.WorkID != holder.ID || held.WorkName != holder.DisplayName {
					t.Fatalf("want a refusal naming work %d, got %v", holder.ID, err)
				}
				var val *editing.ValidationError
				if !errors.As(err, &val) || val.Key != editspec.FieldWorkLinks {
					t.Fatalf("the refusal must read as a validation error of the links field: %v", err)
				}
			}
			if err := linkHeldPage(e, realActor(200, "ren"), holder.ID); err != nil {
				t.Fatalf("the holder may link its own product: %v", err)
			}
		})
	}
}

func TestProductSharedBeforeTheCheckKeepsOtherLinksEditable(t *testing.T) {
	e := newEngine(t)
	first, second := createWork(t, "一作目"), createWork(t, "二作目")
	seedRef(t, model.EntityTypeWork, first.ID, model.LinkKindRelated, "curated")
	seedRef(t, model.EntityTypeWork, second.ID, model.LinkKindRelated, "curated")

	if err := linkHeldPage(e, realActor(200, "ren"), second.ID, "https://x.com/studio_x"); err != nil {
		t.Fatalf("adding another link: %v", err)
	}
}

func TestQuarantinedOrDeclinedWorkHoldsNoProduct(t *testing.T) {
	declined := model.ClaimStateDeclined
	for name, change := range map[string]map[string]any{
		"quarantined": {"status": model.WorkStatusQuarantine},
		"declined":    {"claim_state": declined},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEngine(t)
			other := createWork(t, "隠れた作品")
			seedRef(t, model.EntityTypeWork, other.ID, model.LinkKindRelated, "curated")
			if err := testDB.Model(other).Updates(change).Error; err != nil {
				t.Fatal(err)
			}
			if err := linkHeldPage(e, realActor(200, "ren"), createWork(t, "公開作品").ID); err != nil {
				t.Fatalf("a work readers cannot see must not hold the product: %v", err)
			}
		})
	}
}
