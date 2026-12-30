// cmd/migrate — the single schema-migration entry point for every database this
// module owns.
//
//	migrate              # the platform database (cfg.Database): auth, sites, devapi…
//	migrate -drop        # …dropping every table first (DANGEROUS)
//	migrate <domain>     # one domain database — catalog | chat | community | trust | ai | news
//
// The per-domain targets used to be five near-identical cmd/migrate-* binaries
// shipped as five separate images; they are table-driven in domain.go now.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"api/internal/infrastructure/database"
	"api/pkg/config"
	"api/pkg/logger"

	// Import all models
	jobsModel "api/internal/jobs/model"
	authModel "api/internal/platform/auth/model"
	"api/internal/platform/devapi"
	"api/internal/platform/envconfig"
	ledgerModel "api/internal/platform/ledger/model"
	ledgerService "api/internal/platform/ledger/service"
	"api/internal/platform/notice"
	"api/internal/platform/permissions"
	"api/internal/platform/settings"
	shopModel "api/internal/platform/shop/model"
	siteModel "api/internal/platform/site/model"
	storeModel "api/internal/platform/store/model"

	"gorm.io/gorm"
)

func main() {
	target, args := splitTarget(os.Args[1:])

	cfg, err := config.LoadService("migrate")
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	logger.Init(cfg.Server.Env)

	if target != "" {
		if err := runDomain(target, cfg); err != nil {
			slog.Error("migration failed", "target", target, "error", err)
			os.Exit(1)
		}
		return
	}

	runPlatform(cfg, args)
}

// splitTarget takes the optional domain subcommand off the front of the
// arguments. It has to happen before any flag parsing: flag.Parse stops at the
// first non-flag argument, so `migrate catalog -drop` would parse no flags at
// all and silently ignore -drop.
func splitTarget(args []string) (string, []string) {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		return args[0], args[1:]
	}
	return "", args
}

func runPlatform(cfg *config.Config, args []string) {
	fs := flag.NewFlagSet("migrate", flag.ExitOnError)
	dropTables := fs.Bool("drop", false, "Drop all tables before migration (DANGEROUS)")
	if err := fs.Parse(args); err != nil {
		os.Exit(1)
	}

	// Connect to database
	db, err := database.NewPostgresDB(cfg.Database)
	if err != nil {
		slog.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	gormDB := db.DB()

	// Drop tables if requested
	if *dropTables {
		slog.Warn("Dropping all tables...")
		if err := dropAllTables(gormDB); err != nil {
			slog.Error("failed to drop tables", "error", err)
			os.Exit(1)
		}
		slog.Info("All tables dropped")
	}

	// Run migrations
	slog.Info("Running migrations...")

	// Developer-platform columns on the EXISTING oauth_clients table must be
	// added via raw SQL (NOT NULL backfilled + DROP DEFAULT) BEFORE AutoMigrate,
	// so AutoMigrate never tries to add a NOT NULL column to a populated table.
	// Idempotent. See devapi.AddOAuthClientDevColumns / 裁定 8.
	if err := devapi.AddOAuthClientDevColumns(gormDB); err != nil {
		slog.Error("failed to add developer-platform columns", "error", err)
		os.Exit(1)
	}

	// developer_api_keys.nsfw_allowed outlives the NSFW capability that owned
	// it (retired 2026-08-25) and is no longer on the model, so it needs its
	// DEFAULT back before the first key is minted without the column.
	// Idempotent. See devapi.RestoreKeyNSFWDefault.
	if err := devapi.RestoreKeyNSFWDefault(gormDB); err != nil {
		slog.Error("failed to restore the developer key nsfw_allowed default", "error", err)
		os.Exit(1)
	}

	// developer_api_usage.path (the matched route pattern) + the 4→5 column
	// rebuild of idx_usage_day, for the same reason and one more: AutoMigrate
	// never alters an index that already exists, so the widened unique key has
	// to be dropped in raw SQL here or the first two route patterns of a face
	// collide. Idempotent. See devapi.AddUsagePathColumn.
	if err := devapi.AddUsagePathColumn(gormDB); err != nil {
		slog.Error("failed to add the developer usage path column", "error", err)
		os.Exit(1)
	}

	// role_permission_overrides.effect, for the same reason: the overlay gained
	// its deny half on 2026-08-04 and the column is NOT NULL, so a table that
	// already holds (necessarily grant) rows must be backfilled in raw SQL
	// before AutoMigrate sees it. Idempotent.
	if err := permissions.AddOverrideEffectColumn(gormDB); err != nil {
		slog.Error("failed to add the permission-overlay effect column", "error", err)
		os.Exit(1)
	}

	// users.adult_confirmed_at + users.nsfw_display (2026-09-22), for the same
	// reason as the columns above: nsfw_display is NOT NULL on a populated
	// table, so the backfilling DEFAULT has to be in place before AutoMigrate
	// sees it. Idempotent. See authModel.AddUserContentPreferenceColumns for
	// what existing rows get and why the DEFAULT is kept.
	if err := authModel.AddUserContentPreferenceColumns(gormDB); err != nil {
		slog.Error("failed to add the user content preference columns", "error", err)
		os.Exit(1)
	}

	// The age attestation those columns shipped with was retired one day later
	// (2026-09-23): every account is adult by construction, the write guard and
	// the attestation UI are gone, and only adult_confirmed_at's precondition
	// role is neutralized — the column, the three nsfw_display values and the
	// downstream `adult_confirmed ? nsfw_display : 'hide'` rule all stay.
	// Production was backfilled by hand that day; this covers the accounts
	// created since and every database that never saw that pass. Idempotent.
	// See authModel.NeutralizeAgeAttestation for what each existing row got.
	if err := authModel.NeutralizeAgeAttestation(gormDB); err != nil {
		slog.Error("failed to retire the age attestation", "error", err)
		os.Exit(1)
	}

	// users.last_login_at + users.last_active_at (2026-10-31), added and
	// backfilled from live sessions in one step before AutoMigrate would add
	// them empty. Runs once: it does nothing when the columns exist. See
	// authModel.AddUserActivityColumns for what existing rows get.
	if err := authModel.AddUserActivityColumns(gormDB); err != nil {
		slog.Error("failed to add the user activity columns", "error", err)
		os.Exit(1)
	}

	// The reward-coupon tables are keyed by developer account, not application,
	// since 2026-09-19; the re-key has to happen before AutoMigrate recreates
	// store_coupon_shares with its new primary key. Idempotent. See
	// storeModel.RekeyCouponsByOwner.
	if err := storeModel.RekeyCouponsByOwner(gormDB); err != nil {
		slog.Error("failed to rekey the store coupon tables by owner", "error", err)
		os.Exit(1)
	}

	// Get all models to migrate
	models := getAllModels()

	if err := gormDB.AutoMigrate(models...); err != nil {
		slog.Error("failed to run migrations", "error", err)
		os.Exit(1)
	}

	slog.Info("Migrations completed successfully")

	// Retire the dead authz structures the permission-first migration left
	// behind (zombie permissions/role_permissions tables + user_site_data.role
	// column). Runs after AutoMigrate so it isn't undone by a recreate;
	// idempotent, so re-running migrate is a safe no-op.
	if err := dropRetiredAuthzStructures(gormDB); err != nil {
		slog.Error("failed to drop retired authz structures", "error", err)
		os.Exit(1)
	}

	// users.avatar, the pre-image_service avatar URL (2026-10-11). See
	// authModel.DropLegacyAvatarColumn for why it went in a release of its own.
	if err := authModel.DropLegacyAvatarColumn(gormDB); err != nil {
		slog.Error("failed to drop the legacy users.avatar column", "error", err)
		os.Exit(1)
	}

	// Retire the dead moderation-skeleton tables (the moderation skeleton
	// service was removed; Trust & Safety is the dedicated kun_trust DB).
	// Idempotent DROP IF EXISTS, so a re-run is a no-op.
	if err := dropRetiredModerationTables(gormDB); err != nil {
		slog.Error("failed to drop retired moderation tables", "error", err)
		os.Exit(1)
	}

	// Retire devapi_scope_applications: /v1/news stopped asking for news:read on
	// 2026-08-25, so nothing is applied for. Runs after AutoMigrate for the same
	// reason as the two drops above — the model is gone, but a stale binary that
	// still carried it would otherwise recreate the table underneath us.
	// See devapi.DropScopeApplications for what the discarded rows were.
	if err := devapi.DropScopeApplications(gormDB); err != nil {
		slog.Error("failed to drop the retired devapi scope applications table", "error", err)
		os.Exit(1)
	}

	// At most one PENDING creator application per user (GORM can't express a
	// partial unique index). Backstops the service-layer "one pending" guard.
	if err := gormDB.Exec(`
		CREATE UNIQUE INDEX IF NOT EXISTS uq_creator_app_pending
		ON creator_applications (user_id) WHERE status = 'pending'
	`).Error; err != nil {
		slog.Error("failed to create creator_applications partial unique index", "error", err)
		os.Exit(1)
	}

	// The same one-pending backstop for editor applications (2026-10-19).
	if err := gormDB.Exec(`
		CREATE UNIQUE INDEX IF NOT EXISTS uq_editor_app_pending
		ON editor_applications (user_id) WHERE status = 'pending'
	`).Error; err != nil {
		slog.Error("failed to create editor_applications partial unique index", "error", err)
		os.Exit(1)
	}

	// users.nsfw_display is a three-value enum with no Postgres enum type
	// behind it. AutoMigrate never emits a CHECK, and on a brand-new database
	// AddUserContentPreferenceColumns above found no users table to constrain,
	// so the constraint has to be (re)created here. Idempotent.
	if err := authModel.EnsureNSFWDisplayCheck(gormDB); err != nil {
		slog.Error("failed to create the nsfw_display check constraint", "error", err)
		os.Exit(1)
	}

	// Case-insensitive email lookups. Login / forgot-password / existence checks
	// query LOWER(email) (email is case-insensitive in practice); this functional
	// index keeps those lookups index-backed. NON-unique on purpose: legacy data
	// has a few case-variant duplicate emails, so a unique LOWER(email) index
	// can't be created until those are deduped.
	if err := gormDB.Exec(`
		CREATE INDEX IF NOT EXISTS idx_users_email_lower ON users (LOWER(email))
	`).Error; err != nil {
		slog.Error("failed to create users LOWER(email) index", "error", err)
		os.Exit(1)
	}

	if err := ensureUsersNameCaseUnique(gormDB); err != nil {
		slog.Error("failed to make user names unique regardless of case", "error", err)
		os.Exit(1)
	}

	if err := ensureUsersTrigramIndexes(gormDB); err != nil {
		slog.Error("failed to create the users trigram indexes", "error", err)
		os.Exit(1)
	}

	// Fill the moemoepoint ledger from moemoepoint_log and users.moemoepoint:
	// every legacy row becomes a transfer against its client's issuer (or, for
	// name_change, the oauth sink), and a user whose balance the log does not
	// explain gets an opening_balance transfer for the difference. The binary
	// this deploy replaces is still writing the log while this runs; the
	// import reads one repeatable-read snapshot, and cmd/oauth repeats it
	// before serving to carry the rows written after that snapshot.
	// Idempotent; a no-op once nothing is pending.
	if imported, err := ledgerService.ImportLegacy(context.Background(), gormDB); err != nil {
		slog.Error("failed to import the moemoepoint log into the ledger", "error", err)
		os.Exit(1)
	} else {
		slog.Info("moemoepoint ledger import", "legacy", imported.Legacy, "openings", imported.Openings)
	}

	// In-place OP domain rename + admin site insert. Must run before seed:
	// seed insert-if-missing keys on domain, so renaming first is what stops
	// a production cutover from inserting a duplicate OP row.
	if err := rebrandNextMoeSites(gormDB); err != nil {
		slog.Error("failed to rebrand NextMoe sites", "error", err)
		os.Exit(1)
	}

	// Create initial data if needed
	if err := seedInitialData(gormDB, cfg.Server.Env); err != nil {
		slog.Error("failed to seed initial data", "error", err)
		os.Exit(1)
	}

	slog.Info("Database setup completed")
}

// getAllModels returns all models to be migrated
func getAllModels() []any {
	return []any{
		// Auth models
		// 2026-09-27: users.about / about_html, the purchasable profile intro;
		// existing rows get '' and nothing is backfilled.
		&authModel.User{},
		&authModel.Session{},
		&authModel.UserActiveHour{},
		&authModel.OAuthAccount{},
		&authModel.UserFollow{},
		&authModel.UserSiteData{},
		&authModel.UserSiteRole{},
		&authModel.UserMigration{},
		&authModel.PasswordReset{},
		&authModel.AuthorizationCode{},
		&authModel.CreatorApplication{},
		// 2026-10-19: editor_applications, a new table — applying for the
		// global editor role from the editor platform; nothing to backfill.
		// Same day: sessions.sso_browser_id and authorization_codes.browser_id,
		// both '' on every existing row. Only client sessions minted after this
		// deploy link back to a browser, so a sign-in older than the deploy is
		// not extended by downstream refreshes until its owner signs in again.
		&authModel.EditorApplication{},
		&authModel.SigningKey{},

		// Per-client cloud preferences KV (2026-09-22). Brand-new table, no
		// existing rows to convert: one JSON document per (user, namespace),
		// version-stamped so an If-Match write can be rejected instead of
		// silently overwriting a concurrent one. Rows die with their user
		// (ON DELETE CASCADE), like user_site_data.
		&authModel.UserPreference{},

		// The moemoepoint ledger (2026-09-23): accounts, transfers and their
		// entries replace the single-entry moemoepoint_log, which stays in the
		// list only because ledgerService.ImportLegacy still reads it. See the
		// import call below for how the three new tables are filled.
		&ledgerModel.LegacyLog{},
		&ledgerModel.Account{},
		&ledgerModel.Transfer{},
		&ledgerModel.Entry{},

		// The moemoepoint shop (2026-09-23). Six brand-new tables, no rows to
		// convert: decoration assets, items, offers, orders, entitlements and
		// what each user wears per slot and site.
		// 2026-09-27: shop_codes, the pools behind redeem-code items, and
		// shop_offers.limit_period, whose default '' is the lifetime limit
		// every existing offer already had.
		&shopModel.Asset{},
		&shopModel.Item{},
		&shopModel.Offer{},
		&shopModel.Order{},
		&shopModel.Entitlement{},
		&shopModel.Loadout{},
		&shopModel.Code{},
		// 2026-10-11: restock alerts. shop_restock_alerts (who waits for which
		// offer, and which site inbox to tell) and platform_notices (the
		// outbox community reads into its notifications) are new tables with
		// no rows to convert.
		&shopModel.RestockAlert{},
		&notice.Notice{},

		// Site models
		&siteModel.Site{},
		// 2026-10-19: oauth_clients.union_site_roles, false on every existing
		// row — no client changes what its tokens carry until an operator (or
		// the editor-client seed) turns it on.
		&siteModel.OAuthClient{},
		&siteModel.Role{},

		// Developer platform (NextMoe open API): API keys + usage rollup + the
		// platform policy matrix (2026-08-18: one row per capability that departs
		// from the code default; no row = the default). The grant-only scope
		// applications added here on 2026-08-18 were dropped on 2026-08-25 — see
		// devapi.DropScopeApplications, called after AutoMigrate below.
		// The oauth_clients dev_* / dev_review_* columns are handled by
		// devapi.AddOAuthClientDevColumns above (raw SQL, pre-AutoMigrate).
		&devapi.DeveloperAPIKey{},
		&devapi.DeveloperAPIUsage{},
		&devapi.PolicyOverride{},
		// 2026-12-29: developer_og_keys, the keys sites sign nextmoe-og share-card
		// URLs with, sealed with KUN_CONFIG_KEK. A new table, nothing to convert.
		&devapi.OGKey{},

		// NOTE: artifact models (Artifact/Manifest) moved to the dedicated
		// kun_artifacts DB — migrated by cmd/artifact's AutoMigrate, not here.
		// See docs/artifact/02-storage-and-schema.md.

		// NOTE: the moderation skeleton (moderation_jobs / moderation_results)
		// was retired with the moderation skeleton service; the dead tables
		// are dropped by
		// dropRetiredModerationTables below. Trust & Safety lives in the
		// dedicated kun_trust DB (`migrate trust`).

		// Permission overlay + its audit trail (docs/auth/04 §7). The overlay is
		// ALLOW-ONLY on top of the compiled-in bundles: these tables can widen a
		// role's permissions but never cut below the code floor.
		&permissions.RolePermissionOverride{},
		&permissions.PermissionAuditLog{},

		// Runtime configuration overrides on top of code defaults, and their
		// audit trail (2026-09-02). Brand-new tables, no existing rows to convert.
		&settings.SettingOverride{},
		&settings.SettingAuditLog{},

		// The environment-variable store (2026-11-16, docs/deploy/18 §18.9):
		// values sealed with KUN_CONFIG_KEK that services read at startup, the
		// audit of every write, and each service's last reported startup view.
		// Brand-new tables, no existing rows to convert.
		&envconfig.ConfigSecret{},
		&envconfig.ConfigSecretAuditLog{},
		&envconfig.BootSnapshot{},

		// DLsite distribution face (/v1/store, wave 02 of the store track,
		// 2026-08-25). Four brand-new tables, no pre-existing rows to convert:
		// the two link tables map (calling site, product|campaign) → the short
		// link minted for it, store_campaigns is the coupon-campaign window
		// (rows inserted by hand — there is no admin face yet), and
		// store_link_daily_stats caches the redirector's JST-day click buckets
		// so the portal and settlement read this database instead of fanning out.
		&storeModel.PurchaseLink{},
		&storeModel.CouponLink{},
		&storeModel.Campaign{},
		&storeModel.LinkDailyStat{},

		// store_price_quotes (2026-09-01). Brand-new table, no rows to convert:
		// the catalog service's price fetch writes observed storefront quotes
		// and the /v2/store/prices face reads them.
		&storeModel.PriceQuote{},

		// DLsite reward-coupon batches (2026-09-19). Three brand-new tables:
		// a batch of coupon codes the operator pastes in, the codes themselves
		// (assigned to a developer account when the batch is published), and the
		// per-account numbers each published split was computed from — keyed by
		// application on the first deploy, re-keyed by owner the same day (see
		// RekeyCouponsByOwner above). The same wave adds
		// store_link_daily_stats.bots (NOT NULL DEFAULT 0): existing rows read
		// 0 until the next store-stats-resync re-pulls them from the
		// redirector, which has recounted its own history by then.
		&storeModel.CouponBatch{},
		&storeModel.Coupon{},
		&storeModel.CouponShare{},

		// Job registry observability
		&jobsModel.JobRun{},
	}
}

// dropAllTables drops all tables (for development only)
func dropAllTables(db *gorm.DB) error {
	models := getAllModels()
	// Reverse order to handle foreign keys
	for i := len(models) - 1; i >= 0; i-- {
		if err := db.Migrator().DropTable(models[i]); err != nil {
			// Ignore errors (table might not exist)
			slog.Debug("drop table skipped", "error", err)
		}
	}
	// Also drop the live user_roles join table (not a model, so not in the
	// loop above). The retired role_permissions join table dies with its
	// permissions model — dropRetiredAuthzStructures handles it on the normal
	// migrate path.
	if err := db.Migrator().DropTable("user_roles"); err != nil {
		slog.Debug("drop user_roles skipped", "error", err)
	}
	return nil
}

// dropRetiredAuthzStructures removes the dead structures left by the
// permission-first authorization migration (refs step 03): the zombie
// permissions / role_permissions tables (authorization is now permission-first,
// bundled in the per-domain perm packages — no permissions table) and the dead
// per-site user_site_data.role numeric column (never read by any live
// enforcement). Idempotent — each drop is guarded, so a re-run is a no-op.
func dropRetiredAuthzStructures(db *gorm.DB) error {
	m := db.Migrator()
	// Order matters: drop the join table before the main table it references.
	if m.HasTable("role_permissions") {
		if err := m.DropTable("role_permissions"); err != nil {
			return fmt.Errorf("drop role_permissions: %w", err)
		}
		slog.Info("dropped retired table role_permissions")
	}
	if m.HasTable("permissions") {
		if err := m.DropTable("permissions"); err != nil {
			return fmt.Errorf("drop permissions: %w", err)
		}
		slog.Info("dropped retired table permissions")
	}
	// The dead per-site numeric role column (pass the DB column name — the
	// struct field is gone).
	if m.HasColumn(&authModel.UserSiteData{}, "role") {
		if err := m.DropColumn(&authModel.UserSiteData{}, "role"); err != nil {
			return fmt.Errorf("drop user_site_data.role: %w", err)
		}
		slog.Info("dropped retired column user_site_data.role")
	}
	return nil
}

// dropRetiredModerationTables removes the dead moderation-skeleton tables left
// behind by the retired moderation skeleton service (the stub provider stack, doc 02
// §8 / doc 18 P0). Trust & Safety now owns its own kun_trust database
// (`migrate trust`). The two tables carried no data worth keeping (the stub
// always returned approved). Order: moderation_results references
// moderation_jobs, so drop the child first. Idempotent — guarded DROP IF
// EXISTS, so a re-run is a no-op.
func dropRetiredModerationTables(db *gorm.DB) error {
	if err := db.Exec(`DROP TABLE IF EXISTS moderation_results`).Error; err != nil {
		return fmt.Errorf("drop moderation_results: %w", err)
	}
	if err := db.Exec(`DROP TABLE IF EXISTS moderation_jobs`).Error; err != nil {
		return fmt.Errorf("drop moderation_jobs: %w", err)
	}
	return nil
}
