package main

import (
	"fmt"
	"testing"
	"time"

	authModel "api/internal/platform/auth/model"
	"api/internal/testsupport/dbtest"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestUsersNameCaseUniqueFlagsExistingClashesAndRefusesNewOnes(t *testing.T) {
	dsn, ok := dbtest.DSN()
	if !ok {
		dbtest.Skip(t)
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		dbtest.Skipf(t, "open database: %v", err)
	}
	if err := db.Exec(`CREATE EXTENSION IF NOT EXISTS pgcrypto`).Error; err != nil {
		dbtest.Skipf(t, "pgcrypto: %v", err)
	}
	if err := db.AutoMigrate(&authModel.User{}); err != nil {
		dbtest.Skipf(t, "migrate users: %v", err)
	}
	if err := db.Exec(`DROP INDEX IF EXISTS uq_users_name_lower`).Error; err != nil {
		t.Fatalf("reset: %v", err)
	}

	tag := time.Now().UnixNano() % 1e8
	seed := func(name string) *authModel.User {
		t.Helper()
		u := &authModel.User{Name: name, Email: fmt.Sprintf("%s@example.test", name)}
		if err := db.Create(u).Error; err != nil {
			t.Fatalf("seed %s: %v", name, err)
		}
		t.Cleanup(func() { db.Unscoped().Delete(&authModel.User{}, u.ID) })
		return u
	}
	first := seed(fmt.Sprintf("GGG%08d", tag))
	second := seed(fmt.Sprintf("ggg%08d", tag))
	third := seed(fmt.Sprintf("Ggg%08d", tag))
	solo := seed(fmt.Sprintf("solo%08d", tag))

	if err := ensureUsersNameCaseUnique(db); err != nil {
		t.Fatalf("first run: %v", err)
	}
	flagged := func(u *authModel.User) bool {
		var v bool
		if err := db.Raw(`SELECT name_case_clash FROM users WHERE id = ?`, u.ID).Scan(&v).Error; err != nil {
			t.Fatalf("read flag of %s: %v", u.Name, err)
		}
		return v
	}
	if flagged(first) || flagged(solo) {
		t.Fatal("the oldest account of a group, or an account with no clash, was flagged")
	}
	if !flagged(second) || !flagged(third) {
		t.Fatal("a younger case variant was left in the unique index")
	}

	if err := ensureUsersNameCaseUnique(db); err != nil {
		t.Fatalf("second run must be a no-op: %v", err)
	}

	late := &authModel.User{Name: fmt.Sprintf("gGG%08d", tag), Email: fmt.Sprintf("late%d@example.test", tag)}
	if err := db.Create(late).Error; err == nil {
		db.Unscoped().Delete(&authModel.User{}, late.ID)
		t.Fatal("a new case variant of a taken name was inserted")
	}
	variant := &authModel.User{Name: fmt.Sprintf("SOLO%08d", tag), Email: fmt.Sprintf("solo2%d@example.test", tag)}
	if err := db.Create(variant).Error; err == nil {
		db.Unscoped().Delete(&authModel.User{}, variant.ID)
		t.Fatal("a case variant of an unclashed name was inserted")
	}
}
