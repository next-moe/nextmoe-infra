package editing

import (
	"context"

	"gorm.io/gorm"
)

type reviewerKey struct{}

func DecidingReviewer(ctx context.Context) (int64, bool) {
	uid, ok := ctx.Value(reviewerKey{}).(int64)
	return uid, ok
}

// An entity's owner reviews its fields without a permission, so an owner who
// could grant identity would be the VNDB-id squatter wave 154 shut out.
func applyContext(ctx context.Context, pol Policy, decider PolicyContext) context.Context {
	if pol.reviewsByPermission(decider) {
		return context.WithValue(ctx, reviewerKey{}, decider.UserID)
	}
	return ctx
}

func holdsForReview(ctx context.Context, db *gorm.DB, f *FieldSpec, pol Policy, actor PolicyContext, entityID int64, value any) (bool, error) {
	if f.HoldsForReview == nil || pol.reviewsByPermission(actor) {
		return false, nil
	}
	return f.HoldsForReview(ctx, db, entityID, value)
}
