package devapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"api/internal/platform/settings"
	"api/internal/platform/settings/keys"
	siteModel "api/internal/platform/site/model"
	"api/pkg/secretbox"

	"github.com/gofiber/fiber/v3"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

var testOGKEK = []byte("0123456789abcdef0123456789abcdef")

func newOGKeys(t *testing.T) (*OGKeyService, *SelfServiceService, *AdminService, *Repository) {
	t.Helper()
	cleanupSelf(t)
	if err := testDB.Exec(`TRUNCATE developer_og_keys RESTART IDENTITY`).Error; err != nil {
		t.Fatalf("truncate share-card keys: %v", err)
	}
	self, admin, repo, _ := newSelfService(t)
	return NewOGKeyService(repo, func() []byte { return testOGKEK }), self, admin, repo
}

func registryIDs(t *testing.T, svc *OGKeyService) []string {
	t.Helper()
	reg, _, err := svc.Registry(context.Background(), "")
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	ids := make([]string, len(reg.Keys))
	for i, k := range reg.Keys {
		ids[i] = k.ID
	}
	return ids
}

func TestOGKeyMintAndRegistry(t *testing.T) {
	svc, self, admin, repo := newOGKeys(t)
	ctx := context.Background()
	const owner, other = uint(1), uint(2)
	app, err := self.CreateApp(ctx, owner, "a blog", "", nil)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	key, plaintext, err := svc.MintOwned(ctx, owner, app.ID, "  一个博客 ")
	if err != nil {
		t.Fatalf("mint: %v", err)
	}
	if id, _, ok := strings.Cut(plaintext, "."); !ok || id != key.KeyID || !strings.HasPrefix(id, "ogk_") {
		t.Errorf("key %q must start with its public id %q and a dot", plaintext, key.KeyID)
	}
	if key.Brand != "一个博客" {
		t.Errorf("brand = %q, want it trimmed", key.Brand)
	}
	if strings.Contains(string(key.Cipher), plaintext) {
		t.Error("the secret is stored in the clear")
	}

	reg, etag, err := svc.Registry(ctx, "")
	if err != nil || len(reg.Keys) != 1 {
		t.Fatalf("registry = %+v, %v; want one key", reg, err)
	}
	got := reg.Keys[0]
	if got.Secret != plaintext || got.ClientID != app.ID || got.Brand != "一个博客" {
		t.Errorf("registry row = %+v", got)
	}
	if got.RendersPerMinute != 60 || got.RendersPerDay != 10000 {
		t.Errorf("free limits = %d/%d, want 60/10000", got.RendersPerMinute, got.RendersPerDay)
	}
	if reg, _, err := svc.Registry(ctx, etag); err != nil || reg != nil {
		t.Errorf("registry with the current etag = %+v, %v; want nothing", reg, err)
	}

	for tier, want := range map[string][2]int64{TierTrusted: {600, 100000}, TierInternal: {0, 0}} {
		if _, err := admin.UpdateAppConfig(ctx, app.ID, AppConfig{DevTier: &tier}); err != nil {
			t.Fatal(err)
		}
		reg, _, err := svc.Registry(ctx, etag)
		if err != nil || reg == nil {
			t.Fatalf("%s: a tier change must change the etag (err %v)", tier, err)
		}
		if k := reg.Keys[0]; k.RendersPerMinute != want[0] || k.RendersPerDay != want[1] {
			t.Errorf("%s limits = %d/%d, want %v", tier, k.RendersPerMinute, k.RendersPerDay, want)
		}
	}
	settings.Override(t, keys.DeveloperOGRendersPerMinute, 7)
	if _, changed, _ := svc.Registry(ctx, etag); changed == etag {
		t.Error("a changed limit must change the etag")
	}

	if _, _, err := svc.MintOwned(ctx, other, app.ID, "偷来的"); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("mint on someone else's app = %v, want not found", err)
	}
	if _, err := svc.ListOwned(ctx, other, app.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("list of someone else's app = %v, want not found", err)
	}
	if err := svc.DeleteOwned(ctx, other, app.ID, key.KeyID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("delete on someone else's app = %v, want not found", err)
	}
	second, err := self.CreateApp(ctx, owner, "another", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteOwned(ctx, owner, second.ID, key.KeyID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("delete through the wrong app = %v, want not found", err)
	}
	if err := svc.DeleteOwned(ctx, owner, app.ID, key.KeyID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if left, _ := repo.ListOGKeys(ctx, app.ID); len(left) != 0 {
		t.Errorf("%d keys left after delete", len(left))
	}
}

func TestOGKeyBrandRules(t *testing.T) {
	svc, self, _, _ := newOGKeys(t)
	ctx := context.Background()
	const owner = uint(1)
	app, _ := self.CreateApp(ctx, owner, "brands", "", nil)

	for _, brand := range []string{"", "   ", strings.Repeat("长", 25), "two\nlines", "zero\u200bwidth"} {
		if _, _, err := svc.MintOwned(ctx, owner, app.ID, brand); !errors.Is(err, ErrOGBrandInvalid) {
			t.Errorf("brand %q = %v, want ErrOGBrandInvalid", brand, err)
		}
	}
	for _, brand := range []string{"NextMoe·未萌", "鲲 Galgame 论坛", "LetMoe·一起萌", "Soft.moe", "软萌", "官方站"} {
		if _, _, err := svc.MintOwned(ctx, owner, app.ID, brand); !errors.Is(err, ErrOGBrandReserved) {
			t.Errorf("brand %q = %v, want ErrOGBrandReserved", brand, err)
		}
		if _, _, err := svc.Mint(ctx, app.ID, brand, 9); err != nil && !errors.Is(err, ErrOGKeyLimitReached) {
			t.Errorf("an operator may use brand %q, got %v", brand, err)
		}
	}
	if _, _, err := svc.MintOwned(ctx, owner, app.ID, "一个博客"); !errors.Is(err, ErrOGKeyLimitReached) {
		t.Errorf("sixth key = %v, want ErrOGKeyLimitReached", err)
	}
}

func TestOGKeyFollowsTheApplication(t *testing.T) {
	svc, self, admin, repo := newOGKeys(t)
	ctx := context.Background()
	const owner = uint(1)
	app, _ := self.CreateApp(ctx, owner, "switched off", "", nil)
	kept, _ := self.CreateApp(ctx, owner, "kept", "", nil)
	if _, _, err := svc.MintOwned(ctx, owner, app.ID, "甲站"); err != nil {
		t.Fatal(err)
	}
	keptKey, _, err := svc.MintOwned(ctx, owner, kept.ID, "乙站")
	if err != nil {
		t.Fatal(err)
	}

	off, on := false, true
	if _, err := admin.UpdateAppConfig(ctx, app.ID, AppConfig{DevEnabled: &off}); err != nil {
		t.Fatal(err)
	}
	if ids := registryIDs(t, svc); len(ids) != 1 || ids[0] != keptKey.KeyID {
		t.Errorf("registry with one app off = %v, want only %s", ids, keptKey.KeyID)
	}
	if _, _, err := svc.Mint(ctx, app.ID, "甲站", 9); !errors.Is(err, ErrAppNotEnabled) {
		t.Errorf("mint on a disabled app = %v, want ErrAppNotEnabled", err)
	}
	if _, err := admin.UpdateAppConfig(ctx, app.ID, AppConfig{DevEnabled: &on}); err != nil {
		t.Fatal(err)
	}
	if ids := registryIDs(t, svc); len(ids) != 2 {
		t.Errorf("registry after turning it back on = %v, want both", ids)
	}

	if refs, err := repo.AppReferences(ctx, app.ID); err != nil || refs.Empty() {
		t.Errorf("an app with a share-card key must not count as unused (%+v, %v)", refs, err)
	}
	if err := self.ArchiveApp(ctx, owner, app.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GetApp(ctx, app.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("an app that only ever held share-card keys = %v, want its row gone", err)
	}
	if _, err := admin.ArchiveApp(ctx, kept.ID); err != nil {
		t.Fatal(err)
	}
	if ids := registryIDs(t, svc); len(ids) != 0 {
		t.Errorf("registry after both archives = %v, want none", ids)
	}
	if left, _ := repo.ListOGKeys(ctx, kept.ID); len(left) != 0 {
		t.Errorf("%d keys left on an archived app", len(left))
	}
}

func TestOGKeyPolicyNeverBlocksDeletion(t *testing.T) {
	svc, self, admin, _ := newOGKeys(t)
	ctx := context.Background()
	const owner = uint(1)
	app, _ := self.CreateApp(ctx, owner, "policy", "", nil)
	key, _, err := svc.MintOwned(ctx, owner, app.ID, "甲站")
	if err != nil {
		t.Fatal(err)
	}
	if err := admin.SetPolicy(ctx, CapabilityOGKeyMint, PolicyDisabled, 9); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.MintOwned(ctx, owner, app.ID, "甲站"); !errors.Is(err, ErrCapabilityDisabled) {
		t.Errorf("mint with the policy off = %v, want ErrCapabilityDisabled", err)
	}
	if ids := registryIDs(t, svc); len(ids) != 1 {
		t.Errorf("existing keys must keep working with the policy off, registry = %v", ids)
	}
	if err := svc.DeleteOwned(ctx, owner, app.ID, key.KeyID); err != nil {
		t.Errorf("delete with the policy off = %v", err)
	}
}

func TestOGRegistrySkipsAKeyItCannotOpen(t *testing.T) {
	svc, self, _, repo := newOGKeys(t)
	ctx := context.Background()
	app, _ := self.CreateApp(ctx, 1, "kek", "", nil)
	old := NewOGKeyService(repo, func() []byte { return []byte(strings.Repeat("x", 32)) })
	if _, _, err := old.MintOwned(ctx, 1, app.ID, "旧钥匙"); err != nil {
		t.Fatal(err)
	}
	good, _, err := svc.MintOwned(ctx, 1, app.ID, "新钥匙")
	if err != nil {
		t.Fatal(err)
	}
	if ids := registryIDs(t, svc); len(ids) != 1 || ids[0] != good.KeyID {
		t.Errorf("registry = %v, want only %s", ids, good.KeyID)
	}
	none := NewOGKeyService(repo, func() []byte { return nil })
	if _, _, err := none.Registry(ctx, ""); !errors.Is(err, secretbox.ErrNoKey) {
		t.Errorf("registry without a master key = %v, want ErrNoKey", err)
	}
}

func TestOGRegistryNeedsTheScope(t *testing.T) {
	svc, self, _, _ := newOGKeys(t)
	ctx := context.Background()
	app, _ := self.CreateApp(ctx, 1, "s2s", "", nil)
	_, plaintext, err := svc.MintOwned(ctx, 1, app.ID, "甲站")
	if err != nil {
		t.Fatal(err)
	}

	scopes := ""
	web := fiber.New()
	NewOGKeyHandler(svc).RegisterS2S(web,
		func(c fiber.Ctx) error { return c.Next() },
		func(fiber.Ctx) *siteModel.OAuthClient {
			return &siteModel.OAuthClient{ID: "caller", AllowedScopes: datatypes.JSON(scopes)}
		})
	call := func(etag string) (*http.Response, string) {
		req := httptest.NewRequest(http.MethodGet, "/og/registry", nil)
		req.Header.Set("If-None-Match", etag)
		res, err := web.Test(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		return res, string(body)
	}

	for _, s := range []string{"", `["openid","profile"]`, `["image:upload"]`} {
		scopes = s
		if res, body := call(""); res.StatusCode != http.StatusForbidden || strings.Contains(body, plaintext) {
			t.Errorf("scopes %q: status %d, want 403 and no secret", s, res.StatusCode)
		}
	}

	scopes = `["og:registry"]`
	res, body := call("")
	if res.StatusCode != http.StatusOK || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("status %d, Cache-Control %q", res.StatusCode, res.Header.Get("Cache-Control"))
	}
	var parsed struct {
		Data OGRegistry `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &parsed); err != nil || len(parsed.Data.Keys) != 1 || parsed.Data.Keys[0].Secret != plaintext {
		t.Fatalf("registry body = %s (%v)", body, err)
	}
	if res, body := call(res.Header.Get("ETag")); res.StatusCode != http.StatusNotModified || body != "" {
		t.Errorf("second poll = %d %q, want an empty 304", res.StatusCode, body)
	}
}

func TestOGKeyFormat(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		id, key, err := generateOGKey()
		if err != nil {
			t.Fatal(err)
		}
		if len(id) != 16 || len(key) != 49 || seen[id] {
			t.Fatalf("id %q key %q", id, key)
		}
		seen[id] = true
	}
}
