package devapi

import (
	"context"
	"testing"

	siteModel "api/internal/platform/site/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestConfidentialAppAndItsSecret(t *testing.T) {
	cleanupSelf(t)
	svc, _, repo, _ := newSelfService(t)
	ctx := context.Background()
	const owner, stranger = uint(1), uint(2)
	yes, no := true, false
	login := func(confidential *bool) *UserLoginRequest {
		return &UserLoginRequest{RedirectURIs: []string{"https://devapitest.example/callback"}, Scopes: []string{"profile"}, Confidential: confidential}
	}
	stored := func(id string) *siteModel.OAuthClient {
		app, err := repo.GetApp(ctx, id)
		require.NoError(t, err)
		return app
	}

	app, err := svc.CreateApp(ctx, owner, "secret app", "", nil)
	require.NoError(t, err)
	_, err = svc.IssueClientSecret(ctx, owner, app.ID)
	assert.ErrorIs(t, err, ErrAppHasNoSecret, "an application with no sign-in has no secret")

	_, err = svc.UpdateApp(ctx, owner, app.ID, nil, nil, login(nil))
	require.NoError(t, err)
	assert.True(t, stored(app.ID).IsPublic, "sign-in is public unless asked otherwise")
	_, err = svc.IssueClientSecret(ctx, owner, app.ID)
	assert.ErrorIs(t, err, ErrAppHasNoSecret)

	updated, err := svc.UpdateApp(ctx, owner, app.ID, nil, nil, login(&yes))
	require.NoError(t, err)
	view := toUserLoginView(updated)
	assert.True(t, view.Confidential)
	assert.False(t, view.PKCERequired)

	_, err = svc.IssueClientSecret(ctx, stranger, app.ID)
	assert.ErrorIs(t, err, gorm.ErrRecordNotFound)

	first, err := svc.IssueClientSecret(ctx, owner, app.ID)
	require.NoError(t, err)
	assert.Len(t, first, 64)
	assert.True(t, stored(app.ID).VerifySecret(first))
	assert.False(t, stored(app.ID).VerifyServiceSecret(first), "a self-service secret must not open the service faces")

	second, err := svc.IssueClientSecret(ctx, owner, app.ID)
	require.NoError(t, err)
	assert.False(t, stored(app.ID).VerifySecret(first), "the old secret stops at once")

	_, err = svc.UpdateApp(ctx, owner, app.ID, nil, nil, login(nil))
	require.NoError(t, err)
	assert.False(t, stored(app.ID).IsPublic, "an edit that does not name the type keeps it")
	assert.True(t, stored(app.ID).VerifySecret(second))

	_, err = svc.UpdateApp(ctx, owner, app.ID, nil, nil, login(&no))
	require.NoError(t, err)
	assert.True(t, stored(app.ID).IsPublic)
	_, err = svc.UpdateApp(ctx, owner, app.ID, nil, nil, login(&yes))
	require.NoError(t, err)
	assert.False(t, stored(app.ID).VerifySecret(second), "a secret from before the application was public must stay dead")
}

func TestOperatorManagedAppKeepsItsSignIn(t *testing.T) {
	cleanupSelf(t)
	svc, _, repo, _ := newSelfService(t)
	ctx := context.Background()
	const owner = uint(1)

	app, err := svc.CreateApp(ctx, owner, "bound app", "", &UserLoginRequest{RedirectURIs: []string{"https://devapitest.example/callback"}})
	require.NoError(t, err)
	site := siteModel.Site{Name: "devapitest site", Domain: "devapitest-bound.example"}
	require.NoError(t, testDB.Create(&site).Error)
	t.Cleanup(func() {
		testDB.Exec(`DELETE FROM oauth_clients WHERE id = ?`, app.ID)
		testDB.Exec(`DELETE FROM sites WHERE id = ?`, site.ID)
	})
	require.NoError(t, repo.UpdateAppFields(ctx, app.ID, map[string]any{"site_id": site.ID, "is_public": false}))

	_, err = svc.IssueClientSecret(ctx, owner, app.ID)
	assert.ErrorIs(t, err, ErrAppOperatorManaged)
	_, err = svc.UpdateApp(ctx, owner, app.ID, nil, nil, &UserLoginRequest{RedirectURIs: []string{"https://devapitest.example/other"}})
	assert.ErrorIs(t, err, ErrAppOperatorManaged)
	name := "renamed"
	_, err = svc.UpdateApp(ctx, owner, app.ID, &name, nil, nil)
	assert.NoError(t, err, "the name is still the owner's to change")
}
