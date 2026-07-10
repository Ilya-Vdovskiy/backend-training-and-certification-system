package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	core_logger "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/logger"
	core_http_middleware "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/middleware"
	core_http_server "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/core/transport/http/server"
	restaurant_postgres_repository "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/restaurant/repository/postgres"
	restaurant_service "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/restaurant/service"
	transport_restaurant_http "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/features/restaurant/transport/http"
	core_postgres_pool "github.com/Ilya-Vdovskiy/backend-training-and-certification-system/internal/postgres/pool"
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
	pool, err := core_postgres_pool.NewConnectionPool(ctx, core_postgres_pool.NewConfigMust())
	if err != nil {
		logger.Fatal("fatal to connect database", zap.Error(err))
	}
	defer pool.Close()

	logger.Debug("init feauture", zap.String("feauture", "restaurants"))

	restaurantRepository := restaurant_postgres_repository.NewRestaurantRepository(pool)
	restaurantService := restaurant_service.NewRestaurantService(restaurantRepository)
	restaurantsTransportHTTP := transport_restaurant_http.NewRestaurantHTTPHandler(restaurantService)

	logger.Debug("init HTTP server")

	httpServer := core_http_server.NewHTTPServer(
		core_http_server.NewConfigMust(),
		logger,
		core_http_middleware.RequestID(),
		core_http_middleware.Logger(logger),
		core_http_middleware.Panic(),
		core_http_middleware.Trace(),
	)
	apiVersionRouter := core_http_server.NewAPIVersion(core_http_server.ApiVersion1)
	apiVersionRouter.RegisterRoutes(restaurantsTransportHTTP.Routes()...)
	httpServer.RegisterAPIRoutes(apiVersionRouter)

	if err := httpServer.Run(ctx); err != nil {
		logger.Error("HTTP server start error", zap.Error(err))
	}
}
