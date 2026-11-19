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
	organizationhttp "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/organization/transport/http"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/settings"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/subdivision"
	"github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/user"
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

	key := os.Getenv("AUTH_TOKEN_KEY")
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

	logger.Debug("init admin features")
	organizationsHandler := organizationhttp.NewHandler(pool)
	usersHandler := user.NewHandler(pool)
	subdivisionsHandler := subdivision.NewHandler(pool)
	coursesHandler := course.New(pool)
	examsHandler := exam.New(pool)
	mediaHandler := media.NewHandler(pool)
	knowledgeHandler := knowledge.New(pool)
	learningHandler := learning.New(pool)
	go learningHandler.Run(ctx)
	settingsHandler := settings.NewHandler(pool)
	assignmentsHandler := assignment.NewHandler(pool)
	analyticsHandler := analytics.NewHandler(pool)

	logger.Debug("init HTTP server")

	httpServer := core_http_server.NewHTTPServer(
		core_http_server.NewConfigMust(),
		logger,
		core_http_middleware.RequestID(),
		core_http_middleware.Logger(logger),
		core_http_middleware.Trace(),
		core_http_middleware.Panic(),
		core_http_middleware.CORS(strings.Split(os.Getenv("CORS_ORIGINS"), ",")),
		core_http_middleware.Authenticate(authHandler),
	)
	apiVersionRouter := core_http_server.NewAPIVersion(core_http_server.ApiVersion1)
	apiVersionRouter.RegisterRoutes(
		core_http_server.NewRoute(http.MethodGet, "/healthz", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}),
		core_http_server.NewRoute(http.MethodGet, "/readyz", func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), pool.OpTimeout())
			defer cancel()
			if err := pool.Pool.Ping(ctx); err != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		}),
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
	httpServer.RegisterAPIRoutes(apiVersionRouter)

	if err := httpServer.Run(ctx); err != nil {
		logger.Error("HTTP server start error", zap.Error(err))
	}
}
