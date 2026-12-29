package devapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"api/internal/platform/settings/keys"
	siteModel "api/internal/platform/site/model"
	"api/pkg/secretbox"

	"gorm.io/gorm"
)

const (
	ScopeOGRegistry = "og:registry"

	MaxOGKeysPerApp = 5
	maxOGBrandLen   = 24

	ogKeyIDPrefix     = "ogk_"
	ogKeyIDRandomLen  = 12
	ogKeySecretLen    = 32
	ogTrustedMultiple = 10
)

var (
	ErrOGKeyLimitReached = errors.New("devapi: share-card key limit reached")
	ErrOGBrandInvalid    = errors.New("devapi: share-card brand must be 1-24 printable characters")
	ErrOGBrandReserved   = errors.New("devapi: share-card brand claims to be a NextMoe site")
	ErrAppNotEnabled     = errors.New("devapi: application is not enabled")
)

// Our own sites' names, on top of reservedNameFragments: the brand is printed
// on an image served from og.nextmoe.dev.
var reservedOGBrandFragments = []string{"鲲galgame", "letmoe", "一起萌", "soft.moe", "软萌"}

// OGKey signs share-card URLs for nextmoe-og. The signature is an HMAC, so the
// renderer needs the secret itself and a hash would not do; it is sealed with
// KUN_CONFIG_KEK.
type OGKey struct {
	ID              uint      `gorm:"primaryKey"`
	KeyID           string    `gorm:"size:24;not null;uniqueIndex"`
	ClientID        string    `gorm:"size:50;not null;index"`
	Brand           string    `gorm:"size:24;not null"`
	Cipher          []byte    `gorm:"type:bytea;not null"`
	CreatedByUserID uint      `gorm:"not null"`
	CreatedAt       time.Time `gorm:"not null"`
}

func (OGKey) TableName() string { return "developer_og_keys" }

func generateOGKey() (keyID, plaintext string, err error) {
	id, err := randomBase62(ogKeyIDRandomLen)
	if err != nil {
		return "", "", err
	}
	secret, err := randomBase62(ogKeySecretLen)
	if err != nil {
		return "", "", err
	}
	keyID = ogKeyIDPrefix + id
	return keyID, keyID + "." + secret, nil
}

func normalizeOGBrand(raw string) (string, error) {
	brand := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(brand); n == 0 || n > maxOGBrandLen {
		return "", ErrOGBrandInvalid
	}
	if strings.ContainsFunc(brand, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return "", ErrOGBrandInvalid
	}
	return brand, nil
}

func ogBrandReserved(brand string) bool {
	folded := strings.ToLower(strings.ReplaceAll(brand, " ", ""))
	return validateAppName(brand) != nil ||
		slices.ContainsFunc(reservedOGBrandFragments, func(frag string) bool {
			return strings.Contains(folded, frag)
		})
}

// Zero means no limit. Only a card that has to be drawn counts; one served from
// the renderer's cache does not.
func ogRenderLimits(tier string) (perMinute, perDay int64) {
	if tier == TierInternal {
		return 0, 0
	}
	perMinute, perDay = keys.DeveloperOGRendersPerMinute.Get(), keys.DeveloperOGRendersPerDay.Get()
	if tier == TierTrusted {
		return perMinute * ogTrustedMultiple, perDay * ogTrustedMultiple
	}
	return perMinute, perDay
}

func (r *Repository) CreateOGKey(ctx context.Context, key *OGKey) error {
	return r.db.WithContext(ctx).Create(key).Error
}

func (r *Repository) ListOGKeys(ctx context.Context, clientID string) ([]OGKey, error) {
	var out []OGKey
	err := r.db.WithContext(ctx).Where("client_id = ?", clientID).Order("id DESC").Find(&out).Error
	return out, err
}

func (r *Repository) DeleteOGKey(ctx context.Context, clientID, keyID string) (bool, error) {
	res := r.db.WithContext(ctx).Where("client_id = ? AND key_id = ?", clientID, keyID).Delete(&OGKey{})
	return res.RowsAffected > 0, res.Error
}

func (r *Repository) DeleteOGKeysByClient(ctx context.Context, clientID string) error {
	return r.db.WithContext(ctx).Where("client_id = ?", clientID).Delete(&OGKey{}).Error
}

type liveOGKey struct {
	KeyID    string
	ClientID string
	Brand    string
	Cipher   []byte
	DevTier  string
}

func (r *Repository) ListLiveOGKeys(ctx context.Context) ([]liveOGKey, error) {
	var out []liveOGKey
	err := r.db.WithContext(ctx).
		Table("developer_og_keys AS k").
		Select("k.key_id, k.client_id, k.brand, k.cipher, c.dev_tier").
		Joins("JOIN oauth_clients AS c ON c.id = k.client_id").
		Where("c.dev_enabled AND c.dev_archived_at IS NULL").
		Order("k.id").
		Scan(&out).Error
	return out, err
}

type OGKeyService struct {
	repo *Repository
	kek  func() []byte
}

func NewOGKeyService(repo *Repository, kek func() []byte) *OGKeyService {
	return &OGKeyService{repo: repo, kek: kek}
}

func (s *OGKeyService) MintOwned(ctx context.Context, ownerUserID uint, clientID, brand string) (*OGKey, string, error) {
	app, err := s.repo.GetAppByOwner(ctx, clientID, ownerUserID)
	if err != nil {
		return nil, "", err
	}
	mode, err := s.repo.PolicyMode(ctx, CapabilityOGKeyMint)
	if err != nil {
		return nil, "", err
	}
	if mode == PolicyDisabled {
		return nil, "", ErrCapabilityDisabled
	}
	if appAwaitsReview(app.DevReviewStatus) {
		return nil, "", ErrAppNotApproved
	}
	if ogBrandReserved(brand) {
		return nil, "", ErrOGBrandReserved
	}
	return s.mint(ctx, app, brand, ownerUserID)
}

func (s *OGKeyService) Mint(ctx context.Context, clientID, brand string, byUserID uint) (*OGKey, string, error) {
	app, err := s.repo.GetApp(ctx, clientID)
	if err != nil {
		return nil, "", err
	}
	return s.mint(ctx, app, brand, byUserID)
}

func (s *OGKeyService) mint(ctx context.Context, app *siteModel.OAuthClient, rawBrand string, byUserID uint) (*OGKey, string, error) {
	brand, err := normalizeOGBrand(rawBrand)
	if err != nil {
		return nil, "", err
	}
	if !app.DevEnabled || app.DevArchivedAt != nil {
		return nil, "", ErrAppNotEnabled
	}
	held, err := s.repo.ListOGKeys(ctx, app.ID)
	if err != nil {
		return nil, "", err
	}
	if len(held) >= MaxOGKeysPerApp {
		return nil, "", ErrOGKeyLimitReached
	}
	keyID, plaintext, err := generateOGKey()
	if err != nil {
		return nil, "", err
	}
	sealed, err := secretbox.Seal(s.kek(), plaintext)
	if err != nil {
		return nil, "", err
	}
	key := &OGKey{
		KeyID:           keyID,
		ClientID:        app.ID,
		Brand:           brand,
		Cipher:          sealed,
		CreatedByUserID: byUserID,
		CreatedAt:       time.Now().UTC(),
	}
	if err := s.repo.CreateOGKey(ctx, key); err != nil {
		return nil, "", err
	}
	slog.Info("devapi share-card key minted", "client_id", app.ID, "key_id", keyID, "by", byUserID)
	return key, plaintext, nil
}

func (s *OGKeyService) ListOwned(ctx context.Context, ownerUserID uint, clientID string) ([]OGKey, error) {
	if _, err := s.repo.GetAppByOwner(ctx, clientID, ownerUserID); err != nil {
		return nil, err
	}
	return s.repo.ListOGKeys(ctx, clientID)
}

func (s *OGKeyService) List(ctx context.Context, clientID string) ([]OGKey, error) {
	return s.repo.ListOGKeys(ctx, clientID)
}

// DeleteOwned is not gated by the og_key.mint policy: like revoking an API key,
// it is how an owner stops a leaked one.
func (s *OGKeyService) DeleteOwned(ctx context.Context, ownerUserID uint, clientID, keyID string) error {
	if _, err := s.repo.GetAppByOwner(ctx, clientID, ownerUserID); err != nil {
		return err
	}
	return s.Delete(ctx, clientID, keyID, ownerUserID)
}

func (s *OGKeyService) Delete(ctx context.Context, clientID, keyID string, byUserID uint) error {
	found, err := s.repo.DeleteOGKey(ctx, clientID, keyID)
	if err != nil {
		return err
	}
	if !found {
		return gorm.ErrRecordNotFound
	}
	slog.Info("devapi share-card key deleted", "client_id", clientID, "key_id", keyID, "by", byUserID)
	return nil
}

type OGRegistryKey struct {
	ID               string `json:"id"`
	Secret           string `json:"secret"`
	ClientID         string `json:"client_id"`
	Brand            string `json:"brand"`
	RendersPerMinute int64  `json:"renders_per_minute"`
	RendersPerDay    int64  `json:"renders_per_day"`
}

type OGRegistry struct {
	ETag string          `json:"etag"`
	Keys []OGRegistryKey `json:"keys"`
}

// Registry answers nil when ifNoneMatch still names the current list, before
// any secret is opened.
func (s *OGKeyService) Registry(ctx context.Context, ifNoneMatch string) (*OGRegistry, string, error) {
	kek := s.kek()
	if len(kek) == 0 {
		return nil, "", secretbox.ErrNoKey
	}
	rows, err := s.repo.ListLiveOGKeys(ctx)
	if err != nil {
		return nil, "", err
	}
	etag, err := ogRegistryETag(rows)
	if err != nil {
		return nil, "", err
	}
	if ifNoneMatch == etag {
		return nil, etag, nil
	}
	out := &OGRegistry{ETag: etag, Keys: make([]OGRegistryKey, 0, len(rows))}
	for _, row := range rows {
		secret, err := secretbox.Open(kek, row.Cipher)
		if err != nil {
			slog.Error("devapi share-card key cannot be opened", "key_id", row.KeyID, "err", err)
			continue
		}
		perMinute, perDay := ogRenderLimits(row.DevTier)
		out.Keys = append(out.Keys, OGRegistryKey{
			ID:               row.KeyID,
			Secret:           secret,
			ClientID:         row.ClientID,
			Brand:            row.Brand,
			RendersPerMinute: perMinute,
			RendersPerDay:    perDay,
		})
	}
	return out, etag, nil
}

func ogRegistryETag(rows []liveOGKey) (string, error) {
	freeMinute, freeDay := ogRenderLimits(TierFree)
	raw, err := json.Marshal(struct {
		Rows              []liveOGKey
		PerMinute, PerDay int64
	}{rows, freeMinute, freeDay})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return `"` + hex.EncodeToString(sum[:16]) + `"`, nil
}
