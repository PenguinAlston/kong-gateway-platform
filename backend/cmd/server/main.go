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
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/llm"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/middleware"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/migrate"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal("invalid configuration: ", err)
	}

	db, err := repository.NewDB(cfg.DatabaseURL)
	if err != nil {
		log.Fatal("failed to connect database: ", err)
	}
	defer db.Close()

	if err := migrate.Apply(context.Background(), db); err != nil {
		log.Fatal("failed to apply migrations: ", err)
	}
	if err := migrate.SeedCluster(context.Background(), db, cfg.KongAdminURL, cfg.KongProxyURL); err != nil {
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

	kongClient := kong.NewAuthenticatedClient(cfg.KongAdminURL, cfg.KongAdminAuth)
	clusterRepo := repository.NewClusterRepo(db)
	clusterService := service.NewClusterService(clusterRepo, kongClient, cfg.KongAdminURL, cfg.KongProxyURL, cfg.KongAdminAuth)
	if err := clusterService.ApplyRuntime(context.Background()); err != nil {
		log.Fatal("failed to apply default cluster runtime: ", err)
	}
	tokenRevocation := repository.NewTokenRevocation(redisClient)

	userRepo := repository.NewUserRepo(db)
	tenantRepo := repository.NewTenantRepo(db)
	serviceRepo := repository.NewServiceRepo(db)
	routeRepo := repository.NewRouteRepo(db)
	pluginRepo := repository.NewPluginRepo(db)
	upstreamRepo := repository.NewUpstreamRepo(db)
	credentialRepo := repository.NewCredentialRepo(db)
	configRepo := repository.NewConfigRepo(db)
	deploymentRepo := repository.NewDeploymentRepo(db)
	releaseRepo := repository.NewReleaseRepo(db)
	catalog := repository.NewCatalog(db)
	apiCatalogRepo := repository.NewAPICatalogRepo(db)
	appRepo := repository.NewAppRepo(db)
	subscriptionRepo := repository.NewSubscriptionRepo(db)

	authService := service.NewAuthService(userRepo, cfg.JWTSecret, cfg.JWTIssuer, cfg.JWTAudience)
	authService.SetRevoker(tokenRevocation)
	if err := authService.EnsureAdmin(context.Background(), cfg.AdminUsername, cfg.AdminPassword); err != nil {
		log.Fatal("failed to ensure admin user: ", err)
	}
	tenantService := service.NewTenantService(tenantRepo)
	gatewayService := service.NewGatewayService(serviceRepo, routeRepo, pluginRepo, catalog, kongClient)
	gatewayService.SetUpstreams(upstreamRepo)
	configService := service.NewConfigService(gatewayService, configRepo)
	appService := service.NewAppService(appRepo, credentialRepo, kongClient)
	credentialService := service.NewCredentialService(credentialRepo, kongClient, gatewayService, cfg.APIKeyHashSecret)
	credentialService.SetApps(appService)
	gatewayService.SetCredentialLookup(credentialService)
	gatewayService.SetApps(appService)
	auditRepo := repository.NewAuditRepo(db)
	auditService := service.NewAuditService(auditRepo)
	gatewayService.SetAuditor(auditService)
	gatewayService.SetTenantReader(tenantRepo)
	gatewayService.SetUsageIngest(cfg.UsageIngestURL, cfg.UsageIngestToken)
	credentialService.SetAuditor(auditService)
	appService.SetAuditor(auditService)
	configService.SetAuditor(auditService)
	clusterService.SetAuditor(auditService)
	usageRepo := repository.NewUsageRepo(db)
	requestLogRepo := repository.NewRequestLogRepo(db)
	alertRepo := repository.NewAlertRepo(db)
	alertService := service.NewAlertService(alertRepo, usageRepo)
	alertService.SetEventStore(alertRepo)
	alertService.SetAuditor(auditService)
	tenantService.SetAuditor(auditService)
	authService.SetAuditor(auditService)
	usageService := service.NewUsageService(redisClient)
	requestLogService := service.NewRequestLogService(requestLogRepo)
	debugService, err := service.NewDebugService(cfg.KongProxyURL, routeRepo)
	if err != nil {
		log.Fatal("failed to configure debug proxy: ", err)
	}
	mcpRepo := repository.NewMCPRepo(db)
	ingestService := service.NewIngestService(routeRepo, mcpRepo, usageRepo, usageRepo, usageService, requestLogRepo)
	mcpConsumerRepo := repository.NewMCPConsumerRepo(db)
	mcpService, err := service.NewMCPService(mcpRepo, serviceRepo, routeRepo, kongClient, cfg.MCPRuntimeURL, cfg.KongProxyPublicURL, cfg.MCPRuntimeSecret)
	if err != nil {
		log.Fatal("failed to configure mcp gateway: ", err)
	}
	mcpService.SetAuditor(auditService)
	mcpService.SetTenantReader(tenantRepo)
	mcpService.SetUsageIngest(cfg.UsageIngestURL, cfg.UsageIngestToken)
	mcpService.SetPlugins(pluginRepo)
	gatewayService.SetMCP(mcpService)
	configService.SetDeployments(deploymentRepo)
	configService.SetDeployLocker(service.NewRedisDeployLocker(redisClient))
	if err := configService.RecoverInterruptedDeployments(context.Background()); err != nil {
		log.Printf("recover interrupted deployments: %v", err)
	}
	configService.SetRelease(releaseRepo)
	mcpService.SetDeployedCatalog(configService)
	service.SetMCPSSEEnabled(cfg.MCPSSEEnabled)
	mcpRuntime, err := service.NewMCPRuntime(mcpService, cfg.KongProxyURL)
	if err != nil {
		log.Fatal("failed to configure mcp runtime: ", err)
	}
	mcpConsumerService := service.NewMCPConsumerService(mcpConsumerRepo, appService, appRepo, mcpRepo, credentialRepo, cfg.APIKeyHashSecret)
	mcpConsumerService.SetAuditor(auditService)
	mcpConsumerService.SetServerDecorator(mcpService.DecorateServer)
	mcpRuntime.SetConsumers(mcpConsumerService)
	mcpRuntime.UseRedisSessions(redisClient)
	apiCatalogService := service.NewAPICatalogService(apiCatalogRepo, serviceRepo, routeRepo)
	apiCatalogService.SetAuditor(auditService)
	apiCatalogService.SetRelease(configRepo, deploymentRepo)
	apiCatalogService.SetUsage(usageRepo)
	apiCatalogService.SetPlugins(pluginRepo)
	apiCatalogService.SetProxyURL(cfg.KongProxyPublicURL)
	usageExportService := service.NewUsageExportService(usageRepo)
	subscriptionService := service.NewSubscriptionService(subscriptionRepo, appRepo, appService, apiCatalogRepo, routeRepo, kongClient, gatewayService)
	subscriptionService.SetAuditor(auditService)
	apiCatalogService.SetACLSync(subscriptionService)
	assistantRepo := repository.NewAssistantRepo(db)
	llmClient := llm.NewClient(cfg.LLMBaseURL, cfg.LLMAPIKey, cfg.LLMModel, time.Duration(cfg.LLMTimeoutSeconds)*time.Second)
	assistantRuntime := &service.AssistantRuntime{
		Gateway: gatewayService, MCP: mcpService, MCPConsumer: mcpConsumerService, Catalog: apiCatalogService,
		Credentials: credentialService, Apps: appService, Config: configService, Alerts: alertService,
		Audit: auditService, Tenants: tenantService, Store: assistantRepo,
	}
	assistantService := service.NewAssistantService(assistantRepo, llmClient, assistantRuntime)

	r := gin.Default()
	if err := r.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		log.Fatal("invalid TRUSTED_PROXIES: ", err)
	}
	r.Use(middleware.CORS(cfg.CORSAllowedOrigins))
	r.Use(middleware.RequestID())

	api := r.Group("/api/v1")
	{
		api.POST("/auth/login", middleware.LoginRateLimit(middleware.NewLoginRateLimiter(redisClient)), handler.Login(authService))
		api.POST("/internal/usage", handler.IngestUsage(cfg.UsageIngestToken, ingestService))

		protected := api.Group("")
		protected.Use(middleware.Auth(middleware.AuthOptions{
			Secret:   cfg.JWTSecret,
			Issuer:   cfg.JWTIssuer,
			Audience: cfg.JWTAudience,
			Revoker:  tokenRevocation,
		}), middleware.TenantScope())
		{
			protected.GET("/auth/me", handler.Me(userRepo))
			protected.POST("/auth/logout", handler.Logout(authService))
			protected.GET("/dashboard", handler.Dashboard(usageRepo, usageService, alertService))
			protected.GET("/usage/export", handler.ExportUsage(usageExportService))
			protected.GET("/portal", handler.ListPortal(apiCatalogService))
			protected.GET("/portal/apis/:id", handler.GetPortalDocs(apiCatalogService))
			protected.GET("/request-logs", handler.ListRequestLogs(requestLogService))
			protected.GET("/audit-logs", handler.ListAudit(auditService))
			protected.GET("/audit-logs/export", handler.ExportAudit(auditService))
			protected.GET("/alert-events/summary", handler.SummaryAlerts(alertService))
			protected.GET("/alert-events", handler.ListAlertEvents(alertService))
			protected.GET("/quotas", handler.GetQuota(tenantService, gatewayService))
			protected.GET("/environments", handler.ListEnvironments(gatewayService))
			protected.POST("/environments/sync/preview", handler.PreviewSync(gatewayService))
			protected.GET("/config/export", handler.ExportConfig(configService))
			protected.GET("/alert-rules", handler.ListAlerts(alertService))
			protected.GET("/assistant/status", handler.GetAssistantStatus(assistantService))
			protected.GET("/assistant/conversations", handler.ListAssistantConversations(assistantService))
			protected.GET("/assistant/conversations/:id", handler.GetAssistantConversation(assistantService))
			protected.POST("/assistant/chat", handler.ChatAssistant(assistantService))
			protected.GET("/assistant/memories", handler.ListAssistantMemories(assistantService))
			protected.POST("/assistant/memories", handler.CreateAssistantMemory(assistantService))
			protected.DELETE("/assistant/memories/:id", handler.DeleteAssistantMemory(assistantService))
			protected.POST("/assistant/actions/:id/confirm", handler.ConfirmAssistantAction(assistantService))
			protected.POST("/assistant/actions/:id/reject", handler.RejectAssistantAction(assistantService))

			protected.GET("/clusters", middleware.RequireRole("platform_admin"), handler.ListClusters(clusterService))
			protected.GET("/clusters/default/health", middleware.RequireRole("platform_admin"), handler.GetDefaultClusterHealth(clusterService))
			protected.GET("/clusters/:id", middleware.RequireRole("platform_admin"), handler.GetCluster(clusterService))
			protected.GET("/clusters/:id/health", middleware.RequireRole("platform_admin"), handler.GetClusterHealth(clusterService))
			protected.PUT("/clusters/:id", middleware.RequireRole("platform_admin"), handler.UpdateCluster(clusterService))

			protected.GET("/tenants", handler.ListTenants(tenantService))
			protected.POST("/tenants", middleware.RequireRole("platform_admin"), handler.CreateTenant(tenantService, authService))
			protected.GET("/tenants/:id", handler.GetTenant(tenantService))

			protected.GET("/users", handler.ListUsers(userRepo))

			protected.GET("/services", handler.ListServices(gatewayService))
			protected.GET("/services/:id", handler.GetService(gatewayService))
			protected.GET("/services/:id/impact", handler.ServiceImpact(gatewayService))
			protected.GET("/services/:id/effective-policies", handler.GetServiceEffectivePolicies(gatewayService))
			protected.GET("/upstreams/capabilities", handler.GetGatewayUpstreamCapabilities())
			protected.GET("/upstreams", handler.ListGatewayUpstreams(gatewayService))
			protected.GET("/upstreams/:id", handler.GetGatewayUpstream(gatewayService))
			protected.GET("/upstreams/:id/targets", handler.ListGatewayTargets(gatewayService))
			protected.GET("/upstreams/:id/health", handler.GetGatewayUpstreamHealth(gatewayService))
			protected.GET("/upstreams/:id/metrics", handler.GetGatewayUpstreamMetrics(gatewayService))
			protected.GET("/routes", handler.ListRoutes(gatewayService))
			protected.GET("/plugins", handler.ListPlugins(gatewayService))

			protected.GET("/config/versions", handler.ListConfigVersions(configService))
			protected.GET("/config/versions/:id", handler.GetConfigVersion(configService))
			protected.POST("/config/publish/preview", handler.PreviewPublish(configService))
			protected.POST("/config/rollback/preview", handler.PreviewRollback(configService))
			protected.POST("/config/validate", handler.ValidateConfig(configService))
			protected.POST("/config/diff", handler.DiffConfig(configService))
			protected.GET("/config/drift", handler.DetectDrift(configService))
			protected.GET("/deployments", handler.ListDeployments(configService))
			protected.GET("/deployments/:id", handler.GetDeployment(configService))
			protected.POST("/deployments/:id/verify", handler.VerifyDeployment(configService))
			protected.GET("/release-policy", handler.GetReleasePolicy(configService))
			protected.GET("/release-approvals", handler.ListReleaseApprovals(configService))

			protected.GET("/credentials", handler.ListCredentials(credentialService))
			protected.GET("/apps", handler.ListApps(appService))
			protected.GET("/apps/:id", handler.GetApp(appService))
			protected.GET("/apps/:id/subscriptions", handler.ListAppSubscriptions(subscriptionService))
			protected.GET("/subscriptions", handler.ListSubscriptions(subscriptionService))
			protected.GET("/subscriptions/enforcement", handler.GetSubscriptionEnforcement(subscriptionService))
			protected.GET("/subscriptions/:id", handler.GetSubscription(subscriptionService))
			protected.GET("/apis/:id/subscriptions", handler.ListAPISubscriptions(subscriptionService))

			protected.GET("/mcp/capabilities", handler.GetMCPCapabilities())
			protected.GET("/mcp/servers", handler.ListMCPServers(mcpService))
			protected.GET("/mcp/servers/:id", handler.GetMCPServer(mcpService))
			protected.GET("/mcp/servers/:id/tools", handler.ListMCPTools(mcpService))
			protected.GET("/mcp/servers/:id/resources", handler.ListMCPResources(mcpService))
			protected.GET("/mcp/servers/:id/prompts", handler.ListMCPPrompts(mcpService))
			protected.GET("/mcp/servers/:id/upstreams", handler.ListMCPServerUpstreams(mcpService))
			protected.GET("/mcp/servers/:id/effective-policies", handler.GetMCPEffectivePolicies(mcpService))
			protected.GET("/mcp/upstreams", handler.ListMCPUpstreams(mcpService))
			protected.GET("/mcp/upstreams/:id", handler.GetMCPUpstream(mcpService))
			protected.GET("/mcp/consumers", handler.ListMCPConsumers(mcpConsumerService))
			protected.GET("/mcp/consumers/:id", handler.GetMCPConsumer(mcpConsumerService))
			protected.GET("/mcp/consumers/:id/grants", handler.ListMCPConsumerGrants(mcpConsumerService))
			protected.GET("/mcp/servers/:id/client-config", handler.GetMCPClientConfig(mcpConsumerService))
			protected.GET("/mcp/servers/:id/tool-auth", handler.GetMCPToolAuth(mcpConsumerService))

			protected.GET("/apis", handler.ListAPICatalog(apiCatalogService))
			protected.GET("/apis/:id", handler.GetAPICatalog(apiCatalogService))
			protected.GET("/apis/:id/definitions", handler.ListAPIDefinitions(apiCatalogService))
			protected.GET("/apis/:id/definitions/:definition_id", handler.GetAPIDefinition(apiCatalogService))
			protected.GET("/apis/:id/definitions/:definition_id/openapi", handler.GetAPIOpenAPI(apiCatalogService))
			protected.GET("/apis/:id/mappings", handler.ListAPIMappings(apiCatalogService))
			protected.GET("/apis/:id/publish-history", handler.GetAPIPublishHistory(apiCatalogService))
			protected.GET("/apis/:id/traffic", handler.GetAPITraffic(apiCatalogService))
			protected.GET("/apis/:id/effective-policies", handler.GetAPIEffectivePolicies(apiCatalogService))

			mutate := protected.Group("")
			mutate.Use(middleware.RequireWriter())
			mutate.POST("/debug/request", handler.DebugRequest(debugService))
			mutate.POST("/mcp/servers", handler.CreateMCPServer(mcpService))
			mutate.PUT("/mcp/servers/:id", handler.UpdateMCPServer(mcpService))
			mutate.DELETE("/mcp/servers/:id", handler.DeleteMCPServer(mcpService))
			mutate.POST("/mcp/servers/:id/tools", handler.CreateMCPTool(mcpService))
			mutate.PUT("/mcp/servers/:id/tools/:tool_id", handler.UpdateMCPTool(mcpService))
			mutate.DELETE("/mcp/servers/:id/tools/:tool_id", handler.DeleteMCPTool(mcpService))
			mutate.POST("/mcp/servers/:id/resources", handler.CreateMCPResource(mcpService))
			mutate.PUT("/mcp/servers/:id/resources/:resource_id", handler.UpdateMCPResource(mcpService))
			mutate.DELETE("/mcp/servers/:id/resources/:resource_id", handler.DeleteMCPResource(mcpService))
			mutate.POST("/mcp/servers/:id/prompts", handler.CreateMCPPrompt(mcpService))
			mutate.PUT("/mcp/servers/:id/prompts/:prompt_id", handler.UpdateMCPPrompt(mcpService))
			mutate.DELETE("/mcp/servers/:id/prompts/:prompt_id", handler.DeleteMCPPrompt(mcpService))
			mutate.POST("/mcp/servers/:id/upstreams", handler.AttachMCPUpstream(mcpService))
			mutate.DELETE("/mcp/servers/:id/upstreams/:binding_id", handler.DetachMCPUpstream(mcpService))
			mutate.POST("/mcp/servers/:id/test", handler.TestMCPServer(mcpService, mcpRuntime))
			mutate.POST("/mcp/consumers", handler.CreateMCPConsumer(mcpConsumerService))
			mutate.PUT("/mcp/consumers/:id", handler.UpdateMCPConsumer(mcpConsumerService))
			mutate.DELETE("/mcp/consumers/:id", handler.DeleteMCPConsumer(mcpConsumerService))
			mutate.POST("/mcp/consumers/:id/credentials", handler.IssueMCPConsumerCredential(mcpConsumerService, credentialService))
			mutate.PUT("/mcp/consumers/:id/grants", handler.ReplaceMCPConsumerGrants(mcpConsumerService))
			mutate.PUT("/mcp/servers/:id/tool-auth", handler.UpdateMCPToolAuth(mcpConsumerService))
			mutate.POST("/config/import", handler.ImportConfig(configService))
			mutate.PUT("/tenants/:id/quota", middleware.RequireRole("platform_admin"), handler.UpdateQuota(tenantService, gatewayService))
			mutate.PUT("/routes/:id/rate-limit", handler.SetRateLimit(gatewayService))
			mutate.POST("/environments/sync", handler.SyncEnvironment(configService))
			mutate.POST("/alert-rules", handler.CreateAlert(alertService))
			mutate.PUT("/alert-rules/:id", handler.UpdateAlert(alertService))
			mutate.DELETE("/alert-rules/:id", handler.DeleteAlert(alertService))
			mutate.POST("/users", middleware.RequireRole("platform_admin", "tenant_admin"), handler.CreateUser(authService))
			mutate.POST("/services", handler.CreateService(gatewayService))
			mutate.PUT("/services/:id", handler.UpdateService(gatewayService))
			mutate.DELETE("/services/:id", handler.DeleteService(gatewayService))
			mutate.POST("/services/:id/upstream", handler.AttachServiceUpstream(gatewayService))
			mutate.DELETE("/services/:id/upstream", handler.DetachServiceUpstream(gatewayService))
			mutate.POST("/services/:id/load-balance", handler.EnableServiceLoadBalance(gatewayService))
			mutate.POST("/upstreams", handler.CreateGatewayUpstream(gatewayService))
			mutate.PUT("/upstreams/:id", handler.UpdateGatewayUpstream(gatewayService))
			mutate.DELETE("/upstreams/:id", handler.DeleteGatewayUpstream(gatewayService))
			mutate.POST("/upstreams/:id/targets", handler.CreateGatewayTarget(gatewayService))
			mutate.PUT("/upstreams/:id/targets/:target_id", handler.UpdateGatewayTarget(gatewayService))
			mutate.DELETE("/upstreams/:id/targets/:target_id", handler.DeleteGatewayTarget(gatewayService))
			mutate.PUT("/upstreams/:id/health-check", handler.UpdateGatewayHealthCheck(gatewayService))
			mutate.PUT("/upstreams/:id/failover-policy", handler.UpdateGatewayFailoverPolicy(gatewayService))
			mutate.POST("/upstreams/:id/validate", handler.ValidateGatewayUpstream(gatewayService))
			mutate.POST("/routes", handler.CreateRoute(gatewayService))
			mutate.POST("/routes/import/preview", handler.PreviewOpenAPIImport(configService))
			mutate.POST("/routes/import", handler.ImportOpenAPI(configService, apiCatalogService))
			mutate.POST("/apis", handler.CreateAPICatalog(apiCatalogService))
			mutate.PUT("/apis/:id", handler.UpdateAPICatalog(apiCatalogService))
			mutate.DELETE("/apis/:id", handler.DeleteAPICatalog(apiCatalogService))
			mutate.POST("/apis/:id/definitions", handler.CreateAPIDefinition(apiCatalogService))
			mutate.PUT("/apis/:id/definitions/:definition_id", handler.UpdateAPIDefinition(apiCatalogService))
			mutate.DELETE("/apis/:id/definitions/:definition_id", handler.DeleteAPIDefinition(apiCatalogService))
			mutate.PUT("/apis/:id/definitions/:definition_id/openapi", handler.PutAPIOpenAPI(apiCatalogService))
			mutate.DELETE("/apis/:id/definitions/:definition_id/openapi", handler.DeleteAPIOpenAPI(apiCatalogService))
			mutate.POST("/apis/:id/mappings", handler.CreateAPIMapping(apiCatalogService))
			mutate.DELETE("/apis/:id/mappings/:mapping_id", handler.DeleteAPIMapping(apiCatalogService))
			mutate.PUT("/routes/:id", handler.UpdateRoute(gatewayService))
			mutate.DELETE("/routes/:id", handler.DeleteRoute(gatewayService))
			mutate.POST("/plugins", handler.CreatePlugin(gatewayService))
			mutate.PUT("/plugins/:id", handler.UpdatePlugin(gatewayService))
			mutate.DELETE("/plugins/:id", handler.DeletePlugin(gatewayService))
			mutate.POST("/config/publish", handler.PublishConfig(configService))
			mutate.POST("/config/rollback", handler.RollbackConfig(configService))
			mutate.POST("/config/deploy", handler.DeployConfig(configService))
			mutate.POST("/config/reconcile", handler.ReconcileConfig(configService))
			mutate.POST("/deployments/:id/retry", handler.RetryDeployment(configService))
			mutate.PUT("/release-policy", handler.UpdateReleasePolicy(configService))
			mutate.POST("/release-approvals", handler.RequestReleaseApproval(configService))
			mutate.POST("/release-approvals/:id/approve", handler.ApproveRelease(configService))
			mutate.POST("/release-approvals/:id/reject", handler.RejectRelease(configService))
			mutate.POST("/credentials", handler.CreateCredential(credentialService))
			mutate.POST("/credentials/:id/rotate", handler.RotateCredential(credentialService))
			mutate.POST("/credentials/:id/revoke", handler.RevokeCredential(credentialService))
			mutate.POST("/apps", handler.CreateApp(appService))
			mutate.PUT("/apps/:id", handler.UpdateApp(appService))
			mutate.DELETE("/apps/:id", handler.DeleteApp(appService))
			mutate.POST("/subscriptions", handler.CreateSubscription(subscriptionService))
			mutate.PUT("/subscriptions/:id", handler.UpdateSubscription(subscriptionService))
			mutate.DELETE("/subscriptions/:id", handler.DeleteSubscription(subscriptionService))
			mutate.POST("/apis/:id/subscriptions", handler.CreateAPISubscription(subscriptionService))
		}
	}

	r.GET("/healthz", handler.Healthz())
	r.GET("/readyz", handler.Readyz(db, redisClient, kongClient))
	// Built-in MCP Streamable HTTP runtime. Kong injects X-MCP-Runtime-Secret so
	// callers cannot skip gateway auth/rate-limit by posting to the backend directly.
	runtimeSecrets := cfg.MCPRuntimeSecrets()
	r.POST("/mcp/runtime/:server_id", handler.MCPRuntimePOST(mcpRuntime, runtimeSecrets...))
	r.GET("/mcp/runtime/:server_id", handler.MCPRuntimeGET(mcpRuntime, runtimeSecrets...))
	r.DELETE("/mcp/runtime/:server_id", handler.MCPRuntimeDELETE(mcpRuntime, runtimeSecrets...))

	runCtx, stopAlerts := context.WithCancel(context.Background())
	defer stopAlerts()
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				if err := alertService.EvaluateAll(runCtx); err != nil {
					log.Printf("alert evaluation: %v", err)
				}
				if err := requestLogService.PurgeExpired(runCtx); err != nil {
					log.Printf("request log retention: %v", err)
				}
			}
		}
	}()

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

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	stopAlerts()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatal("server shutdown: ", err)
	}
	log.Print("server exited")
}
