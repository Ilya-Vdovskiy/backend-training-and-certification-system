package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	core_logger "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/logger"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/runtimeconfig"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/telemetry"
	core_http_middleware "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/middleware"
	core_http_server "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/server"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/adminauth"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/analytics"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/assignment"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/course"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/exam"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/knowledge"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/learning"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/media"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/onboarding"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/operations"
	organizationhttp "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/organization/transport/http"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/settings"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/subdivision"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/user"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/workforce"
	core_pgx_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool/pgx"
	"go.uber.org/zap"
)

func main() {
	ctx, cancel := signal.NotifyContext(
		context.Background(),
		syscall.SIGINT, syscall.SIGTERM,
	)

	defer cancel()

	logger, err := core_logger.NewLogger(core_logger.NewConfigMust())
	if err != nil {
		fmt.Println("failed to init aplication logger: ", err)
		os.Exit(1)
	}

	defer logger.Close()

	logger.Debug("init connect db pool")

	pool, err := core_pgx_pool.NewPool(ctx, core_pgx_pool.NewConfigMust())
	if err != nil {
		logger.Fatal("fatal to connect database", zap.Error(err))
	}
	defer pool.Close()

	key, err := runtimeconfig.Secret("AUTH_TOKEN_KEY")
	if err != nil {
		logger.Fatal("invalid authentication secret", zap.Error(err))
	}
	ttlRaw := os.Getenv("AUTH_TOKEN_TTL")
	ttl, err := time.ParseDuration(ttlRaw)
	if err != nil {
		logger.Fatal("invalid AUTH_TOKEN_TTL", zap.Error(err))
	}
	authHandler, err := adminauth.NewHandler(pool, []byte(key), ttl, strings.Split(os.Getenv("AUTH_TRUSTED_PROXY_CIDRS"), ",")...)
	if err != nil {
		logger.Fatal("invalid authentication configuration", zap.Error(err))
	}
	cookieSecure := true
	if raw, exists := os.LookupEnv("AUTH_COOKIE_SECURE"); exists {
		cookieSecure, err = strconv.ParseBool(raw)
		if err != nil {
			logger.Fatal("invalid AUTH_COOKIE_SECURE", zap.Error(err))
		}
	}
	authHandler.SetCookieSecure(cookieSecure)
	authHandler.SetCookieOrigins(strings.Split(os.Getenv("CORS_ORIGINS"), ","))
	if os.Getenv("APP_ENV") == "production" {
		if !cookieSecure || strings.Contains(key, "replace-with") || !validProductionOrigins(os.Getenv("CORS_ORIGINS")) {
			logger.Fatal("production requires secure cookies, HTTPS origins and a private authentication key")
		}
	}

	logger.Debug("init admin features")
	organizationsHandler := organizationhttp.NewHandler(pool)
	usersHandler := user.NewHandler(pool)
	subdivisionsHandler := subdivision.NewHandler(pool)
	coursesHandler := course.New(pool)
	examsHandler := exam.New(pool)
	mediaHandler := media.NewHandler(pool)
	if err := os.MkdirAll(mediaHandler.StoragePath(), 0700); err != nil {
		logger.Fatal("could not initialize media storage", zap.Error(err))
	}
	knowledgeHandler := knowledge.New(pool)
	learningHandler := learning.New(pool)
	go learningHandler.Run(ctx)
	settingsHandler := settings.NewHandler(pool)
	assignmentsHandler := assignment.NewHandler(pool)
	analyticsHandler := analytics.NewHandler(pool)
	onboardingHandler := onboarding.NewHandler(pool)
	onboardingHandler.SetCookieOrigins(strings.Split(os.Getenv("CORS_ORIGINS"), ","))
	onboardingHandler.SetRequestSecurity(authHandler.CheckCSRF, authHandler.ClientIP)
	operationsToken, err := runtimeconfig.Secret("OPERATIONS_TOKEN")
	if err != nil {
		logger.Fatal("invalid operations secret", zap.Error(err))
	}
	metricsToken, err := runtimeconfig.Secret("METRICS_TOKEN")
	if err != nil {
		logger.Fatal("invalid metrics secret", zap.Error(err))
	}
	if os.Getenv("APP_ENV") == "production" && (len(operationsToken) < 32 || len(metricsToken) < 32) {
		logger.Fatal("production operations and metrics tokens must contain at least 32 bytes")
	}
	operationsHandler := operations.New(pool, operationsToken)
	go operationsHandler.RunMediaCleanup(ctx)
	workforceHandler := workforce.NewHandler(pool)
	workforceHandler.SetMaterialRecorder(learning.RecordProgramMaterial)
	go workforceHandler.Run(ctx)
	metrics := telemetry.New(metricsToken)
	metrics.Probe = func() map[string]float64 {
		stats := pool.Pool.Stat()
		values := operationsHandler.Probe()
		values["lms_db_pool_total"] = float64(stats.TotalConns())
		values["lms_db_pool_idle"] = float64(stats.IdleConns())
		values["lms_db_pool_acquired"] = float64(stats.AcquiredConns())
		values["lms_db_pool_max"] = float64(stats.MaxConns())
		return values
	}

	logger.Debug("init HTTP server")

	httpServer := core_http_server.NewHTTPServer(
		core_http_server.NewConfigMust(),
		logger,
		core_http_middleware.RequestID(),
		core_http_middleware.Logger(logger),
		metrics.Middleware,
		core_http_middleware.Trace(),
		core_http_middleware.Panic(),
		core_http_middleware.CORS(strings.Split(os.Getenv("CORS_ORIGINS"), ",")),
		operations.GuardWrites,
		core_http_middleware.Authenticate(authHandler),
		operationsHandler.Access,
		operationsHandler.Audit,
	)
	apiVersionRouter := core_http_server.NewAPIVersion(core_http_server.ApiVersion1)
	apiVersionRouter.RegisterRoutes(
		core_http_server.NewRoute(http.MethodGet, "/healthz", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}),
		core_http_server.NewRoute(http.MethodGet, "/readyz", readiness(pool, mediaHandler.StoragePath())),
	)
	apiVersionRouter.RegisterRoutes(authHandler.Routes()...)
	apiVersionRouter.RegisterRoutes(organizationsHandler.Routes()...)
	apiVersionRouter.RegisterRoutes(subdivisionsHandler.Routes()...)
	apiVersionRouter.RegisterRoutes(usersHandler.Routes()...)
	apiVersionRouter.RegisterRoutes(coursesHandler.Routes()...)
	apiVersionRouter.RegisterRoutes(examsHandler.Routes()...)
	apiVersionRouter.RegisterRoutes(mediaHandler.Routes()...)
	apiVersionRouter.RegisterRoutes(knowledgeHandler.Routes()...)
	apiVersionRouter.RegisterRoutes(learningHandler.Routes()...)
	apiVersionRouter.RegisterRoutes(settingsHandler.Routes()...)
	apiVersionRouter.RegisterRoutes(assignmentsHandler.Routes()...)
	apiVersionRouter.RegisterRoutes(analyticsHandler.Routes()...)
	apiVersionRouter.RegisterRoutes(onboardingHandler.Routes()...)
	apiVersionRouter.RegisterRoutes(operationsHandler.Routes()...)
	apiVersionRouter.RegisterRoutes(workforceHandler.Routes()...)
	apiVersionRouter.RegisterRoutes(core_http_server.NewRoute(http.MethodGet, "/internal/metrics", metrics.ServeHTTP))
	metrics.Register(authHandler.Routes())
	metrics.Register(organizationsHandler.Routes())
	metrics.Register(subdivisionsHandler.Routes())
	metrics.Register(usersHandler.Routes())
	metrics.Register(coursesHandler.Routes())
	metrics.Register(examsHandler.Routes())
	metrics.Register(mediaHandler.Routes())
	metrics.Register(knowledgeHandler.Routes())
	metrics.Register(learningHandler.Routes())
	metrics.Register(settingsHandler.Routes())
	metrics.Register(assignmentsHandler.Routes())
	metrics.Register(analyticsHandler.Routes())
	metrics.Register(onboardingHandler.Routes())
	metrics.Register(operationsHandler.Routes())
	metrics.Register(workforceHandler.Routes())
	httpServer.RegisterAPIRoutes(apiVersionRouter)

	if err := httpServer.Run(ctx); err != nil {
		logger.Error("HTTP server start error", zap.Error(err))
	}
}
