package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strconv"
	"time"

	"api/internal/app"
	"api/internal/infrastructure/database"
	"api/internal/infrastructure/mail"
	"api/internal/jobs"
	"api/internal/middleware"
	"api/pkg/config"
	"api/pkg/health"
	"api/pkg/logger"
	"api/pkg/oidckeys"
	"api/pkg/oidctoken"
	"api/pkg/response"
	"api/pkg/trustclient"

	"api/internal/platform/auth/federation"
	authHandler "api/internal/platform/auth/handler"
	authRepo "api/internal/platform/auth/repository"
	authService "api/internal/platform/auth/service"
	"api/internal/platform/envconfig"
	ledgerHandler "api/internal/platform/ledger/handler"
	ledgerService "api/internal/platform/ledger/service"
	shopHandler "api/internal/platform/shop/handler"
	shopPerm "api/internal/platform/shop/perm"
	shopService "api/internal/platform/shop/service"
	"api/pkg/imageclient"

	artifactHandler "api/internal/platform/artifact/handler"
	artifactRepo "api/internal/platform/artifact/repository"
	artifactStorage "api/internal/platform/artifact/storage"

	"api/internal/platform/devapi"
	devapiPerm "api/internal/platform/devapi/perm"
	"api/internal/platform/permissions"
	"api/internal/platform/settings"
	"api/internal/platform/settings/keys"
	settingsPerm "api/internal/platform/settings/perm"

	imgCDN "api/internal/platform/image/cdn"
	imgHandler "api/internal/platform/image/handler"
	imgRepoPkg "api/internal/platform/image/repository"
	imgService "api/internal/platform/image/service"
	imgStorage "api/internal/platform/image/storage"

	siteHandler "api/internal/platform/site/handler"
	sitePerm "api/internal/platform/site/perm"
	siteRepo "api/internal/platform/site/repository"
	siteService "api/internal/platform/site/service"
	storeHandler "api/internal/platform/store/handler"
	storeService "api/internal/platform/store/service"

	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"
)

func main() {
	cfg, err := config.LoadService("oauth")
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	health.MaybeProbe(cfg.Server.Port, "/healthz")

	logger.Init(cfg.Server.Env)

	application, err := app.New(cfg, app.Options{
		Name:      "kun-oauth",
		NeedCache: true,
	})
	if err != nil {
		slog.Error("failed to create application", "error", err)
		os.Exit(1)
	}

	importLegacyMoemoepoint(application)

	cleanupCtx, cancelCleanup := context.WithCancel(context.Background())
	defer cancelCleanup()

	setupRoutes(application, cfg, cleanupCtx)

	if err := application.Run(cfg.Server.Host, cfg.Server.Port); err != nil {
		slog.Error("application error", "error", err)
		os.Exit(1)
	}
}

// An oauth image can reach production ahead of the migrate job that creates
// the ledger — a cancelled build drops one image group, and autoDeploy can run
// before the build finishes. Exiting then would crash-loop login on every site
// over a missing moemoepoint table, so only an import that fails against an
// installed ledger stops the process.
func importLegacyMoemoepoint(a *app.App) {
	ctx := context.Background()
	installed, err := ledgerService.Installed(ctx, a.DB.DB())
	if err != nil {
		slog.Error("cannot inspect the moemoepoint ledger", "error", err)
		os.Exit(1)
	}
	if !installed {
		slog.Error("moemoepoint ledger tables are missing; serving without them until cmd/migrate runs")
		return
	}
	imported, err := ledgerService.ImportLegacy(ctx, a.DB.DB())
	if err != nil {
		slog.Error("moemoepoint ledger import failed; refusing to serve an unimported ledger", "error", err)
		os.Exit(1)
	}
	if imported.Legacy+imported.Openings > 0 {
		slog.Info("imported legacy moemoepoint rows into the ledger",
			"legacy", imported.Legacy, "openings", imported.Openings)
	}
}

func setupRoutes(a *app.App, cfg *config.Config, cleanupCtx context.Context) {
	db := a.DB.DB()

	userRepo := authRepo.NewUserRepository(db)
	sessionRepo := authRepo.NewSessionRepository(db)
	passwordResetRepo := authRepo.NewPasswordResetRepository(db)
	authCodeRepo := authRepo.NewAuthorizationCodeRepository(db)
	siteRoleRepo := authRepo.NewUserSiteRoleRepository(db)
	oauthClientRepo := siteRepo.NewOAuthClientRepository(db)
	siteRepository := siteRepo.NewSiteRepository(db)
	signingKeyRepo := authRepo.NewSigningKeyRepository(db)
	activityRepo := authRepo.NewActivityRepository(db)

	app.StartCleanup(cleanupCtx, sessionRepo, authCodeRepo, activityRepo)

	mailer := mail.NewMailer(cfg.Mail)

	var imgCli *imageclient.Client
	if cfg.ImageClient.ClientID != "" && cfg.ImageClient.ClientSecret != "" {
		imgCli = imageclient.New(imageclient.Config{
			BaseURL:      cfg.ImageClient.BaseURL,
			CDNBase:      cfg.ImageService.CDNBase,
			ClientID:     cfg.ImageClient.ClientID,
			ClientSecret: cfg.ImageClient.ClientSecret,
		})
		slog.Info("image client configured for avatar uploads + GC")
	} else {
		slog.Warn("image client not configured; avatar upload + avatar GC disabled")
	}

	authSvc := authService.NewAuthServiceFull(userRepo, sessionRepo, passwordResetRepo, mailer, a.Cache, cfg)
	oauthSvc := authService.NewOAuthService(userRepo, authCodeRepo, sessionRepo, oauthClientRepo, siteRoleRepo, cfg)
	adminSvc := authService.NewAdminService(userRepo, sessionRepo, siteRoleRepo, siteRepository, imgCli, cfg.ImageService.CDNBase).
		WithActivity(activityRepo)
	app.StartAccountDeletion(cleanupCtx, adminSvc)
	userBatchSvc := authService.NewUserBatchService(userRepo, siteRoleRepo, cfg.ImageService.CDNBase)
	creatorAppSvc := authService.NewCreatorApplicationService(authRepo.NewCreatorApplicationRepository(db), userRepo, userBatchSvc)
	editorAppSvc := authService.NewEditorApplicationService(authRepo.NewEditorApplicationRepository(db), userRepo, userBatchSvc)
	ledger := ledgerService.New(a.DB.DB())
	authSvc.WithLedger(ledger)
	var decorationStore shopService.ObjectStore
	if s3, err := imgStorage.NewClient(cfg.ImageS3); err != nil {
		slog.Warn("shop: image object storage unavailable; decoration uploads disabled", "err", err)
	} else {
		decorationStore = s3
	}
	shop := shopService.New(a.DB.DB(), ledger, decorationStore, cfg.ImageService.CDNBase)
	userBatchSvc.WithCosmetics(shop).WithPerks(shop)
	authSvc.WithPerks(shop)
	var profileTrust authService.ProfileTrust
	if tc := trustclient.New(trustclient.Config{
		BaseURL: cfg.TrustClient.BaseURL, ClientID: cfg.TrustClient.ClientID, ClientSecret: cfg.TrustClient.ClientSecret,
	}); tc != nil {
		profileTrust = tc
		slog.Info("profile review: trust client configured", "base_url", cfg.TrustClient.BaseURL)
	} else {
		slog.Info("profile review: trust client unset (KUN_TRUST_CLIENT_*); only the local solicitation rule can apply")
	}
	authSvc.WithProfileReview(authService.NewProfileReview(profileTrust))
	prefSvc := authService.NewPreferenceService(userRepo, authRepo.NewUserPreferenceRepository(db))

	fedReg := federation.NewRegistry(cfg)
	oauthAccountRepo := authRepo.NewOAuthAccountRepository(db)
	fedSvc := authService.NewFederationService(authSvc, userRepo, oauthAccountRepo, sessionRepo, a.Cache, cfg, fedReg).
		WithImageClient(imgCli)
	slog.Info("federation providers configured", "count", fedReg.ConfiguredCount())

	devRepo := devapi.NewRepository(db)
	siteSvc := siteService.NewSiteService(siteRepository, oauthClientRepo, devRepo)

	authH := authHandler.NewAuthHandler(authSvc, cfg).WithCosmetics(shop)
	fedH := authHandler.NewFederationHandler(fedSvc, cfg)
	oauthH := authHandler.NewOAuthHandler(oauthSvc, cfg)
	adminH := authHandler.NewAdminHandler(adminSvc)
	moemoepointH := ledgerHandler.New(ledger, userRepo)
	shopH := shopHandler.New(shop, userRepo)
	userBatchH := authHandler.NewUserBatchHandler(userBatchSvc)
	creatorAppH := authHandler.NewCreatorApplicationHandler(creatorAppSvc)
	editorAppH := authHandler.NewEditorApplicationHandler(editorAppSvc)
	prefH := authHandler.NewPreferenceHandler(prefSvc)

	var avatarUploadH *authHandler.AvatarUploadHandler
	if imgCli != nil {
		avatarUploadH = authHandler.NewAvatarUploadHandler(a.DB.DB(), imgCli)
	}
	siteH := siteHandler.NewSiteHandler(siteSvc)

	var oidcH *authHandler.OIDCHandler
	if cfg.OIDC.KeyEncKey != "" {
		signingKeySvc := authService.NewSigningKeyService(signingKeyRepo, cfg.OIDC.KeyEncKey)
		if err := signingKeySvc.EnsureBootstrapped(cleanupCtx); err != nil {
			slog.Error("oidc signing key bootstrap failed", "err", err)
		}
		oidcH = authHandler.NewOIDCHandler(signingKeySvc, cfg)

		verifier := oidctoken.NewVerifier(cfg.JWT.Secret, signingKeySvc)
		var signer oidctoken.Signer = oidctoken.NewHS256Signer(cfg.JWT.Secret, cfg.OIDC.Issuer)
		if kid, key, err := signingKeySvc.ActiveSigner(cleanupCtx, oidckeys.AlgRS256); err != nil {
			slog.Error("no active RS256 signing key; id_token issuance disabled", "err", err)
		} else {
			oauthSvc.WithIDSigner(oidctoken.NewIDSigner(kid, oidckeys.AlgRS256, key, cfg.OIDC.Issuer))
		}
		if kid, key, err := signingKeySvc.ActiveSigner(cleanupCtx, oidckeys.AlgES256); err != nil {
			slog.Error("no active ES256 signing key; asymmetric access-token signing unavailable", "err", err)
		} else if cfg.OIDC.SignAsymmetric {
			signer = oidctoken.NewES256Signer(kid, key, cfg.OIDC.Issuer)
			slog.Info("oauth signing access tokens with ES256", "kid", kid)
		}
		authSvc.WithTokenSigner(signer).WithTokenVerifier(verifier)
		oauthSvc.WithTokenSigner(signer)
	} else {
		slog.Warn("KUN_OIDC_KEY_ENC_KEY unset; OIDC signing keys + jwks/discovery disabled")
	}

	a.Fiber.Use(middleware.RequestID())
	a.Fiber.Use(middleware.Logger())

	a.Fiber.Get("/healthz", func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok"})
	})

	if oidcH != nil {
		a.Fiber.Get("/oauth/jwks", oidcH.JWKS)
		a.Fiber.Get("/.well-known/openid-configuration", oidcH.Discovery)
		a.Fiber.Get("/.well-known/oauth-authorization-server", oidcH.Discovery)
	}

	devStore := devapi.NewRedisStore(a.Cache)
	devMW := devapi.NewMiddleware(devRepo, devStore)
	usageRec := devapi.NewUsageRecorder(devRepo, devStore)
	fwdAuth := devapi.NewForwardAuth(devMW, usageRec)
	// Before CORS and the house IP limiter: this handler never calls Next, so
	// Traefik's single egress identity would otherwise share one rate bucket
	// across every downstream face. Same placement as /healthz and /oauth/jwks.
	a.Fiber.Get("/internal/devapi/forward-auth", fwdAuth.Handle)
	a.Fiber.Post("/trust/callback", authHandler.ProfileTrustCallback(cfg.TrustCallbackSecret, authService.NewProfileEnforcer(userRepo)))

	flushDone := make(chan struct{})
	go func() {
		t := time.NewTicker(60 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-flushDone:
				return
			case <-t.C:
				if err := usageRec.Flush(context.Background()); err != nil {
					slog.Warn("devapi usage flush failed", "err", err)
				}
			}
		}
	}()
	a.Fiber.Hooks().OnPreShutdown(func() error {
		close(flushDone)
		if err := usageRec.Flush(context.Background()); err != nil {
			slog.Warn("devapi final usage flush failed", "err", err)
		}
		return nil
	})

	a.Fiber.Use(middleware.CORS(cfg.Server.CORSOrigin))
	a.Fiber.Use(middleware.RateLimit(a.Cache))

	api := a.Fiber.Group("/api")
	v1 := api.Group("/v1")

	strict := middleware.StrictRateLimit(a.Cache)

	oauthTokenLimiter := middleware.OAuthTokenRateLimit(a.Cache)

	auth := v1.Group("/auth")
	auth.Post("/register/send-code", strict, authH.SendRegisterCode)
	auth.Post("/register", strict, authH.Register)
	auth.Post("/login", strict, authH.Login)
	auth.Post("/refresh", authH.Refresh)
	auth.Get("/oauth/silent-authorize", oauthH.SilentAuthorize)
	auth.Post("/password/forgot", strict, authH.ForgotPassword)
	auth.Post("/password/reset", strict, authH.ResetPassword)

	fed := auth.Group("/federation")
	fed.Get("/providers", fedH.Providers)
	fed.Get("/:provider/start", strict, fedH.Start)
	fed.Get("/:provider/callback", strict, fedH.Callback)
	fed.Get("/pending", strict, fedH.Pending)
	fed.Post("/complete", strict, fedH.Complete)

	authProtected := auth.Group("", middleware.Auth(authSvc))
	authProtected.Post("/logout", authH.Logout)
	authProtected.Get("/me", middleware.NoStore(), authH.Me)
	authProtected.Get("/sessions", authH.ListSessions)
	authProtected.Post("/sessions/switch", authH.SwitchSession)
	authProtected.Post("/sessions/logout", authH.LogoutAccount)
	authProtected.Post("/sessions/logout-all", authH.LogoutAll)
	authProtected.Patch("/me", middleware.NoStore(), authH.UpdateProfile)
	authProtected.Get("/me/moemoepoint/log", moemoepointH.MyLog)

	// middleware.Auth, not BearerAuth: both guards validate the same JWT with
	// the same verifier, so an OAuth access token passes here too — and the
	// house {code,message,data} envelope is what the rest of the /auth/me
	// family already answers. The OAuth half of the contract (the
	// `preferences` scope, the namespace binding) is enforced in the handler,
	// where the token's client_id is readable.
	//
	// NoStore is named per route for the reason spelled out at the /oauth
	// group below: a Group("/me", mw) would also attach it to every /me route
	// registered afterwards, /me/avatar included.
	noStore := middleware.NoStore()
	authProtected.Post("/me/adult-confirmation", noStore, prefH.ConfirmAdult)
	authProtected.Put("/me/nsfw", noStore, prefH.SetNSFWDisplay)
	authProtected.Get("/me/preferences", noStore, prefH.List)
	authProtected.Get("/me/preferences/:namespace", noStore, prefH.Get)
	authProtected.Put("/me/preferences/:namespace", noStore, prefH.Put)
	authProtected.Delete("/me/preferences/:namespace", noStore, prefH.Delete)
	authProtected.Post("/me/deletion/send-code", noStore, authH.SendDeletionCode)
	authProtected.Post("/me/deletion", noStore, authH.RequestDeletion)
	authProtected.Delete("/me/deletion", noStore, authH.CancelDeletion)
	authProtected.Put("/password", authH.ChangePassword)
	authProtected.Post("/email/send-code", authH.SendEmailChangeCode)
	authProtected.Put("/email", authH.ChangeEmail)
	if avatarUploadH != nil {
		authProtected.Post("/me/avatar", avatarUploadH.UploadMine)
	}

	oauth := v1.Group("/oauth")
	oauth.Post("/token", oauthTokenLimiter, oauthH.Token)
	oauth.Post("/revoke", oauthH.Revoke)
	oauth.Get("/authorize", oauthH.Authorize)
	oauth.Get("/client-info", oauthH.GetClientPublic)
	oauth.Post("/authorize/error", oauthH.AuthorizeError)
	oauth.Get("/ecosystem", oauthH.GetEcosystem)
	oauth.Get("/post-logout-redirect", oauthH.PostLogoutRedirect)
	oauth.Get("/logout", oauthH.LogoutRedirect)
	oauth.Post("/logout", oauthH.LogoutRedirect)
	// Per-route guards, deliberately NOT a group. `oauth.Group("", mw)` attaches
	// mw to the /oauth prefix itself, so it silently applies to every route
	// registered on `oauth` AFTERWARDS too — which is how /userinfo ended up
	// behind the house guard and answering the {code,message} envelope even
	// though it names BearerAuth. Naming the middleware on each route removes
	// the ordering hazard entirely.
	//
	// /oauth/authorize/consent is our own browser flow → house guard, house body.
	oauth.Post("/authorize/consent", middleware.Auth(authSvc), oauthH.Consent)
	oauth.Get("/userinfo", middleware.BearerAuth(authSvc), oauthH.UserInfo)

	v1.Get("/users/batch",
		middleware.OAuthClientBasicAuth(oauthClientRepo),
		userBatchH.Get,
	)
	v1.Get("/users/deleted",
		middleware.OAuthClientBasicAuth(oauthClientRepo),
		userBatchH.Deleted,
	)
	v1.Get("/users/search",
		middleware.OAuthClientBasicAuth(oauthClientRepo),
		userBatchH.Search,
	)
	v1.Post("/users/:id/moemoepoint",
		middleware.OAuthClientBasicAuth(oauthClientRepo), moemoepointH.Adjust)
	v1.Post("/users/:id/moemoepoint/charges",
		middleware.OAuthClientBasicAuth(oauthClientRepo), moemoepointH.Charge)
	v1.Post("/users/:id/moemoepoint/reversals",
		middleware.OAuthClientBasicAuth(oauthClientRepo), moemoepointH.Reverse)
	v1.Get("/users/:id/moemoepoint",
		middleware.OAuthClientBasicAuth(oauthClientRepo), moemoepointH.GetBalance)
	v1.Get("/users/:id/moemoepoint/log",
		middleware.OAuthClientBasicAuth(oauthClientRepo), moemoepointH.GetLog)

	v1.Get("/shop/catalog", shopH.Catalog)
	v1.Get("/shop/me", middleware.Auth(authSvc), middleware.NoStore(), shopH.Inventory)
	v1.Put("/shop/me/loadout", middleware.Auth(authSvc), middleware.NoStore(), shopH.Equip)
	v1.Post("/shop/orders", middleware.Auth(authSvc), middleware.NoStore(), shopH.Purchase)
	v1.Get("/shop/storefront", middleware.OAuthClientBasicAuth(oauthClientRepo), shopH.Storefront)
	v1.Get("/users/:id/shop",
		middleware.OAuthClientBasicAuth(oauthClientRepo), middleware.NoStore(), shopH.CustomerInventory)
	v1.Post("/users/:id/shop/orders",
		middleware.OAuthClientBasicAuth(oauthClientRepo), middleware.NoStore(), shopH.CustomerPurchase)
	v1.Put("/users/:id/shop/loadout",
		middleware.OAuthClientBasicAuth(oauthClientRepo), middleware.NoStore(), shopH.CustomerEquip)
	v1.Put("/users/:id/shop/restock-alerts/:offer_id",
		middleware.OAuthClientBasicAuth(oauthClientRepo), middleware.NoStore(), shopH.CustomerRestockAlert)
	v1.Delete("/users/:id/shop/restock-alerts/:offer_id",
		middleware.OAuthClientBasicAuth(oauthClientRepo), middleware.NoStore(), shopH.CustomerRestockAlert)

	users := v1.Group("/users", middleware.Auth(authSvc))
	users.Get("/:uuid", authH.GetProfile)

	creator := v1.Group("/creator", middleware.Auth(authSvc))
	creator.Post("/applications", creatorAppH.Apply)
	creator.Get("/applications/me", creatorAppH.MyApplication)

	editor := v1.Group("/editor", middleware.Auth(authSvc))
	editor.Post("/applications", editorAppH.Apply)
	editor.Get("/applications/me", editorAppH.MyApplication)

	admin := v1.Group("/admin", middleware.Auth(authSvc), middleware.RequirePermission(sitePerm.Resolver, sitePerm.AdminAccess))
	admin.Get("/users", adminH.ListUsers)
	admin.Get("/users/:uuid", adminH.GetUser)
	admin.Patch("/users/:uuid", adminH.UpdateUser)
	admin.Post("/users/:uuid/ban", adminH.BanUser)
	admin.Post("/users/:uuid/unban", adminH.UnbanUser)
	admin.Post("/users/:uuid/anonymize",
		middleware.RequirePermission(sitePerm.Resolver, sitePerm.UsersAnonymize), adminH.AnonymizeUser)
	admin.Delete("/users/:uuid/sessions", adminH.DeleteUserSessions)
	admin.Post("/users/:uuid/roles", adminH.AssignRole)
	admin.Delete("/users/:uuid/roles/:role", adminH.RevokeRole)
	admin.Post("/users/:uuid/site-roles",
		middleware.RequirePermission(sitePerm.Resolver, sitePerm.RolesGrantSite), adminH.AssignSiteRole)
	admin.Delete("/users/:uuid/site-roles",
		middleware.RequirePermission(sitePerm.Resolver, sitePerm.RolesGrantSite), adminH.RevokeSiteRole)
	admin.Get("/creator/applications", creatorAppH.AdminList)
	admin.Post("/creator/applications/:id/approve", creatorAppH.AdminApprove)
	admin.Post("/creator/applications/:id/decline", creatorAppH.AdminDecline)
	admin.Get("/editor/applications", editorAppH.AdminList)
	admin.Post("/editor/applications/:id/approve",
		middleware.RequirePermission(sitePerm.Resolver, sitePerm.RolesGrantBasic), editorAppH.AdminApprove)
	admin.Post("/editor/applications/:id/decline",
		middleware.RequirePermission(sitePerm.Resolver, sitePerm.RolesGrantBasic), editorAppH.AdminDecline)
	admin.Post("/users/:uuid/moemoepoint",
		middleware.RequirePermission(sitePerm.Resolver, sitePerm.MoemoepointAdjust), moemoepointH.AdminAdjust)
	admin.Get("/users/:uuid/moemoepoint/log", moemoepointH.AdminGetLog)
	shopManage := middleware.RequirePermission(shopPerm.Resolver, shopPerm.Manage)
	shopGrant := middleware.RequirePermission(shopPerm.Resolver, shopPerm.Grant)
	admin.Get("/shop/sites", shopManage, shopH.ListSites)
	admin.Get("/shop/assets", shopManage, shopH.ListAssets)
	admin.Post("/shop/assets", shopManage, shopH.UploadAsset)
	admin.Get("/shop/items", shopManage, shopH.ListItems)
	admin.Post("/shop/items", shopManage, shopH.CreateItem)
	admin.Put("/shop/items/:id", shopManage, shopH.UpdateItem)
	admin.Post("/shop/items/:id/:action", shopManage, shopH.TransitionItem)
	admin.Delete("/shop/items/:id", shopManage, shopH.DeleteItem)
	admin.Get("/shop/offers", shopManage, shopH.ListOffers)
	admin.Post("/shop/offers", shopManage, shopH.CreateOffer)
	admin.Put("/shop/offers/:id", shopManage, shopH.UpdateOffer)
	admin.Post("/shop/offers/:id/:action", shopManage, shopH.TransitionOffer)
	admin.Get("/shop/codes", shopManage, shopH.CodePool)
	admin.Post("/shop/codes", shopManage, shopH.AddCodes)
	admin.Delete("/shop/codes/:id", shopManage, shopH.DeleteCode)
	admin.Get("/shop/users/:uuid", shopGrant, shopH.UserShop)
	admin.Post("/shop/users/:uuid/grants", shopGrant, shopH.Grant)
	admin.Post("/shop/entitlements/:id/revoke", shopGrant, shopH.Revoke)
	admin.Post("/shop/orders/:id/refund", shopGrant, shopH.Refund)
	admin.Get("/stats/registrations", adminH.RegistrationStats)
	admin.Get("/stats/registrations/hourly", adminH.HourlyRegistrationStats)
	admin.Get("/stats/active", adminH.ActiveStats)
	admin.Get("/stats/active/hourly", adminH.HourlyActiveStats)
	if avatarUploadH != nil {
		admin.Post("/users/:uuid/avatar", avatarUploadH.Upload)
	}

	sites := v1.Group("/sites", middleware.Auth(authSvc), middleware.RequirePermission(sitePerm.Resolver, sitePerm.AdminAccess))
	sites.Get("/", siteH.List)
	sites.Post("/", middleware.RequirePermission(sitePerm.Resolver, sitePerm.SitesCreate), siteH.Create)
	sites.Get("/:id", siteH.Get)
	sites.Put("/:id", middleware.RequirePermission(sitePerm.Resolver, sitePerm.SitesUpdate), siteH.Update)
	sites.Delete("/:id", middleware.RequirePermission(sitePerm.Resolver, sitePerm.SitesDelete), siteH.Delete)
	sites.Get("/:id/clients", siteH.GetSiteClients)

	oauthClients := v1.Group("/oauth/clients", middleware.Auth(authSvc), middleware.RequirePermission(sitePerm.Resolver, sitePerm.AdminAccess))
	oauthClients.Get("/", siteH.ListClients)
	oauthClients.Post("/", middleware.RequirePermission(sitePerm.Resolver, sitePerm.ClientsCreate), siteH.CreateClient)
	if avatarUploadH != nil {
		oauthClients.Post("/logo", avatarUploadH.UploadClientLogo)
	}
	oauthClients.Put("/:id", middleware.RequirePermission(sitePerm.Resolver, sitePerm.ClientsUpdate), siteH.UpdateClient)
	oauthClients.Put("/:id/storage",
		middleware.RequirePermission(sitePerm.Resolver, sitePerm.ClientsUpdate),
		middleware.RequirePermission(sitePerm.Resolver, sitePerm.ClientsStorageConfig),
		siteH.UpdateClientStorage)
	oauthClients.Delete("/:id", middleware.RequirePermission(sitePerm.Resolver, sitePerm.ClientsDelete), siteH.DeleteClient)

	devAdminSvc := devapi.NewAdminService(devRepo, devStore)
	devAdminH := devapi.NewAdminHandler(devAdminSvc)
	devGroup := admin.Group("/devapi", middleware.RequirePermission(devapiPerm.Resolver, devapiPerm.Manage))
	policyManageGate := middleware.RequirePermission(devapiPerm.Resolver, devapiPerm.PolicyManage)
	devAdminH.Register(devGroup, policyManageGate)
	ogKeyH := devapi.NewOGKeyHandler(devapi.NewOGKeyService(devRepo, config.StoreKey))
	ogKeyH.RegisterAdmin(devGroup)
	ogKeyH.RegisterS2S(v1, middleware.OAuthClientBasicAuth(oauthClientRepo), middleware.OAuthClientFromCtx)
	storeHandler.NewAdminHandler(
		storeService.New(db, nil, storeService.Options{}),
		func(ctx context.Context, clientIDs []string) ([]storeService.AdminApp, error) {
			out := make([]storeService.AdminApp, 0, len(clientIDs))
			var owners []uint
			for _, id := range clientIDs {
				app, err := devRepo.GetApp(ctx, id)
				if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
					return nil, err
				}
				row := storeService.AdminApp{ClientID: id, Name: id}
				if app != nil {
					row.Name = app.Name
					row.OwnerUserID = app.OwnerUserID
					row.SettlementEligible = app.StoreSettlementEligible
					if app.OwnerUserID != nil {
						owners = append(owners, *app.OwnerUserID)
					}
				}
				out = append(out, row)
			}
			users, err := userRepo.FindByIDsWithRoles(ctx, owners)
			if err != nil {
				return nil, err
			}
			names := make(map[uint]string, len(users))
			for _, u := range users {
				names[u.ID] = u.Name
			}
			for i := range out {
				if out[i].OwnerUserID != nil {
					out[i].OwnerName = names[*out[i].OwnerUserID]
				}
			}
			return out, nil
		},
		func(c fiber.Ctx) bool {
			roles, _ := c.Locals("user_roles").([]string)
			return devapiPerm.Resolver.Can(roles, devapiPerm.PolicyManage)
		},
	).Register(devGroup, policyManageGate)

	devSelfH := devapi.NewSelfServiceHandler(devapi.NewSelfServiceService(devRepo, devAdminSvc, devStore))
	devPortalClients := make(map[string]bool, len(cfg.DevPortalClientIDs))
	for _, id := range cfg.DevPortalClientIDs {
		devPortalClients[id] = true
	}
	devSelfGroup := v1.Group("/dev", middleware.Auth(authSvc), middleware.DevPortalFence(devPortalClients))
	devSelfH.Register(devSelfGroup)
	ogKeyH.RegisterSelfService(devSelfGroup)

	storeHandler.NewDevHandler(
		storeService.New(db, nil, storeService.Options{}),
		func(ctx context.Context, ownerUserID uint) ([]storeService.OwnerApp, error) {
			apps, err := devRepo.ListAppsByOwner(ctx, ownerUserID)
			if err != nil {
				return nil, err
			}
			out := make([]storeService.OwnerApp, len(apps))
			for i := range apps {
				out[i] = storeService.OwnerApp{ClientID: apps[i].ID, Name: apps[i].Name}
			}
			return out, nil
		},
	).Register(devSelfGroup)

	permReg := permissions.Live()
	permDist := permissions.NewDistributor(db, permReg, a.Cache)
	permDist.Start(cleanupCtx)
	permH := permissions.NewHandler(permissions.NewService(permReg, permissions.NewStore(db), permDist))
	permH.Register(admin)

	settingsReg := keys.Live()
	settingsDist := settings.NewDistributor(db, settingsReg, a.Cache)
	settingsDist.Start(cleanupCtx)
	settingsH := settings.NewHandler(
		settings.NewService(settingsReg, settings.NewStore(db), settingsDist),
		func(roles []string) bool { return settingsPerm.Resolver.Can(roles, settingsPerm.Write) },
		func(ctx context.Context, id uint) (bool, error) {
			_, err := siteRepository.FindByID(ctx, id)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return false, nil
			}
			if err != nil {
				return false, err
			}
			return true, nil
		},
	)
	settingsH.Register(admin,
		middleware.RequirePermission(settingsPerm.Resolver, settingsPerm.View),
		middleware.RequirePermission(settingsPerm.Resolver, settingsPerm.Write))
	settingsH.RegisterS2S(v1, middleware.OAuthClientBasicAuth(oauthClientRepo), func(c fiber.Ctx) *uint {
		if client := middleware.OAuthClientFromCtx(c); client != nil {
			return client.SiteID
		}
		return nil
	})

	envconfig.NewHandler(
		envconfig.NewService(envconfig.NewStore(db)),
		func(roles []string) bool { return settingsPerm.Resolver.Can(roles, settingsPerm.EnvWrite) },
	).Register(admin,
		middleware.RequirePermission(settingsPerm.Resolver, settingsPerm.View),
		middleware.RequirePermission(settingsPerm.Resolver, settingsPerm.EnvWrite))

	registerImageAdmin(a, cfg, admin)
	registerArtifactAdmin(a, cfg, authSvc)

	jobReg := jobs.NewRegistry()
	jobs.RegisterAll(jobReg)
	jobRunner := jobs.NewRunner(cfg, db)
	jobs.StartScheduler(cleanupCtx, jobReg, jobRunner)
	registerJobsAdmin(admin, jobReg, jobRunner)
}

func registerJobsAdmin(admin fiber.Router, reg *jobs.Registry, runner *jobs.Runner) {
	g := admin.Group("/jobs")

	g.Get("", func(c fiber.Ctx) error {
		type jobView struct {
			Name      string `json:"name"`
			Desc      string `json:"desc"`
			Schedule  string `json:"schedule"`
			Enabled   bool   `json:"enabled"`
			LatestRun any    `json:"latest_run"`
		}
		out := make([]jobView, 0)
		for _, j := range reg.List() {
			latest, err := runner.LatestRun(c.Context(), j.Name)
			if err != nil {
				slog.Error("jobs admin: latest run", "job", j.Name, "err", err)
			}
			jk, _ := keys.Job(j.Name)
			out = append(out, jobView{
				Name:      j.Name,
				Desc:      j.Desc,
				Schedule:  jk.Schedule.Get(),
				Enabled:   jk.Enabled.Get(),
				LatestRun: latest,
			})
		}
		return response.Success(c, out)
	})

	g.Post("/:name/run", func(c fiber.Ctx) error {
		name := c.Params("name")
		job, ok := reg.Get(name)
		if !ok {
			return response.Error(c, fiber.StatusNotFound, fiber.StatusNotFound, "unknown job: "+name)
		}
		runner.RunAsync(job, jobs.TriggerAdmin)
		return response.SuccessWithMessage(c, "job triggered (running in background)", fiber.Map{"job": name})
	})

	g.Get("/:name/runs", func(c fiber.Ctx) error {
		name := c.Params("name")
		if _, ok := reg.Get(name); !ok {
			return response.Error(c, fiber.StatusNotFound, fiber.StatusNotFound, "unknown job: "+name)
		}
		limit, _ := strconv.Atoi(c.Query("limit"))
		runs, err := runner.ListRuns(c.Context(), name, limit)
		if err != nil {
			slog.Error("jobs admin: list runs", "job", name, "err", err)
			return response.Error(c, fiber.StatusInternalServerError, fiber.StatusInternalServerError, "failed to list runs")
		}
		return response.Success(c, runs)
	})

	slog.Info("jobs admin endpoints registered under /api/v1/admin/jobs/*")
}

func registerImageAdmin(_ *app.App, cfg *config.Config, admin fiber.Router) {
	imagesDB, err := database.NewPostgresDB(cfg.ImagesDatabase)
	if err != nil {
		slog.Warn("image admin: images db unreachable; admin endpoints disabled", "err", err)
		return
	}
	s3, err := imgStorage.NewClient(cfg.ImageS3)
	if err != nil {
		slog.Warn("image admin: s3 unreachable; admin endpoints disabled", "err", err)
		return
	}

	imgRepo := imgRepoPkg.NewImageRepository(imagesDB.DB())
	usageRepo := imgRepoPkg.NewSiteUsageRepository(imagesDB.DB())
	statsRepo := imgRepoPkg.NewStatsRepository(imagesDB.DB())
	svc := imgService.New(nil, s3, imgRepo, usageRepo, cfg.ImageService.CDNBase)
	adminH := imgHandler.NewAdmin(imagesDB.DB(), svc, statsRepo, s3).
		WithPurger(imgCDN.FromConfig(cfg.ImageService.Purge), imgCDN.Bases(cfg.ImageService))

	g := admin.Group("/image")
	g.Get("/list", adminH.List)
	g.Get("/stats", adminH.Stats)
	g.Patch("/:hash/review", adminH.Review)
	g.Delete("/:hash", adminH.Delete)

	slog.Info("image admin endpoints registered under /api/v1/admin/image/*")
}

func registerArtifactAdmin(a *app.App, cfg *config.Config, authSvc *authService.AuthService) {
	artifactsDB, err := database.NewPostgresDB(cfg.ArtifactsDatabase)
	if err != nil {
		slog.Warn("artifact admin: artifacts db unreachable; admin endpoints disabled", "err", err)
		return
	}
	statsRepo := artifactRepo.NewStatsRepository(artifactsDB.DB())

	var store *artifactStorage.Client
	if cfg.ArtifactS3.AccessKeyID != "" {
		if c, serr := artifactStorage.NewClient(cfg.ArtifactCleanupS3()); serr != nil {
			slog.Warn("artifact admin: cleanup storage init failed; reclaim disabled", "err", serr)
		} else {
			store = c
		}
	}
	adminH := artifactHandler.NewAdmin(artifactsDB.DB(), statsRepo, store)

	a.Fiber.Use("/api/v1/admin/artifact", middleware.Auth(authSvc), middleware.RequirePermission(sitePerm.Resolver, sitePerm.AdminAccess))
	artifactHandler.SetupAdmin(a.Fiber, adminH)

	slog.Info("artifact admin endpoints (Huma) registered under /api/v1/admin/artifact/*")
}
