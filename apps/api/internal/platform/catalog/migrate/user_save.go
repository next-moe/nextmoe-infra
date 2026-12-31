package migrate

import (
	"fmt"

	"gorm.io/gorm"
)

// Cloud saves (2026-12-31). catalog_user_save and catalog_user_save_garbage are
// new and start empty, so there are no existing rows to convert. What AutoMigrate
// cannot express is added here:
//
//   - one head per player and work, as a partial unique index;
//   - the work FK, with the CASCADE every per-user table has;
//   - a delete trigger that queues the version's artifact. The bytes live in
//     another service, and rows leave this table by request, by pruning, by
//     account purge, by the FK's cascade and by hand; the trigger is the one
//     place all of those pass through.
func userSaves(db *gorm.DB) error {
	if err := db.Exec(`CREATE UNIQUE INDEX IF NOT EXISTS uq_catalog_user_save_head
		ON catalog_user_save (actor_uid, work_id) WHERE is_head`).Error; err != nil {
		return fmt.Errorf("create uq_catalog_user_save_head: %w", err)
	}
	for _, c := range []struct{ name, body string }{
		{"fk_catalog_user_save_work", "FOREIGN KEY (work_id) REFERENCES catalog_work(id) ON DELETE CASCADE"},
		{"chk_catalog_user_save_status", "CHECK (status IN (0, 1))"},
		{"chk_catalog_user_save_state", "CHECK (NOT (is_head AND unsettled) AND (status = 1 OR NOT (is_head OR unsettled)))"},
	} {
		exists, err := constraintExists(db, "catalog_user_save", c.name)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		if err := db.Exec(`ALTER TABLE catalog_user_save ADD CONSTRAINT ` + c.name + ` ` + c.body).Error; err != nil {
			return fmt.Errorf("add %s: %w", c.name, err)
		}
	}
	if err := db.Exec(`CREATE OR REPLACE FUNCTION catalog_user_save_queue_garbage() RETURNS trigger
		LANGUAGE plpgsql AS $$
		BEGIN
			INSERT INTO catalog_user_save_garbage (artifact_uuid) VALUES (OLD.artifact_uuid)
			ON CONFLICT (artifact_uuid) DO NOTHING;
			RETURN NULL;
		END $$`).Error; err != nil {
		return fmt.Errorf("create catalog_user_save_queue_garbage(): %w", err)
	}
	if err := db.Exec(`CREATE OR REPLACE TRIGGER trg_catalog_user_save_garbage
		AFTER DELETE ON catalog_user_save
		FOR EACH ROW EXECUTE FUNCTION catalog_user_save_queue_garbage()`).Error; err != nil {
		return fmt.Errorf("create trg_catalog_user_save_garbage: %w", err)
	}
	return nil
}
