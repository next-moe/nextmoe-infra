package main

import (
	"fmt"

	"gorm.io/gorm"
)

// ensureUsersNameCaseUnique makes two names that differ only in letter case
// impossible. Until 2026-12-15 every existence check was name = ? and the only
// unique index was on name itself, so "GGG", "ggg" and "Ggg" became three
// accounts: 2,710 such groups on prod, growing by ~400 a month.
//
// That day every group on prod was resolved by hand before this ran: one
// account kept the name and 3,052 were renamed <name>_<n>, first the idle ones
// (no login in three months, no avatar, no bio), then those still at the
// 7-point registration gift, then all but the highest moemoepoint, who got 100
// points and a notice. A database that still holds clashes, such as a dev
// snapshot, is flagged instead: the younger accounts of a group get
// name_case_clash and stay out of uq_users_name_lower, the lowest id staying
// in so the name remains taken. The backfill runs once, while the index does
// not exist yet, under a lock that keeps a new clash from landing between the
// flagging and the build.
//
// idx_users_name_lower serves the existence checks, which must also see the
// flagged rows that the partial unique index leaves out.
func ensureUsersNameCaseUnique(db *gorm.DB) error {
	if err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_users_name_lower ON users (lower(name))`).Error; err != nil {
		return fmt.Errorf("create idx_users_name_lower: %w", err)
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var built bool
		if err := tx.Raw(`SELECT to_regclass('uq_users_name_lower') IS NOT NULL`).Scan(&built).Error; err != nil {
			return fmt.Errorf("inspect uq_users_name_lower: %w", err)
		}
		if built {
			return nil
		}
		if err := tx.Exec(`LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE`).Error; err != nil {
			return fmt.Errorf("lock users: %w", err)
		}
		if err := tx.Exec(`
			UPDATE users u SET name_case_clash = true
			 WHERE NOT u.name_case_clash
			   AND EXISTS (SELECT 1 FROM users o
			                WHERE lower(o.name) = lower(u.name) AND o.id < u.id AND NOT o.name_case_clash)`).Error; err != nil {
			return fmt.Errorf("flag case clashes: %w", err)
		}
		if err := tx.Exec(`CREATE UNIQUE INDEX uq_users_name_lower ON users (lower(name)) WHERE NOT name_case_clash`).Error; err != nil {
			return fmt.Errorf("create uq_users_name_lower: %w", err)
		}
		return nil
	})
}
