package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"api/internal/platform/community/service"
	siteModel "api/internal/platform/site/model"
	siteRepo "api/internal/platform/site/repository"

	"github.com/gofiber/fiber/v3"
	"gorm.io/datatypes"
)

func TestS2SAuthHTTP(t *testing.T) {
	cleanTables(t)
	if err := testDB.AutoMigrate(&siteModel.Site{}, &siteModel.OAuthClient{}); err != nil {
		t.Fatalf("migrate oauth_clients: %v", err)
	}
	for id, bind := range map[string]siteModel.OAuthClient{
		"community-test-own":     {CommunitySite: "letmoe"},
		"community-test-catalog": {CatalogSite: "letmoe"},
		"community-test-unbound": {},
	} {
		bind.ID, bind.Name, bind.Secret = id, id, siteModel.HashOAuthClientSecret("s3cr3t")
		bind.RedirectURIs, bind.Grants = datatypes.JSON("[]"), datatypes.JSON("[]")
		if err := testDB.Save(&bind).Error; err != nil {
			t.Fatalf("seed client %s: %v", id, err)
		}
		t.Cleanup(func() { testDB.Delete(&siteModel.OAuthClient{}, "id = ?", id) })
	}

	app := fiber.New()
	app.Use("/api/v1/community", S2SAuth(siteRepo.NewOAuthClientRepository(testDB)))
	Setup(app, Services{Threads: service.NewThreadService(testDB, service.NoopSink{}), Posts: service.NewPostService(testDB, service.NoopSink{})})

	const comments, noRoute = "/comments?anchor_kind=1&anchor_id=1", "/no-such-route"
	for _, tc := range []struct {
		name, id, secret, path string
		want                   int
	}{
		{"bound by community_site", "community-test-own", "s3cr3t", comments, http.StatusOK},
		{"bound by catalog_site", "community-test-catalog", "s3cr3t", comments, http.StatusOK},
		{"wrong secret", "community-test-own", "wrong", comments, http.StatusUnauthorized},
		{"unknown client", "community-test-nope", "s3cr3t", comments, http.StatusUnauthorized},
		{"no credentials", "", "", comments, http.StatusUnauthorized},
		{"unbound", "community-test-unbound", "s3cr3t", comments, http.StatusForbidden},
		{"unbound is refused before routing", "community-test-unbound", "s3cr3t", noRoute, http.StatusForbidden},
		{"bound reaches routing", "community-test-own", "s3cr3t", noRoute, http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/community"+tc.path, nil)
			if tc.id != "" {
				req.SetBasicAuth(tc.id, tc.secret)
			}
			res, err := app.Test(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			if res.StatusCode != tc.want {
				t.Fatalf("want %d, got %d", tc.want, res.StatusCode)
			}
		})
	}
}
