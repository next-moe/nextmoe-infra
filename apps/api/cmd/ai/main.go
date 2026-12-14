package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"

	"api/internal/app"
	"api/internal/infrastructure/database"
	"api/internal/middleware"
	aiHandler "api/internal/platform/ai/handler"
	aiPerm "api/internal/platform/ai/perm"
	"api/internal/platform/ai/service"
	"api/internal/platform/ai/upstream"
	"api/internal/platform/permissions"
	"api/internal/platform/settings"
	"api/internal/platform/settings/keys"
	siteRepo "api/internal/platform/site/repository"
	"api/pkg/config"
	"api/pkg/health"
	"api/pkg/llmclient"
	"api/pkg/logger"
	"api/pkg/oidctoken"

	"github.com/gofiber/fiber/v3"
)

func main() {
	cfg, err := config.LoadService("ai")
	if err != nil {
		slog.Error("load config", "error", err)
		os.Exit(1)
	}

	health.MaybeProbe(cfg.AIService.Port, "/healthz")

	logger.Init(cfg.Server.Env)

	application, err := app.New(cfg, app.Options{Name: "kun-ai", BodyLimit: 32 << 20})
	if err != nil {
		slog.Error("app init", "error", err)
		os.Exit(1)
	}

	permCtx, cancelPerm := context.WithCancel(context.Background())
	defer cancelPerm()
	settings.NewDistributor(application.DB.DB(), keys.Live(), nil).Start(permCtx)

	aiDB, err := database.NewPostgresDB(cfg.AIDatabase)
	if err != nil {
		slog.Error("ai db connect", "error", err)
		os.Exit(1)
	}

	if cfg.LLM.GatewayKey == "" {
		slog.Error("ai moderation needs KUN_LLM_GATEWAY_KEY, an access key for the scenes " + upstream.SceneLLM + " and " + upstream.SceneOmni + "; both tiers stay off without it")
	}
	modGW := llmclient.New(cfg.LLM.GatewayURL, cfg.LLM.GatewayKey)
	modGW.Start(permCtx)
	up := upstream.NewClient(modGW, upstream.SceneLLM)
	omni := upstream.NewOmniClient(modGW, upstream.SceneOmni)
	slog.Info("ai moderation reaches models through the gateway", "url", cfg.LLM.GatewayURL,
		"escalate_threshold", keys.AIEscalateThreshold.Get(), "negative_sample_rate", keys.AINegativeSampleRate.Get())

	moderationSvc := service.NewModerationService(aiDB.DB(), omni, up, service.ModerationOptions{})
	if pairs := keys.AIForceEscalate.Get(); len(pairs) > 0 {
		slog.Info("ai cascade forced escalation", "pairs", pairs)
	}
	statsSvc := service.NewStatsService(aiDB.DB())
	budgetSvc := service.NewBudgetService(aiDB.DB())

	application.Fiber.Use(middleware.RequestID())
	application.Fiber.Use(middleware.Logger())
	application.Fiber.Get("/healthz", func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok"})
	})
	application.Fiber.Use(middleware.CORS(cfg.Server.CORSOrigin))

	clientRepo := siteRepo.NewOAuthClientRepository(application.DB.DB())
	application.Fiber.Use("/api/v1/ai", aiHandler.S2SAuth(clientRepo))

	tokenVerifier := oidctoken.NewVerifierWithJWKS(cfg.JWT.Secret, cfg.OIDC.JWKSURL)
	application.Fiber.Use("/api/v1/admin/ai",
		middleware.JWTAuth(tokenVerifier), middleware.RequirePermission(aiPerm.Resolver, aiPerm.UsageView))

	s2sAPI := aiHandler.Setup(application.Fiber, moderationSvc)
	aiHandler.SetupAdmin(application.Fiber, statsSvc, budgetSvc)

	application.Fiber.Get("/openapi.json", func(c fiber.Ctx) error {
		b, err := json.Marshal(s2sAPI.OpenAPI())
		if err != nil {
			return err
		}
		c.Set("Content-Type", "application/json")
		return c.Send(b)
	})

	permissions.NewDistributor(application.DB.DB(), permissions.Live(), nil).Start(permCtx)

	slog.Info("ai service starting",
		"addr", fmt.Sprintf("%s:%d", cfg.AIService.Host, cfg.AIService.Port),
		"dbname", cfg.AIDatabase.DBName,
	)

	defer func() {
		if err := aiDB.Close(); err != nil {
			slog.Error("close ai db", "error", err)
		}
	}()

	if err := application.Run(cfg.AIService.Host, cfg.AIService.Port); err != nil {
		slog.Error("run", "error", err)
		os.Exit(1)
	}
}
