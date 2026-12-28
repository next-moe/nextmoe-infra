package repository

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"api/internal/platform/auth/model"
	"api/internal/platform/permissions"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ordinaryUserSQL = "NOT EXISTS (SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = users.id AND r.name <> '" + permissions.RoleUser + "')"

var userSortColumns = map[string]string{
	"created_at":     "created_at",
	"name":           "name",
	"email":          "email",
	"moemoepoint":    "moemoepoint",
	"last_login_at":  "last_login_at",
	"last_active_at": "last_active_at",
}

type UserRepository struct {
	db *gorm.DB
}

func NewUserRepository(db *gorm.DB) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) FindByID(ctx context.Context, id uint) (*model.User, error) {
	var user model.User
	if err := r.db.WithContext(ctx).First(&user, id).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *UserRepository) FindByUUID(ctx context.Context, uuid string) (*model.User, error) {
	var user model.User
	if err := r.db.WithContext(ctx).Where("uuid = ?", uuid).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *UserRepository) FindByUUIDWithRoles(ctx context.Context, uuid string) (*model.User, error) {
	var user model.User
	if err := r.db.WithContext(ctx).Preload("Roles").Where("uuid = ?", uuid).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *UserRepository) AddRole(ctx context.Context, userID uint, roleName string) error {
	return r.db.WithContext(ctx).Exec(
		`INSERT INTO user_roles (user_id, role_id)
		 SELECT ?, id FROM roles WHERE name = ?
		 ON CONFLICT DO NOTHING`, userID, roleName).Error
}

func (r *UserRepository) RemoveRole(ctx context.Context, userID uint, roleName string) error {
	return r.db.WithContext(ctx).Exec(
		`DELETE FROM user_roles
		 WHERE user_id = ? AND role_id = (SELECT id FROM roles WHERE name = ?)`,
		userID, roleName).Error
}

func (r *UserRepository) FindByIDWithRoles(ctx context.Context, id uint) (*model.User, error) {
	var user model.User
	if err := r.db.WithContext(ctx).Preload("Roles").First(&user, id).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *UserRepository) SearchByName(ctx context.Context, query string, limit int) ([]model.User, error) {
	escaped := escapeLikePattern(query)
	prefix := escaped + "%"
	match := "%" + escaped + "%"
	// pg_trgm draws no trigram from an unanchored pattern under three
	// characters, so name ILIKE '%梦魔%' read every user: 8,300 such scans on
	// 2026-12-09, ~270ms each at the evening peak. Anchored, it is an index hit.
	if utf8.RuneCountInString(query) < 3 {
		match = prefix
	}

	var users []model.User
	err := r.db.WithContext(ctx).
		Preload("Roles").
		Where("name ILIKE ?", match).
		Clauses(clause.OrderBy{
			Expression: clause.Expr{
				SQL: "CASE " +
					"WHEN LOWER(name) = LOWER(?) THEN 0 " +
					"WHEN name ILIKE ? THEN 1 " +
					"ELSE 2 END, name ASC",
				Vars: []any{query, prefix},
			},
		}).
		Limit(limit).
		Find(&users).Error
	if err != nil {
		return nil, err
	}
	return users, nil
}

func escapeLikePattern(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

func (r *UserRepository) FindByIDsWithRoles(ctx context.Context, ids []uint) ([]model.User, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var users []model.User
	if err := r.db.WithContext(ctx).
		Preload("Roles").
		Where("id IN ?", ids).
		Find(&users).Error; err != nil {
		return nil, err
	}
	return users, nil
}

func (r *UserRepository) FindByEmail(ctx context.Context, email string) (*model.User, error) {
	var user model.User
	if err := r.db.WithContext(ctx).Where("LOWER(email) = ?", model.NormalizeEmail(email)).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *UserRepository) FindByName(ctx context.Context, name string) (*model.User, error) {
	var user model.User
	if err := r.db.WithContext(ctx).Where("name = ?", name).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *UserRepository) Create(ctx context.Context, user *model.User) error {
	return r.db.WithContext(ctx).Create(user).Error
}

func (r *UserRepository) Update(ctx context.Context, user *model.User) error {
	return r.db.WithContext(ctx).Save(user).Error
}

func (r *UserRepository) CountByAvatarHash(ctx context.Context, hash string, excludeID uint) (int64, error) {
	var n int64
	err := r.db.WithContext(ctx).
		Model(&model.User{}).
		Where("avatar_image_hash = ? AND id <> ?", hash, excludeID).
		Count(&n).Error
	return n, err
}

func (r *UserRepository) UpdatePassword(ctx context.Context, uuid string, password string) error {
	return r.db.WithContext(ctx).Model(&model.User{}).Where("uuid = ?", uuid).Update("password", password).Error
}

func (r *UserRepository) MigrateLegacyPassword(ctx context.Context, userID uint, newPasswordHash string) error {
	return r.db.WithContext(ctx).Model(&model.User{}).Where("id = ?", userID).Updates(map[string]any{
		"password":        newPasswordHash,
		"kungal_password": nil,
		"moyu_password":   nil,
	}).Error
}

func (r *UserRepository) UpdateEmail(ctx context.Context, uuid string, email string) error {
	return r.db.WithContext(ctx).Model(&model.User{}).Where("uuid = ?", uuid).Update("email", email).Error
}

func (r *UserRepository) UpdateProfile(ctx context.Context, uuid string, fields map[string]any) error {
	return r.UpdateProfileTx(ctx, r.db, uuid, fields)
}

func (r *UserRepository) ConfirmAdult(ctx context.Context, uuid string) error {
	return r.db.WithContext(ctx).
		Model(&model.User{}).
		Where("uuid = ? AND adult_confirmed_at IS NULL", uuid).
		Update("adult_confirmed_at", time.Now()).Error
}

func (r *UserRepository) UpdateNSFWDisplay(ctx context.Context, uuid string, value string) error {
	return r.db.WithContext(ctx).
		Model(&model.User{}).
		Where("uuid = ?", uuid).
		Update("nsfw_display", value).Error
}

// Transact runs fn inside one transaction on the user store's handle, so a
// caller can make a user write atomic with another write that has to land or
// fail together with it.
func (r *UserRepository) Transact(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return r.db.WithContext(ctx).Transaction(fn)
}

// LockByUUID reads the user FOR UPDATE, so a read-decide-write sequence on one
// user cannot interleave with another.
func (r *UserRepository) LockByUUID(ctx context.Context, tx *gorm.DB, uuid string) (*model.User, error) {
	var user model.User
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("uuid = ?", uuid).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *UserRepository) UpdateProfileTx(ctx context.Context, tx *gorm.DB, uuid string, fields map[string]any) error {
	if len(fields) == 0 {
		return nil
	}
	if _, renaming := fields["name"]; renaming {
		fields["name_case_clash"] = false
	}
	return tx.WithContext(ctx).
		Model(&model.User{}).
		Where("uuid = ?", uuid).
		Updates(fields).Error
}

func (r *UserRepository) ExistsByNameExcludingTx(ctx context.Context, tx *gorm.DB, name, excludeUUID string) (bool, error) {
	var count int64
	if err := tx.WithContext(ctx).Model(&model.User{}).
		Where("lower(name) = lower(?) AND uuid != ?", name, excludeUUID).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *UserRepository) Delete(ctx context.Context, id uint) error {
	return r.db.WithContext(ctx).Delete(&model.User{}, id).Error
}

func (r *UserRepository) List(ctx context.Context, offset, limit int) ([]model.User, int64, error) {
	var users []model.User
	var total int64

	if err := r.db.WithContext(ctx).Model(&model.User{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if err := r.db.WithContext(ctx).Offset(offset).Limit(limit).Find(&users).Error; err != nil {
		return nil, 0, err
	}

	return users, total, nil
}

func (r *UserRepository) ExistsByEmail(ctx context.Context, email string) (bool, error) {
	var count int64
	if err := r.db.WithContext(ctx).Model(&model.User{}).Where("LOWER(email) = ?", model.NormalizeEmail(email)).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *UserRepository) ExistsByName(ctx context.Context, name string) (bool, error) {
	var count int64
	if err := r.db.WithContext(ctx).Model(&model.User{}).Where("lower(name) = lower(?)", name).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *UserRepository) ExistsByEmailExcluding(ctx context.Context, email, excludeUUID string) (bool, error) {
	var count int64
	if err := r.db.WithContext(ctx).Model(&model.User{}).
		Where("LOWER(email) = ? AND uuid != ?", model.NormalizeEmail(email), excludeUUID).
		Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *UserRepository) ExistsByNameExcluding(ctx context.Context, name, excludeUUID string) (bool, error) {
	return r.ExistsByNameExcludingTx(ctx, r.db, name, excludeUUID)
}

func (r *UserRepository) FindAllPaginated(
	ctx context.Context,
	page, limit int,
	search string,
	status *int,
	role string,
	sortBy string,
	sortDesc bool,
) ([]model.User, int64, error) {
	var users []model.User
	var total int64

	query := r.db.WithContext(ctx).Model(&model.User{})

	if search != "" {
		like := "%" + escapeLikePattern(search) + "%"
		query = query.Where("name ILIKE ? OR email ILIKE ?", like, like)
	}

	if status != nil {
		query = query.Where("status = ?", *status)
	}

	switch role {
	case "":
	case permissions.RoleUser:
		query = query.Where(ordinaryUserSQL)
	default:
		query = query.Where("EXISTS (SELECT 1 FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = users.id AND r.name = ?)", role)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	col, ok := userSortColumns[sortBy]
	if !ok {
		col = "created_at"
	}
	query = query.Order(clause.OrderByColumn{
		Column: clause.Column{Name: col},
		Desc:   sortDesc,
	})

	offset := (page - 1) * limit
	if err := query.Preload("Roles").Offset(offset).Limit(limit).Find(&users).Error; err != nil {
		return nil, 0, err
	}

	return users, total, nil
}
