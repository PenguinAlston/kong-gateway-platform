package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/config"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/handler"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/migrate"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal("invalid configuration: ", err)
	}
	if cfg.Port == "8080" && os.Getenv("PORT") == "" {
		cfg.Port = "8081"
	}

	db, err := repository.NewDB(cfg.DatabaseURL)
	if err != nil {
		log.Fatal("failed to connect database: ", err)
	}
	defer db.Close()

	if err := migrate.Apply(context.Background(), db); err != nil {
		log.Fatal("failed to apply migrations: ", err)
	}

	redisClient, err := repository.NewRedis(cfg.RedisURL)
	if err != nil {
		log.Fatal("failed to connect redis: ", err)
	}
	defer func() {
		if err := redisClient.Close(); err != nil {
			log.Printf("redis close: %v", err)
		}
	}()

	kongClient := kong.NewAuthenticatedClient(cfg.KongAdminURL, cfg.KongAdminAuth)
	serviceRepo := repository.NewServiceRepo(db)
	routeRepo := repository.NewRouteRepo(db)
	pluginRepo := repository.NewPluginRepo(db)
	catalog := repository.NewCatalog(db)
	configRepo := repository.NewConfigRepo(db)
	deploymentRepo := repository.NewDeploymentRepo(db)
	appRepo := repository.NewAppRepo(db)
	credentialRepo := repository.NewCredentialRepo(db)
	mcpRepo := repository.NewMCPRepo(db)
	mcpConsumerRepo := repository.NewMCPConsumerRepo(db)
	tenantRepo := repository.NewTenantRepo(db)

	gatewayService := service.NewGatewayService(serviceRepo, routeRepo, pluginRepo, catalog, kongClient)
	configService := service.NewConfigService(gatewayService, configRepo)
	configService.SetDeployments(deploymentRepo)
	appService := service.NewAppService(appRepo, credentialRepo, kongClient)

	mcpService, err := service.NewMCPService(mcpRepo, serviceRepo, routeRepo, kongClient, cfg.MCPRuntimeURL, cfg.KongProxyPublicURL, cfg.MCPRuntimeSecret)
	if err != nil {
		log.Fatal("failed to configure mcp gateway: ", err)
	}
	mcpService.SetTenantReader(tenantRepo)
	mcpService.SetPlugins(pluginRepo)
	mcpService.SetDeployedCatalog(configService)
	service.SetMCPSSEEnabled(cfg.MCPSSEEnabled)

	mcpRuntime, err := service.NewMCPRuntime(mcpService, cfg.KongProxyURL)
	if err != nil {
		log.Fatal("failed to configure mcp runtime: ", err)
	}
	mcpRuntime.UseRedisSessions(redisClient)
	mcpConsumerService := service.NewMCPConsumerService(mcpConsumerRepo, appService, appRepo, mcpRepo, credentialRepo, cfg.APIKeyHashSecret)
	mcpConsumerService.SetServerDecorator(mcpService.DecorateServer)
	mcpRuntime.SetConsumers(mcpConsumerService)

	if cfg.Production() {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery())
	r.GET("/healthz", handler.Healthz())
	r.GET("/readyz", handler.Readyz(db, redisClient, kongClient))
	secrets := cfg.MCPRuntimeSecrets()
	r.POST("/mcp/runtime/:server_id", handler.MCPRuntimePOST(mcpRuntime, secrets...))
	r.GET("/mcp/runtime/:server_id", handler.MCPRuntimeGET(mcpRuntime, secrets...))
	r.DELETE("/mcp/runtime/:server_id", handler.MCPRuntimeDELETE(mcpRuntime, secrets...))

	srv := &http.Server{
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      180 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	listener, err := net.Listen("tcp", ":"+cfg.Port)
	if err != nil {
		log.Fatal("failed to listen: ", err)
	}
	go func() {
		if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	log.Printf("mcp runtime listening on %s", cfg.Port)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatal("server shutdown: ", err)
	}
}
