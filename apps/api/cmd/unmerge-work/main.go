// Undo one executed work merge.
//
// -undo takes it back under the source's original id through
// MergeService.UndoMerge. The editor's undo route reaches that only for
// editor-filed merges inside the undo window, so a pipeline merge older than
// the window (Corona Blossom Vol.2/3, 2026-12-11) had no way back but this;
// -window-days widens the window for one run.
//
// MergeService.Unmerge has existed since the merge machinery was written and
// has never had a route or a CLI, so on 2026-09-05 when the queue adjudicator
// folded two different games called ふたりぐらし into one work — nine days
// before the contradicting-exact-ref veto shipped — there was no way to take it
// back, and the survivor has carried vndb v7635 (2008) and v63090 (2025) since.
//
// What Unmerge restores is the work row and its titles, from the merged_source
// revision snapshot, under a NEW id, plus every row the merge archived instead
// of moving (catalog_merge_archive): the loser's intros, covers and duplicates
// the survivor already had, and for an absorb every imported row and the
// original refs. Rows the merge MOVED — refs, releases, credits, tags, covers
// and characters the survivor lacked — stay on the survivor. So this prints
// what is still sitting on the survivor and names the upstream ids on each
// side, because redistributing those is a second, hand-adjudicated step and
// the operator needs to see the size of it before starting.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	"api/internal/infrastructure/database"
	"api/internal/platform/catalog/model"
	"api/internal/platform/catalog/repository"
	"api/internal/platform/catalog/service"
	"api/internal/platform/settings"
	"api/internal/platform/settings/keys"
	"api/pkg/config"
	"api/pkg/logger"

	"github.com/joho/godotenv"
	"gorm.io/gorm"
)

func main() {
	dsn := flag.String("dsn", "", "catalog DSN (default: KUN_CATALOG_PG_* env)")
	actor := flag.Int64("actor", 0, "acting user id (REQUIRED)")
	proposalID := flag.Int64("proposal", 0, "executed merge proposal to undo (REQUIRED)")
	run := flag.Bool("run", false, "write (default: dry-run preview)")
	undo := flag.Bool("undo", false, "take the merge back under the source's ORIGINAL id (MergeService.UndoMerge) instead of rebuilding it under a new one; needs recorded merge movements")
	reason := flag.String("reason", "", "undo: reason recorded on the proposal (REQUIRED with -undo)")
	windowDays := flag.Int("window-days", 0, "undo: widen catalog.merge_undo_window_days for this run (0 = the setting's default)")
	flag.Parse()

	if *actor == 0 || *proposalID == 0 || (*undo && strings.TrimSpace(*reason) == "") {
		fmt.Fprintln(os.Stderr, "usage: unmerge-work [--dsn <dsn>] -actor <uid> -proposal <id> [-undo -reason <text> [-window-days N]] [-run]")
		os.Exit(2)
	}
	if *windowDays > 0 {
		name := keys.CatalogMergeUndoWindowDays.Name()
		settings.Resolve(keys.Live(), map[string]json.RawMessage{name: json.RawMessage(strconv.Itoa(*windowDays))}, nil)
		if got := keys.CatalogMergeUndoWindowDays.Get(); got != int64(*windowDays) {
			fmt.Fprintf(os.Stderr, "-window-days %d rejected by %s (now %d)\n", *windowDays, name, got)
			os.Exit(2)
		}
	}

	db, err := openDB(*dsn)
	if err != nil {
		slog.Error("connect", "err", err)
		os.Exit(1)
	}
	ctx := context.Background()

	p, err := loadExecuted(ctx, db, *proposalID)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	resolve := service.NewResolveService(repository.NewRedirectRepository(db))
	survivor, _, err := resolve.Resolve(ctx, model.EntityTypeWork, p.TargetEntityID)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := describe(ctx, db, p, survivor); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if !*run {
		if *undo {
			fmt.Printf("DRY-RUN (pass -run) proposal %d: would undo the merge and revive work %d under its own id\n",
				p.ID, p.SourceEntityID)
		} else {
			fmt.Printf("DRY-RUN (pass -run) proposal %d: would rebuild work %d from its merged_source snapshot\n",
				p.ID, p.SourceEntityID)
		}
		return
	}

	merge := service.NewMergeService(db, resolve)
	if *undo {
		rep, err := merge.UndoMerge(ctx, p.ID, *actor, *reason)
		if err != nil {
			slog.Error("undo", "proposal", p.ID, "err", err)
			os.Exit(1)
		}
		out, _ := json.MarshalIndent(rep, "", "  ")
		fmt.Printf("APPLIED undo of proposal %d: work %d is live again under its own id\n%s\n", p.ID, p.SourceEntityID, out)
		return
	}
	res, err := merge.Unmerge(ctx, p.ID, actor)
	if err != nil {
		slog.Error("unmerge", "proposal", p.ID, "err", err)
		os.Exit(1)
	}
	printRestore(res.Archive)
	fmt.Printf("APPLIED proposal %d: work %d rebuilt as %d with its titles and archived rows; refs, releases, "+
		"credits, tags, covers and characters the merge moved are still on %d and need a separate pass\n",
		p.ID, p.SourceEntityID, res.NewID, survivor)
}

func openDB(dsn string) (*gorm.DB, error) {
	if dsn != "" {
		logger.Init("development")
		return database.OpenJob(dsn)
	}
	_ = godotenv.Load("apps/api/.env")
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	logger.Init(cfg.Server.Env)
	catalogDB, err := database.NewPostgresDB(cfg.CatalogDatabase)
	if err != nil {
		return nil, err
	}
	return catalogDB.DB(), nil
}

func printRestore(a service.ArchiveRestore) {
	for _, table := range slices.Sorted(maps.Keys(a.Restored)) {
		fmt.Printf("  restored %-28s %d\n", table, a.Restored[table])
	}
	for _, sk := range a.Skipped {
		fmt.Printf("  skipped  %-28s archive #%d: %s\n", sk.Table, sk.ArchiveID, sk.Reason)
	}
}

func loadExecuted(ctx context.Context, db *gorm.DB, id int64) (*model.CatalogMergeProposal, error) {
	var p model.CatalogMergeProposal
	if err := db.WithContext(ctx).First(&p, id).Error; err != nil {
		return nil, fmt.Errorf("proposal %d: %w", id, err)
	}
	if p.EntityType != model.EntityTypeWork {
		return nil, fmt.Errorf("proposal %d is entity type %d, this tool only undoes work merges", id, p.EntityType)
	}
	if p.Status != model.ProposalStatusExecuted {
		return nil, fmt.Errorf("proposal %d is in status %d, want executed", id, p.Status)
	}
	return &p, nil
}

// describe prints the survivor's exact upstream ids and its release years. A
// merge that should never have happened shows up here as two upstream
// identities under one work, and the operator redistributes by those ids —
// there is nothing else to key the split on once the children have moved.
func describe(ctx context.Context, db *gorm.DB, p *model.CatalogMergeProposal, survivor int64) error {
	var refs []struct {
		Key        string `gorm:"column:key"`
		ExternalID string `gorm:"column:external_id"`
		LinkKind   int16  `gorm:"column:link_kind"`
	}
	if err := db.WithContext(ctx).Raw(`
		SELECT s.key, r.external_id, r.link_kind
		FROM catalog_external_ref r JOIN catalog_source s ON s.id = r.source_id
		WHERE r.entity_type = ? AND r.entity_id = ? AND r.dead_at IS NULL
		ORDER BY s.key, r.external_id`,
		model.EntityTypeWork, survivor).Scan(&refs).Error; err != nil {
		return err
	}
	var rels []struct {
		ID        int64  `gorm:"column:id"`
		ReleasedY *int   `gorm:"column:released_y"`
		Key       string `gorm:"column:key"`
		Ext       string `gorm:"column:external_id"`
	}
	if err := db.WithContext(ctx).Raw(`
		SELECT rl.id, rl.released_y, s.key, r.external_id
		FROM catalog_release rl
		LEFT JOIN catalog_external_ref r ON r.entity_type = ? AND r.entity_id = rl.id
		LEFT JOIN catalog_source s ON s.id = r.source_id
		WHERE rl.work_id = ? ORDER BY rl.released_y NULLS LAST, rl.id`,
		model.EntityTypeRelease, survivor).Scan(&rels).Error; err != nil {
		return err
	}

	fmt.Printf("proposal %d: work %d was merged into %d\n", p.ID, p.SourceEntityID, p.TargetEntityID)
	fmt.Printf("survivor %d now holds %d live refs and %d releases:\n", survivor, len(refs), len(rels))
	for _, r := range refs {
		fmt.Printf("  ref      %-14s %-24s link_kind=%d\n", r.Key, r.ExternalID, r.LinkKind)
	}
	for _, r := range rels {
		year := "----"
		if r.ReleasedY != nil {
			year = fmt.Sprintf("%d", *r.ReleasedY)
		}
		fmt.Printf("  release  %-8d %s  %s:%s\n", r.ID, year, r.Key, r.Ext)
	}
	return nil
}
