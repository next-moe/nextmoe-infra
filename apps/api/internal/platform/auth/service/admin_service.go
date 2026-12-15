package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"api/internal/platform/auth/about"
	"api/internal/platform/auth/dto"
	"api/internal/platform/auth/model"
	"api/internal/platform/auth/repository"
	sitePerm "api/internal/platform/site/perm"
	siterepo "api/internal/platform/site/repository"
	"api/pkg/errors"
	"api/pkg/imageclient"
)

// ren is granted in the DB only (11-roles) and carries no "admin" role row, so a
// role-name check leaves the one account above admin unprotected from admins.
// Ask the permission bundle instead.
func adminProtected(u *model.User) bool {
	return sitePerm.Resolver.Can(u.RoleNames(), sitePerm.AdminAccess)
}

func utcStamp(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format("2006-01-02T15:04:05Z")
}

func piiOrRedacted(canSeePII bool, value string) string {
	if canSeePII {
		return value
	}
	return ""
}

func origEmailForAdmin(canSeePII bool, v *string) string {
	if canSeePII && v != nil {
		return *v
	}
	return ""
}

type AdminService struct {
	userRepo     *repository.UserRepository
	sessionRepo  *repository.SessionRepository
	siteRoleRepo *repository.UserSiteRoleRepository
	siteRepo     *siterepo.SiteRepository
	imgClient    *imageclient.Client
	cdnBase      string
	activityRepo *repository.ActivityRepository
}

func NewAdminService(
	userRepo *repository.UserRepository,
	sessionRepo *repository.SessionRepository,
	siteRoleRepo *repository.UserSiteRoleRepository,
	siteRepo *siterepo.SiteRepository,
	imgClient *imageclient.Client,
	cdnBase string,
) *AdminService {
	return &AdminService{
		userRepo:     userRepo,
		sessionRepo:  sessionRepo,
		siteRoleRepo: siteRoleRepo,
		siteRepo:     siteRepo,
		imgClient:    imgClient,
		cdnBase:      cdnBase,
	}
}

func (s *AdminService) WithActivity(r *repository.ActivityRepository) *AdminService {
	s.activityRepo = r
	return s
}

func (s *AdminService) ListUsers(ctx context.Context, req *dto.UserListRequest, canSeePII bool) (*dto.UserListResponse, error) {
	if req.Page < 1 {
		req.Page = 1
	}
	if req.Limit < 1 || req.Limit > 100 {
		req.Limit = 20
	}

	users, total, err := s.userRepo.FindAllPaginated(ctx, req.Page, req.Limit, req.Search, req.Status, req.Role, req.SortBy, req.SortDesc)
	if err != nil {
		return nil, err
	}

	userResponses := make([]dto.UserResponse, len(users))
	for i, user := range users {
		userResponses[i] = dto.UserResponse{
			ID:              user.ID,
			UUID:            user.UUID,
			Name:            user.Name,
			Email:           piiOrRedacted(canSeePII, user.Email),
			Avatar:          user.AvatarURL(s.cdnBase),
			AvatarImageHash: user.AvatarImageHash,
			Bio:             user.Bio,
			About:           user.About,
			Moemoepoint:     user.Moemoepoint,
			Status:          user.Status,
			IsAnonymized:    user.IsAnonymized(),
			OriginalEmail:   origEmailForAdmin(canSeePII, user.OriginalEmail),
			Roles:           user.RoleNames(),
			CreatedAt:       user.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
			LastLoginAt:     utcStamp(user.LastLoginAt),
			LastActiveAt:    utcStamp(user.LastActiveAt),
		}
	}

	totalPages := int(total) / req.Limit
	if int(total)%req.Limit > 0 {
		totalPages++
	}

	return &dto.UserListResponse{
		Users:      userResponses,
		Total:      total,
		Page:       req.Page,
		Limit:      req.Limit,
		TotalPages: totalPages,
	}, nil
}

func (s *AdminService) GetUser(ctx context.Context, uuid string, canSeePII bool) (*dto.UserDetailResponse, error) {
	user, err := s.userRepo.FindByUUIDWithRoles(ctx, uuid)
	if err != nil {
		return nil, errors.NewWithCode(errors.ErrAuthUserNotFound)
	}

	sessionCount, _ := s.sessionRepo.CountByUserID(ctx, user.ID)

	siteRoles, _ := s.listSiteRoles(ctx, user.ID)

	return &dto.UserDetailResponse{
		UserResponse: dto.UserResponse{
			ID:              user.ID,
			UUID:            user.UUID,
			Name:            user.Name,
			Email:           piiOrRedacted(canSeePII, user.Email),
			Avatar:          user.AvatarURL(s.cdnBase),
			AvatarImageHash: user.AvatarImageHash,
			Bio:             user.Bio,
			About:           user.About,
			Moemoepoint:     user.Moemoepoint,
			Status:          user.Status,
			IsAnonymized:    user.IsAnonymized(),
			OriginalEmail:   origEmailForAdmin(canSeePII, user.OriginalEmail),
			Roles:           user.RoleNames(),
			CreatedAt:       user.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
			LastLoginAt:     utcStamp(user.LastLoginAt),
			LastActiveAt:    utcStamp(user.LastActiveAt),
		},
		IP:           piiOrRedacted(canSeePII, user.IP),
		SessionCount: int(sessionCount),
		SiteRoles:    siteRoles,
	}, nil
}

func (s *AdminService) AssignRole(ctx context.Context, uuid, role string) ([]string, error) {
	user, err := s.userRepo.FindByUUID(ctx, uuid)
	if err != nil {
		return nil, errors.NewWithCode(errors.ErrAuthUserNotFound)
	}
	if err := s.userRepo.AddRole(ctx, user.ID, role); err != nil {
		return nil, err
	}
	return s.userRoleNames(ctx, uuid)
}

func (s *AdminService) RevokeRole(ctx context.Context, uuid, role string) ([]string, error) {
	user, err := s.userRepo.FindByUUID(ctx, uuid)
	if err != nil {
		return nil, errors.NewWithCode(errors.ErrAuthUserNotFound)
	}
	if err := s.userRepo.RemoveRole(ctx, user.ID, role); err != nil {
		return nil, err
	}
	return s.userRoleNames(ctx, uuid)
}

func (s *AdminService) userRoleNames(ctx context.Context, uuid string) ([]string, error) {
	u, err := s.userRepo.FindByUUIDWithRoles(ctx, uuid)
	if err != nil {
		return nil, err
	}
	return u.RoleNames(), nil
}

// UserUpdateActor is what the caller of PATCH /admin/users/:uuid is allowed to
// do, resolved from their roles by the handler.
type UserUpdateActor struct {
	CanSeePII       bool
	CanManageAdmins bool
}

// authorizeUserUpdate shuts the two escalation paths this endpoint used to leave
// open: writing an email you are not allowed to read (change it to your own
// address, then "forgot password"), and editing an account that outranks you.
// The status rule is the older one and applies to everyone — banning staff goes
// through BanUser, which refuses it.
func authorizeUserUpdate(target *model.User, req *dto.UpdateUserRequest, actor UserUpdateActor) error {
	if adminProtected(target) && !actor.CanManageAdmins {
		return errors.New(errors.ErrForbidden, "无权编辑管理员账号")
	}
	if req.Email != nil && !actor.CanSeePII {
		return errors.New(errors.ErrForbidden, "无权修改邮箱（需要查看用户 PII 的权限）")
	}
	if req.Status != nil && *req.Status == 1 && !target.IsBanned() && adminProtected(target) {
		return errors.New(errors.ErrForbidden, "不能封禁管理员账号")
	}
	return nil
}

func (s *AdminService) UpdateUser(ctx context.Context, uuid string, req *dto.UpdateUserRequest, actor UserUpdateActor) (*dto.UserResponse, error) {
	user, err := s.userRepo.FindByUUIDWithRoles(ctx, uuid)
	if err != nil {
		return nil, errors.NewWithCode(errors.ErrAuthUserNotFound)
	}
	wasBanned := user.IsBanned()

	if err := authorizeUserUpdate(user, req, actor); err != nil {
		return nil, err
	}

	if req.Name != nil && *req.Name != user.Name {
		exists, _ := s.userRepo.ExistsByNameExcluding(ctx, *req.Name, uuid)
		if exists {
			return nil, errors.NewWithCode(errors.ErrAuthNameExists)
		}
		user.Name = *req.Name
		user.NameCaseClash = false
	}
	if req.Email != nil {
		email := model.NormalizeEmail(*req.Email)
		exists, _ := s.userRepo.ExistsByEmailExcluding(ctx, email, uuid)
		if exists {
			return nil, errors.NewWithCode(errors.ErrAuthEmailExists)
		}
		user.Email = email
	}
	if req.Bio != nil {
		user.Bio = *req.Bio
	}
	if req.About != nil {
		user.About, user.AboutHTML = *req.About, about.Cook(*req.About)
	}
	if req.Status != nil {
		user.Status = *req.Status
	}

	if err := s.userRepo.Update(ctx, user); err != nil {
		return nil, err
	}

	if !wasBanned && user.IsBanned() {
		if err := s.sessionRepo.DeleteByUserID(ctx, user.ID); err != nil {
			slog.Warn("update-user: revoke sessions on ban failed", "user_id", user.ID, "err", err)
		}
	}

	return &dto.UserResponse{
		UUID:            user.UUID,
		Name:            user.Name,
		Email:           piiOrRedacted(actor.CanSeePII, user.Email),
		Avatar:          user.AvatarURL(s.cdnBase),
		AvatarImageHash: user.AvatarImageHash,
		Bio:             user.Bio,
		About:           user.About,
		Moemoepoint:     user.Moemoepoint,
		Status:          user.Status,
		IsAnonymized:    user.IsAnonymized(),
		Roles:           user.RoleNames(),
		CreatedAt:       user.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}, nil
}

func (s *AdminService) BanUser(ctx context.Context, uuid string) error {
	user, err := s.userRepo.FindByUUIDWithRoles(ctx, uuid)
	if err != nil {
		return errors.NewWithCode(errors.ErrAuthUserNotFound)
	}
	if adminProtected(user) {
		return errors.NewWithCode(errors.ErrForbidden)
	}

	user.Status = 1
	if err := s.userRepo.Update(ctx, user); err != nil {
		return err
	}

	if err := s.sessionRepo.DeleteByUserID(ctx, user.ID); err != nil {
		slog.Warn("ban-user: session purge failed; user is banned, sessions linger",
			"user_id", user.ID, "err", err)
	}
	return nil
}

func (s *AdminService) UnbanUser(ctx context.Context, uuid string) error {
	user, err := s.userRepo.FindByUUID(ctx, uuid)
	if err != nil {
		return errors.NewWithCode(errors.ErrAuthUserNotFound)
	}

	if user.IsAnonymized() {
		return errors.NewWithCode(errors.ErrOperationFailed)
	}

	user.Status = 0
	return s.userRepo.Update(ctx, user)
}

func (s *AdminService) AnonymizeUser(ctx context.Context, uuid string) error {
	user, err := s.userRepo.FindByUUIDWithRoles(ctx, uuid)
	if err != nil {
		return errors.NewWithCode(errors.ErrAuthUserNotFound)
	}
	if adminProtected(user) {
		return errors.NewWithCode(errors.ErrForbidden)
	}
	if user.IsAnonymized() {
		return nil
	}

	var oldAvatarHash string
	if user.AvatarImageHash != nil {
		oldAvatarHash = *user.AvatarImageHash
	}

	origEmail := user.Email
	user.OriginalEmail = &origEmail

	user.Name = fmt.Sprintf("已注销#%d", user.ID)
	user.Email = fmt.Sprintf("deleted-%d@anonymized.invalid", user.ID)
	user.Password = nil
	user.KungalPassword = nil
	user.MoyuPassword = nil
	user.AvatarImageHash = nil
	user.Bio = ""
	user.About, user.AboutHTML = "", ""
	user.IP = ""
	user.Status = 1
	now := time.Now()
	user.AnonymizedAt = &now

	if err := s.userRepo.Update(ctx, user); err != nil {
		return err
	}

	if oldAvatarHash != "" {
		s.releaseAvatar(ctx, user.ID, oldAvatarHash)
	}

	if err := s.sessionRepo.DeleteByUserID(ctx, user.ID); err != nil {
		slog.Warn("anonymize: session purge failed; user is anonymized, sessions linger",
			"user_id", user.ID, "err", err)
	}
	return nil
}

func (s *AdminService) releaseAvatar(ctx context.Context, userID uint, hash string) {
	if s.imgClient == nil {
		return
	}
	others, err := s.userRepo.CountByAvatarHash(ctx, hash, userID)
	switch {
	case err != nil:
		slog.Warn("anonymize: avatar ref-count failed; skipping GC", "user_id", userID, "err", err)
	case others > 0:
		slog.Info("anonymize: avatar hash shared, leaving binary", "user_id", userID, "shared_by", others)
	default:
		if err := s.imgClient.Delete(ctx, hash); err != nil {
			slog.Warn("anonymize: avatar GC failed (reference already cleared)", "user_id", userID, "err", err)
		}
	}
}

func (s *AdminService) DeleteUserSessions(ctx context.Context, uuid string) error {
	user, err := s.userRepo.FindByUUIDWithRoles(ctx, uuid)
	if err != nil {
		return errors.NewWithCode(errors.ErrAuthUserNotFound)
	}
	if adminProtected(user) {
		return errors.NewWithCode(errors.ErrForbidden)
	}

	return s.sessionRepo.DeleteByUserID(ctx, user.ID)
}
