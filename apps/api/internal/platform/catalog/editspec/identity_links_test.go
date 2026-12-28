package editspec_test

import (
	"testing"

	"api/internal/platform/catalog/editspec"
	"api/internal/platform/catalog/model"
	"api/internal/platform/editing"
)

func workRef(t *testing.T, workID int64, sourceID int16, externalID string) model.CatalogExternalRef {
	t.Helper()
	var r model.CatalogExternalRef
	if err := testDB.Where("entity_type = ? AND entity_id = ? AND source_id = ? AND external_id = ?",
		model.EntityTypeWork, workID, sourceID, externalID).First(&r).Error; err != nil {
		t.Fatalf("ref %d:%s on work %d: %v", sourceID, externalID, workID, err)
	}
	return r
}

func proposeLinks(t *testing.T, e *editing.Engine, actor editing.PolicyContext, workID int64, links ...any) (*editing.Proposal, *editing.Revision) {
	t.Helper()
	prop, rev, err := e.CreateProposal(testCtx, editing.CreateProposalInput{
		EntityType: editspec.TypeWork, EntityID: workID,
		Patch: map[string]any{editspec.FieldWorkLinks: links}, Actor: actor,
	})
	if err != nil {
		t.Fatalf("propose links: %v", err)
	}
	return prop, rev
}

func TestApprovedIdentityLinkIsConfirmed(t *testing.T) {
	e := newEngine(t)
	work := createWork(t, "作品")

	prop, rev := proposeLinks(t, e, realActor(100), work.ID, "https://vndb.org/v70816")
	if rev != nil || prop.Status != editing.StatusOpen {
		t.Fatalf("a user's link edit must queue: status %d", prop.Status)
	}
	if _, err := e.MergeProposal(testCtx, prop.ID, realActor(200, "ren"), ""); err != nil {
		t.Fatalf("approve: %v", err)
	}
	r := workRef(t, work.ID, vndbSource, "v70816")
	if r.LinkKind != model.LinkKindExact || r.MatchedBy != "curated" || r.VerifiedBy == nil || *r.VerifiedBy != 200 || r.VerifiedAt == nil {
		t.Fatalf("the approved identity link must be confirmed by its reviewer: %+v", r)
	}
}

func TestReviewerIdentityLinkIsConfirmedAtOnce(t *testing.T) {
	e := newEngine(t)
	work := createWork(t, "作品")

	_, rev := proposeLinks(t, e, realActor(200, "ren"), work.ID, "https://bgm.tv/subject/609972")
	if rev == nil {
		t.Fatal("a reviewer's link edit must apply at once")
	}
	r := workRef(t, work.ID, 3, "609972")
	if r.LinkKind != model.LinkKindExact || r.VerifiedBy == nil || *r.VerifiedBy != 200 {
		t.Fatalf("a reviewer's own identity link must be confirmed: %+v", r)
	}
}

func TestTrustedEditorIdentityLinkWaitsForAReviewer(t *testing.T) {
	e := newEngine(t)
	work := createWork(t, "作品")

	prop, rev := proposeLinks(t, e, trustedEditor(), work.ID, "https://x.com/studio_x")
	if rev == nil || prop.Status != editing.StatusMerged {
		t.Fatalf("a trusted editor's related link must apply at once: status %d", prop.Status)
	}

	prop, rev = proposeLinks(t, e, trustedEditor(), work.ID, "https://x.com/studio_x", "https://vndb.org/v123")
	if rev != nil || prop.Status != editing.StatusOpen {
		t.Fatalf("a trusted editor's new identity link must wait for a reviewer: status %d", prop.Status)
	}
	var n int64
	testDB.Model(&model.CatalogExternalRef{}).Where("entity_id = ? AND external_id = ?", work.ID, "v123").Count(&n)
	if n != 0 {
		t.Fatal("a held identity link was written before review")
	}
	if _, err := e.MergeProposal(testCtx, prop.ID, realActor(200, "ren"), ""); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if r := workRef(t, work.ID, vndbSource, "v123"); r.LinkKind != model.LinkKindExact {
		t.Fatalf("the approved identity link must be confirmed: %+v", r)
	}

	prop, rev = proposeLinks(t, e, trustedEditor(), work.ID, "https://vndb.org/v123", "https://example.com/kimi")
	if rev == nil || prop.Status != editing.StatusMerged {
		t.Fatalf("keeping a confirmed identity link claims nothing new and must apply at once: status %d", prop.Status)
	}
	if r := workRef(t, work.ID, vndbSource, "v123"); r.LinkKind != model.LinkKindExact || r.VerifiedBy == nil || *r.VerifiedBy != 200 {
		t.Fatalf("re-saving the links demoted a confirmed identity link: %+v", r)
	}
	testDB.Model(&model.CatalogExternalRef{}).Where("entity_id = ? AND external_id = ?", work.ID, "studio_x").Count(&n)
	if n != 0 {
		t.Fatal("a link the edit removed is still there")
	}
}

func TestIdentityLinkHeldElsewhereStaysProbable(t *testing.T) {
	e := newEngine(t)
	holder := createWork(t, "本来の作品")
	work := createWork(t, "作品")
	if err := testDB.Create(&model.CatalogExternalRef{
		EntityType: model.EntityTypeWork, EntityID: holder.ID,
		SourceID: vndbSource, ExternalID: "v555", LinkKind: model.LinkKindExact, MatchedBy: "importer",
	}).Error; err != nil {
		t.Fatal(err)
	}

	mergeField(t, e, work.ID, editspec.FieldWorkLinks, []any{"https://vndb.org/v555"})
	if r := workRef(t, work.ID, vndbSource, "v555"); r.LinkKind != model.LinkKindProbable || r.VerifiedBy != nil {
		t.Fatalf("an id another work holds must stay a candidate: %+v", r)
	}
	if r := workRef(t, holder.ID, vndbSource, "v555"); r.LinkKind != model.LinkKindExact {
		t.Fatalf("the holder lost its anchor: %+v", r)
	}
}
