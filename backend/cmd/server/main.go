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
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/middleware"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/migrate"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func main() {
	cfg := config.Load()

	db, err := repository.NewDB(cfg.DatabaseURL)
	if err != nil {
		log.Fatal("failed to connect database: ", err)
	}
	defer db.Close()

	if err := migrate.Apply(context.Background(), db); err != nil {
		log.Fatal("failed to apply migrations: ", err)
	}
	if err := migrate.SeedCluster(context.Background(), db, cfg.KongAdminURL); err != nil {
		log.Fatal("failed to seed kong cluster: ", err)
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

	kongClient := kong.NewClient(cfg.KongAdminURL)

	userRepo := repository.NewUserRepo(db)
	tenantRepo := repository.NewTenantRepo(db)
	serviceRepo := repository.NewServiceRepo(db)
	routeRepo := repository.NewRouteRepo(db)
	pluginRepo := repository.NewPluginRepo(db)
	credentialRepo := repository.NewCredentialRepo(db)
	configRepo := repository.NewConfigRepo(db)
	catalog := repository.NewCatalog(db)

	authService := service.NewAuthService(userRepo, cfg.JWTSecret)
	if err := authService.EnsureAdmin(context.Background(), cfg.AdminUsername, cfg.AdminPassword); err != nil {
		log.Fatal("failed to ensure admin user: ", err)
	}
	tenantService := service.NewTenantService(tenantRepo)
	gatewayService := service.NewGatewayService(serviceRepo, routeRepo, pluginRepo, catalog, kongClient)
	configService := service.NewConfigService(gatewayService, configRepo)
	credentialService := service.NewCredentialService(credentialRepo, kongClient, gatewayService)
	gatewayService.SetCredentialLookup(credentialService)
	usageService := service.NewUsageService(redisClient)

	r := gin.Default()
	r.Use(middleware.CORS())
	r.Use(middleware.RequestID())

	api := r.Group("/api/v1")
	{
		api.POST("/auth/login", handler.Login(authService))

		protected := api.Group("")
		protected.Use(middleware.Auth(cfg.JWTSecret))
		{
			protected.GET("/auth/me", handler.Me(userRepo))
			protected.GET("/dashboard", handler.Dashboard(usageService))

			protected.GET("/tenants", handler.ListTenants(tenantService))
			protected.POST("/tenants", middleware.RequireRole("platform_admin"), handler.CreateTenant(tenantService, authService))
			protected.GET("/tenants/:id", handler.GetTenant(tenantService))

			protected.GET("/users", handler.ListUsers(userRepo))
			protected.POST("/users", middleware.RequireRole("platform_admin", "tenant_admin"), handler.CreateUser(authService))

			protected.GET("/services", handler.ListServices(gatewayService))
			protected.POST("/services", handler.CreateService(gatewayService))
			protected.PUT("/services/:id", handler.UpdateService(gatewayService))
			protected.DELETE("/services/:id", handler.DeleteService(gatewayService))

			protected.GET("/routes", handler.ListRoutes(gatewayService))
			protected.POST("/routes", handler.CreateRoute(gatewayService))
			protected.PUT("/routes/:id", handler.UpdateRoute(gatewayService))
			protected.DELETE("/routes/:id", handler.DeleteRoute(gatewayService))

			protected.GET("/plugins", handler.ListPlugins(gatewayService))
			protected.POST("/plugins", handler.CreatePlugin(gatewayService))
			protected.PUT("/plugins/:id", handler.UpdatePlugin(gatewayService))
			protected.DELETE("/plugins/:id", handler.DeletePlugin(gatewayService))

			protected.GET("/config/versions", handler.ListConfigVersions(configService))
			protected.GET("/config/versions/:id", handler.GetConfigVersion(configService))
			protected.POST("/config/publish", handler.PublishConfig(configService))
			protected.POST("/config/rollback", handler.RollbackConfig(configService))

			protected.GET("/credentials", handler.ListCredentials(credentialService))
			protected.POST("/credentials", handler.CreateCredential(credentialService))
			protected.POST("/credentials/:id/rotate", handler.RotateCredential(credentialService))
			protected.POST("/credentials/:id/revoke", handler.RevokeCredential(credentialService))
		}
	}

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	srv := &http.Server{Handler: r}
	listener, err := net.Listen("tcp", ":"+cfg.Port)
	if err != nil {
		log.Fatal("failed to listen: ", err)
	}
	go func() {
		if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatal("server shutdown: ", err)
	}
	log.Print("server exited")
}
