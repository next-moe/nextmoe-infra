package model

import (
	"strings"
	"time"

	siteModel "api/internal/platform/site/model"
	"api/pkg/imageclient"

	"gorm.io/gorm"
)

func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

type User struct {
	ID             uint    `gorm:"primaryKey" json:"id"`
	UUID           string  `gorm:"type:uuid;uniqueIndex;default:gen_random_uuid()" json:"uuid"`
	Name           string  `gorm:"size:17;uniqueIndex;not null" json:"name"`
	Email          string  `gorm:"size:255;uniqueIndex;not null" json:"email"`
	Password       *string `gorm:"size:255" json:"-"`
	KungalPassword *string `gorm:"size:255" json:"-"`
	MoyuPassword   *string `gorm:"size:255" json:"-"`

	// Left out of uq_users_name_lower (cmd/migrate): set on accounts whose name
	// already matched an older one up to letter case when that index was built.
	// Every rename must clear it, or the new name is not held unique.
	NameCaseClash bool `gorm:"not null;default:false" json:"-"`

	AvatarImageHash *string `gorm:"size:64;index" json:"avatar_image_hash,omitempty"`

	Bio         string `gorm:"size:107;default:''" json:"bio"`
	About       string `gorm:"size:500;not null;default:''" json:"about"`
	AboutHTML   string `gorm:"column:about_html;type:text;not null;default:''" json:"about_html"`
	Moemoepoint int    `gorm:"default:0" json:"moemoepoint"`
	Status      int    `gorm:"default:0" json:"status"`

	AdultConfirmedAt *time.Time `gorm:"index" json:"adult_confirmed_at,omitempty"`
	NSFWDisplay      string     `gorm:"column:nsfw_display;size:8;not null;default:'show'" json:"nsfw_display"`

	AnonymizedAt  *time.Time `gorm:"index" json:"anonymized_at,omitempty"`
	OriginalEmail *string    `gorm:"size:255" json:"-"`

	DeletionRequestedAt *time.Time     `json:"-"`
	DeletionDueAt       *time.Time     `gorm:"index" json:"-"`
	IP                  string         `gorm:"size:45;default:''" json:"-"`
	LastLoginAt         *time.Time     `gorm:"index" json:"-"`
	LastActiveAt        *time.Time     `gorm:"index" json:"-"`
	CreatedAt           time.Time      `json:"created_at"`
	UpdatedAt           time.Time      `json:"updated_at"`
	DeletedAt           gorm.DeletedAt `gorm:"index" json:"-"`

	SiteData      []UserSiteData   `gorm:"foreignKey:UserID" json:"site_data,omitempty"`
	Sessions      []Session        `gorm:"foreignKey:UserID" json:"-"`
	OAuthAccounts []OAuthAccount   `gorm:"foreignKey:UserID" json:"oauth_accounts,omitempty"`
	Followers     []UserFollow     `gorm:"foreignKey:FollowingID" json:"-"`
	Following     []UserFollow     `gorm:"foreignKey:FollowerID" json:"-"`
	Roles         []siteModel.Role `gorm:"many2many:user_roles;" json:"roles,omitempty"`
}

func (u *User) RoleNames() []string {
	names := make([]string, len(u.Roles))
	for i, r := range u.Roles {
		names[i] = r.Name
	}
	return names
}

func (u *User) AvatarURL(cdnBase string) string {
	if u.AvatarImageHash == nil {
		return ""
	}
	return imageclient.MainURL(cdnBase, *u.AvatarImageHash, "webp")
}

func (User) TableName() string {
	return "users"
}

// BeforeCreate stamps adult_confirmed_at on every account, which is what the
// 2026-09-23 decision to retire the age attestation means in the schema: the
// column stays, and it is never null. Losing this hook would not break any
// request — it would silently pin every account created afterwards to 'hide',
// because the deployed downstream sites fold
// `effective = adult_confirmed ? nsfw_display : 'hide'` and that contract was
// kept verbatim so they would not have to redeploy. The tests that would catch
// it are elsewhere: repository.TestCreateMakesEveryAccountAdult covers the one
// INSERT statement both production paths reach, and
// TestComplete_federatedFirstLoginIsAdultByConstruction covers the far one.
func (u *User) BeforeCreate(tx *gorm.DB) error {
	if u.AdultConfirmedAt == nil {
		now := time.Now()
		u.AdultConfirmedAt = &now
	}
	return nil
}

func (u *User) IsPasswordSet() bool {
	return u.Password != nil && *u.Password != ""
}

func (u *User) HasLegacyPassword() bool {
	return (u.KungalPassword != nil && *u.KungalPassword != "") ||
		(u.MoyuPassword != nil && *u.MoyuPassword != "")
}

func (u *User) IsBanned() bool {
	return u.Status == 1
}

func (u *User) IsAnonymized() bool {
	return u.AnonymizedAt != nil
}
