// Package migrate owns the kun_ai schema migration: the AutoMigrate table list
// plus the idempotent raw-SQL section for the two usage indexes. It is called
// by cmd/migrate-ai and by the ai integration tests (which provision their
// database with the exact production schema). No seed — the routes are code
// constants (internal/platform/ai/route) and budget rows are inserted by ops.
package migrate

import (
	"fmt"

	"api/internal/platform/ai/model"

	"gorm.io/gorm"
)

// Run applies the full kun_ai schema (tables + raw-SQL indexes). Idempotent:
// safe on every deploy and repeatedly against the same database.
func Run(db *gorm.DB) error {
	if err := db.AutoMigrate(
		&model.AIUsage{},
		&model.AIRouteBudget{},
	); err != nil {
		return fmt.Errorf("ai automigrate: %w", err)
	}
	// 2026-12-10: the LLM gateway moved to its own service and database
	// (KunMoe/nextmoe-ai-geteway, database ai_gateway), which took the llm_*
	// tables with their rows. This migration no longer creates or alters them;
	// the copies left in kun_ai are dropped by hand once the new service has
	// run on its own data (see docs/ai/llm-gateway.md).
	return rawSQL(db)
}

// rawSQL creates the ai_usage access indexes AutoMigrate does not derive from
// the model (doc 20 §5: site-leading tenant view + route-leading scenario
// trend; the budget fuse aggregates the current-day window off the site index).
// Every statement is CREATE INDEX IF NOT EXISTS, so this reruns freely.
func rawSQL(db *gorm.DB) error {
	for _, ix := range []struct{ name, stmt string }{
		{"idx_ai_usage_site_created", `
			CREATE INDEX IF NOT EXISTS idx_ai_usage_site_created
			    ON ai_usage(site, created_at)`},
		{"idx_ai_usage_route_created", `
			CREATE INDEX IF NOT EXISTS idx_ai_usage_route_created
			    ON ai_usage(route, created_at)`},
	} {
		if err := db.Exec(ix.stmt).Error; err != nil {
			return fmt.Errorf("create index %s: %w", ix.name, err)
		}
	}
	return nil
}
