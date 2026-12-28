package repository

import (
	"context"
	"fmt"
	"testing"
	"time"

	"api/internal/platform/auth/model"
	"api/internal/testsupport/dbtest"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestNameChecksIgnoreLetterCaseAndARenameLeavesTheClashSet(t *testing.T) {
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
	if err := db.AutoMigrate(&model.User{}); err != nil {
		dbtest.Skipf(t, "migrate: %v", err)
	}
	repo := NewUserRepository(db)
	ctx := context.Background()

	tag := time.Now().UnixNano() % 1e8
	u := &model.User{Name: fmt.Sprintf("Kun%08d", tag), Email: fmt.Sprintf("nc%d@test.local", tag), NameCaseClash: true}
	if err := repo.Create(ctx, u); err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() { db.Unscoped().Delete(&model.User{}, u.ID) })

	if exists, err := repo.ExistsByName(ctx, fmt.Sprintf("KUN%08d", tag)); err != nil || !exists {
		t.Fatalf("ExistsByName(upper-case variant) = %v, %v; want true", exists, err)
	}
	if exists, err := repo.ExistsByNameExcluding(ctx, fmt.Sprintf("kun%08d", tag), "00000000-0000-0000-0000-000000000000"); err != nil || !exists {
		t.Fatalf("ExistsByNameExcluding(lower-case variant, someone else) = %v, %v; want true", exists, err)
	}
	if exists, err := repo.ExistsByNameExcluding(ctx, fmt.Sprintf("kun%08d", tag), u.UUID); err != nil || exists {
		t.Fatalf("ExistsByNameExcluding(own name, self) = %v, %v; want false", exists, err)
	}

	stored := func() *model.User {
		got, err := repo.FindByID(ctx, u.ID)
		if err != nil {
			t.Fatalf("reload: %v", err)
		}
		return got
	}
	if err := repo.UpdateProfile(ctx, u.UUID, map[string]any{"bio": "hi"}); err != nil {
		t.Fatalf("update bio: %v", err)
	}
	if !stored().NameCaseClash {
		t.Fatal("an edit that kept the name cleared name_case_clash")
	}
	if err := repo.UpdateProfile(ctx, u.UUID, map[string]any{"name": fmt.Sprintf("Kun%08d_1", tag)}); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if stored().NameCaseClash {
		t.Fatal("a rename left name_case_clash set, so the new name is outside the unique index")
	}
}
