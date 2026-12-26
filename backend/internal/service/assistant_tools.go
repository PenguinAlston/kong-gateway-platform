package service

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/llm"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

var secretPattern = regexp.MustCompile(`(?i)(api[_-]?key|secret|password|token|authorization)\s*[:=]\s*\S+`)

// AssistantSession is the signed-in console context for one assistant turn.
type AssistantSession struct {
	UserID      string
	Username    string
	Role        string
	TenantID    string
	Environment string
	Path        string
	CanWrite    bool
	AllTenants  bool
}

// AssistantRuntime executes assistant tools against existing platform services.
type AssistantRuntime struct {
	Gateway     *GatewayService
	MCP         *MCPService
	MCPConsumer *MCPConsumerService
	Catalog     *APICatalogService
	Credentials *CredentialService
	Apps        *AppService
	Config      *ConfigService
	Alerts      *AlertService
	Audit       *AuditService
	Tenants     *TenantService
	Store       AssistantStore
}

type toolOutcome struct {
	Result     any
	SecretOnce string
	Preview    map[string]any
}

func (r *AssistantRuntime) Specs() []llm.Tool {
	object := func(props map[string]any, required ...string) map[string]any {
		schema := map[string]any{"type": "object", "properties": props}
		if len(required) > 0 {
			schema["required"] = required
		}
		return schema
	}
	str := map[string]any{"type": "string"}
	num := map[string]any{"type": "number"}
	boolean := map[string]any{"type": "boolean"}
	arr := map[string]any{"type": "array", "items": str}
	tool := func(name, desc string, params map[string]any) llm.Tool {
		return llm.Tool{Type: "function", Function: llm.ToolFunction{Name: name, Description: desc, Parameters: params}}
	}
	return []llm.Tool{
		tool("search_config", "Search APIs, services, routes, plugins, MCP servers, apps, and credentials by name.", object(map[string]any{"query": str}, "query")),
		tool("list_apis", "List API catalog entries in the current environment.", object(map[string]any{})),
		tool("get_api", "Get one API catalog entry with definitions and mappings.", object(map[string]any{"id": str}, "id")),
		tool("list_services", "List gateway services.", object(map[string]any{})),
		tool("get_service", "Get one service.", object(map[string]any{"id": str}, "id")),
		tool("list_routes", "List routes.", object(map[string]any{})),
		tool("list_plugins", "List plugins.", object(map[string]any{})),
		tool("list_upstreams", "List gateway upstreams.", object(map[string]any{})),
		tool("list_mcp_servers", "List MCP gateway servers.", object(map[string]any{})),
		tool("get_mcp_server", "Get one MCP server.", object(map[string]any{"id": str}, "id")),
		tool("list_mcp_tools", "List tools on an MCP server.", object(map[string]any{"server_id": str}, "server_id")),
		tool("list_mcp_consumers", "List MCP consumers.", object(map[string]any{})),
		tool("list_apps", "List consumer apps.", object(map[string]any{})),
		tool("list_credentials", "List credential metadata. Secrets are never returned.", object(map[string]any{})),
		tool("list_deployments", "List deployments.", object(map[string]any{})),
		tool("list_config_versions", "List config revisions.", object(map[string]any{})),
		tool("detect_drift", "Read-only drift report against the default cluster.", object(map[string]any{})),
		tool("list_alerts", "List alert rules.", object(map[string]any{})),
		tool("list_audit_logs", "List recent audit logs.", object(map[string]any{"limit": num})),
		tool("list_tenants", "List tenants. Platform admin only.", object(map[string]any{})),
		tool("get_mcp_capabilities", "Read the MCP capability matrix.", object(map[string]any{})),
		tool("list_memories", "List saved assistant memories for this user and tenant.", object(map[string]any{})),
		tool("remember", "Save a non-secret preference or naming habit for later conversations.", object(map[string]any{"content": str, "kind": str}, "content")),
		tool("forget_memory", "Delete one saved memory.", object(map[string]any{"id": str}, "id")),
		tool("create_api", "Create an API: service, route, optional rate limit, optional catalog mapping, optional credential.", object(map[string]any{
			"name": str, "protocol": str, "host": str, "port": num, "path": str,
			"route_name": str, "route_path": str, "methods": arr, "strip_path": boolean,
			"auth": str, "rate_second": num,
		}, "name", "host", "route_path")),
		tool("create_service", "Create a gateway service.", object(map[string]any{"name": str, "protocol": str, "host": str, "port": num, "path": str}, "name", "host")),
		tool("update_service", "Update a gateway service.", object(map[string]any{"id": str, "name": str, "protocol": str, "host": str, "port": num, "path": str}, "id")),
		tool("delete_service", "Delete a gateway service.", object(map[string]any{"id": str}, "id")),
		tool("create_route", "Create a route on a service.", object(map[string]any{"service_id": str, "name": str, "paths": arr, "methods": arr, "strip_path": boolean}, "service_id", "name", "paths")),
		tool("update_route", "Update a route.", object(map[string]any{"id": str, "name": str, "paths": arr, "methods": arr, "strip_path": boolean}, "id")),
		tool("delete_route", "Delete a route.", object(map[string]any{"id": str}, "id")),
		tool("set_rate_limit", "Set route rate limit.", object(map[string]any{"route_id": str, "second": num, "minute": num}, "route_id")),
		tool("create_plugin", "Create a plugin on a service, route, or consumer.", object(map[string]any{"name": str, "plugin_name": str, "service_id": str, "route_id": str, "consumer_id": str, "config": map[string]any{"type": "object"}}, "plugin_name")),
		tool("update_plugin", "Update a plugin.", object(map[string]any{"id": str, "config": map[string]any{"type": "object"}, "enabled": boolean}, "id")),
		tool("delete_plugin", "Delete a plugin.", object(map[string]any{"id": str}, "id")),
		tool("create_upstream", "Create a gateway upstream.", object(map[string]any{"name": str, "algorithm": str}, "name")),
		tool("create_mcp_server", "Create an MCP gateway server.", object(map[string]any{
			"name": str, "slug": str, "mode": str, "transport": str, "upstream_url": str,
			"gateway_path": str, "auth_type": str, "description": str,
		}, "name", "mode")),
		tool("update_mcp_server", "Update an MCP gateway server.", object(map[string]any{"id": str, "name": str, "auth_type": str, "upstream_url": str, "gateway_path": str}, "id")),
		tool("delete_mcp_server", "Delete an MCP gateway server.", object(map[string]any{"id": str}, "id")),
		tool("create_mcp_tool", "Create a REST adapter MCP tool.", object(map[string]any{
			"server_id": str, "name": str, "description": str, "http_method": str, "path_template": str, "service_id": str, "route_id": str,
		}, "server_id", "name", "http_method", "path_template")),
		tool("create_mcp_consumer", "Create an MCP consumer.", object(map[string]any{"name": str, "slug": str, "app_id": str, "description": str}, "name")),
		tool("create_app", "Create a consumer app.", object(map[string]any{"name": str, "slug": str, "description": str}, "name")),
		tool("issue_credential", "Issue an API key or JWT. The secret is shown once in the console and never stored in memory.", object(map[string]any{"name": str, "type": str, "app_id": str}, "name")),
		tool("rotate_credential", "Rotate a credential. The new secret is shown once.", object(map[string]any{"id": str}, "id")),
		tool("revoke_credential", "Revoke a credential immediately.", object(map[string]any{"id": str}, "id")),
		tool("validate_config", "Validate desired configuration.", object(map[string]any{})),
		tool("deploy_config", "Publish desired configuration. prod requires confirmation and existing approval rules.", object(map[string]any{"summary": str})),
		tool("rollback_config", "Roll back to a successful revision.", object(map[string]any{"version_id": str}, "version_id")),
		tool("reconcile_config", "Re-apply the last successful revision.", object(map[string]any{})),
		tool("create_alert", "Create an alert rule.", object(map[string]any{"name": str, "metric": str, "threshold": num, "window_minutes": num, "webhook_url": str}, "name", "metric", "threshold")),
	}
}

func (r *AssistantRuntime) IsWrite(name string) bool {
	switch name {
	case "search_config", "list_apis", "get_api", "list_services", "get_service", "list_routes", "list_plugins",
		"list_upstreams", "list_mcp_servers", "get_mcp_server", "list_mcp_tools", "list_mcp_consumers",
		"list_apps", "list_credentials", "list_deployments", "list_config_versions", "detect_drift",
		"list_alerts", "list_audit_logs", "list_tenants", "get_mcp_capabilities", "list_memories", "validate_config":
		return false
	default:
		return true
	}
}

func (r *AssistantRuntime) Preview(ctx context.Context, session AssistantSession, name, rawArgs string) (map[string]any, error) {
	args := parseArgs(rawArgs)
	preview := map[string]any{
		"tool":        name,
		"environment": session.Environment,
		"tenant_id":   session.TenantID,
		"arguments":   redactValue(args),
		"write":       r.IsWrite(name),
	}
	if session.Environment == "prod" {
		preview["effect"] = "prod 保存只写期望配置；deploy_config 才会发布。凭证变更仍立即生效。"
	} else {
		preview["effect"] = "dev / staging 保存后立即生效。凭证变更始终立即生效。"
	}
	if name == "deploy_config" {
		preview["effect"] = "将校验并发布当前期望配置。若开启审批，仍需另一位审批人。"
	}
	if strings.Contains(name, "credential") {
		preview["secret_policy"] = "密钥只在确认后展示一次，不会写入对话记忆。"
	}
	_ = ctx
	return preview, nil
}

func (r *AssistantRuntime) Execute(ctx context.Context, session AssistantSession, name, rawArgs string) (toolOutcome, error) {
	if r.IsWrite(name) && !session.CanWrite {
		return toolOutcome{}, fmt.Errorf("%w: write access required", ErrForbidden)
	}
	args := parseArgs(rawArgs)
	switch name {
	case "search_config":
		return r.searchConfig(ctx, session, argString(args, "query"))
	case "list_apis":
		return r.listAPIs(ctx, session)
	case "get_api":
		item, err := r.Catalog.Get(ctx, argString(args, "id"), session.TenantID)
		return toolOutcome{Result: item}, err
	case "list_services":
		return r.listServices(ctx, session)
	case "get_service":
		item, err := r.Gateway.GetService(ctx, argString(args, "id"), session.TenantID)
		return toolOutcome{Result: item}, err
	case "list_routes":
		return r.listRoutes(ctx, session)
	case "list_plugins":
		return r.listPlugins(ctx, session)
	case "list_upstreams":
		return r.listUpstreams(ctx, session)
	case "list_mcp_servers":
		return r.listMCPServers(ctx, session)
	case "get_mcp_server":
		item, err := r.MCP.GetServer(ctx, argString(args, "id"), session.TenantID)
		return toolOutcome{Result: item}, err
	case "list_mcp_tools":
		items, err := r.MCP.ListTools(ctx, argString(args, "server_id"), session.TenantID)
		return toolOutcome{Result: items}, err
	case "list_mcp_consumers":
		return r.listMCPConsumers(ctx, session)
	case "list_apps":
		return r.listApps(ctx, session)
	case "list_credentials":
		return r.listCredentials(ctx, session)
	case "list_deployments":
		return r.listDeployments(ctx, session)
	case "list_config_versions":
		return r.listVersions(ctx, session)
	case "detect_drift":
		if session.TenantID == "" {
			return toolOutcome{}, fmt.Errorf("%w: tenant required", ErrInvalid)
		}
		item, err := r.Config.DetectDrift(ctx, session.TenantID, session.Environment)
		return toolOutcome{Result: item}, err
	case "list_alerts":
		return r.listAlerts(ctx, session)
	case "list_audit_logs":
		return r.listAudit(ctx, session, argInt(args, "limit", 20))
	case "list_tenants":
		if session.Role != "platform_admin" {
			return toolOutcome{}, ErrForbidden
		}
		items, err := r.Tenants.List(ctx)
		return toolOutcome{Result: items}, err
	case "get_mcp_capabilities":
		return toolOutcome{Result: MCPCapabilities()}, nil
	case "list_memories":
		items, err := r.Store.ListMemories(ctx, session.UserID, session.TenantID)
		return toolOutcome{Result: items}, err
	case "remember":
		return r.remember(ctx, session, argString(args, "content"), argString(args, "kind"))
	case "forget_memory":
		err := r.Store.DeleteMemory(ctx, argString(args, "id"), session.UserID)
		return toolOutcome{Result: map[string]string{"status": "deleted"}}, err
	case "create_api":
		return r.createAPI(ctx, session, args)
	case "create_service":
		return r.createService(ctx, session, args)
	case "update_service":
		return r.updateService(ctx, session, args)
	case "delete_service":
		err := r.Gateway.DeleteService(ctx, argString(args, "id"), session.TenantID)
		return toolOutcome{Result: map[string]string{"status": "deleted"}}, err
	case "create_route":
		return r.createRoute(ctx, session, args)
	case "update_route":
		return r.updateRoute(ctx, session, args)
	case "delete_route":
		err := r.Gateway.DeleteRoute(ctx, argString(args, "id"), session.TenantID)
		return toolOutcome{Result: map[string]string{"status": "deleted"}}, err
	case "set_rate_limit":
		err := r.Gateway.SetRouteRateLimit(ctx, argString(args, "route_id"), session.TenantID, argInt(args, "second", 0), argInt(args, "minute", 0))
		return toolOutcome{Result: map[string]string{"status": "updated"}}, err
	case "create_plugin":
		return r.createPlugin(ctx, session, args)
	case "update_plugin":
		return r.updatePlugin(ctx, session, args)
	case "delete_plugin":
		err := r.Gateway.DeletePlugin(ctx, argString(args, "id"), session.TenantID)
		return toolOutcome{Result: map[string]string{"status": "deleted"}}, err
	case "create_upstream":
		return r.createUpstream(ctx, session, args)
	case "create_mcp_server":
		return r.createMCPServer(ctx, session, args)
	case "update_mcp_server":
		return r.updateMCPServer(ctx, session, args)
	case "delete_mcp_server":
		err := r.MCP.DeleteServer(ctx, argString(args, "id"), session.TenantID)
		return toolOutcome{Result: map[string]string{"status": "deleted"}}, err
	case "create_mcp_tool":
		return r.createMCPTool(ctx, session, args)
	case "create_mcp_consumer":
		return r.createMCPConsumer(ctx, session, args)
	case "create_app":
		return r.createApp(ctx, session, args)
	case "issue_credential":
		return r.issueCredential(ctx, session, args)
	case "rotate_credential":
		issued, err := r.Credentials.Rotate(ctx, argString(args, "id"), session.TenantID, session.UserID)
		if err != nil {
			return toolOutcome{}, err
		}
		return credentialOutcome(issued), nil
	case "revoke_credential":
		err := r.Credentials.Revoke(ctx, argString(args, "id"), session.TenantID)
		return toolOutcome{Result: map[string]string{"status": "revoked"}}, err
	case "validate_config":
		item, err := r.Config.Validate(ctx, session.TenantID, session.TenantID, session.Environment, "")
		return toolOutcome{Result: item}, err
	case "deploy_config":
		item, err := r.Config.Deploy(ctx, session.TenantID, session.Environment, session.UserID, argString(args, "summary"))
		return toolOutcome{Result: item}, err
	case "rollback_config":
		item, err := r.Config.Rollback(ctx, session.TenantID, argString(args, "version_id"), session.UserID)
		return toolOutcome{Result: item}, err
	case "reconcile_config":
		item, err := r.Config.ReconcileCluster(ctx, session.TenantID, session.Environment, session.UserID)
		return toolOutcome{Result: item}, err
	case "create_alert":
		return r.createAlert(ctx, session, args)
	default:
		return toolOutcome{}, fmt.Errorf("%w: unknown tool %s", ErrInvalid, name)
	}
}

func (r *AssistantRuntime) searchConfig(ctx context.Context, session AssistantSession, query string) (toolOutcome, error) {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return toolOutcome{}, fmt.Errorf("%w: query is required", ErrInvalid)
	}
	apis, err := r.listAPIs(ctx, session)
	if err != nil {
		return toolOutcome{}, err
	}
	services, err := r.listServices(ctx, session)
	if err != nil {
		return toolOutcome{}, err
	}
	routes, err := r.listRoutes(ctx, session)
	if err != nil {
		return toolOutcome{}, err
	}
	mcp, err := r.listMCPServers(ctx, session)
	if err != nil {
		return toolOutcome{}, err
	}
	return toolOutcome{Result: map[string]any{
		"apis":        filterNamed(apis.Result, query),
		"services":    filterNamed(services.Result, query),
		"routes":      filterNamed(routes.Result, query),
		"mcp_servers": filterNamed(mcp.Result, query),
	}}, nil
}

func (r *AssistantRuntime) listAPIs(ctx context.Context, session AssistantSession) (toolOutcome, error) {
	var (
		items []model.APICatalog
		err   error
	)
	if session.AllTenants {
		items, err = r.Catalog.ListAll(ctx, session.Environment)
	} else {
		items, err = r.Catalog.List(ctx, session.TenantID, session.Environment)
	}
	return toolOutcome{Result: items}, err
}

func (r *AssistantRuntime) listServices(ctx context.Context, session AssistantSession) (toolOutcome, error) {
	var (
		items []model.Service
		err   error
	)
	if session.AllTenants {
		items, err = r.Gateway.ListAllServices(ctx, session.Environment)
	} else {
		items, err = r.Gateway.ListServices(ctx, session.TenantID, session.Environment)
	}
	return toolOutcome{Result: items}, err
}

func (r *AssistantRuntime) listRoutes(ctx context.Context, session AssistantSession) (toolOutcome, error) {
	var (
		items []model.Route
		err   error
	)
	if session.AllTenants {
		items, err = r.Gateway.ListAllRoutes(ctx, session.Environment)
	} else {
		items, err = r.Gateway.ListRoutes(ctx, session.TenantID, session.Environment)
	}
	return toolOutcome{Result: items}, err
}

func (r *AssistantRuntime) listPlugins(ctx context.Context, session AssistantSession) (toolOutcome, error) {
	var (
		items []model.Plugin
		err   error
	)
	if session.AllTenants {
		items, err = r.Gateway.ListAllPlugins(ctx, session.Environment)
	} else {
		items, err = r.Gateway.ListPlugins(ctx, session.TenantID, session.Environment)
	}
	return toolOutcome{Result: items}, err
}

func (r *AssistantRuntime) listUpstreams(ctx context.Context, session AssistantSession) (toolOutcome, error) {
	var (
		items []model.GatewayUpstream
		err   error
	)
	if session.AllTenants {
		items, err = r.Gateway.ListAllGatewayUpstreams(ctx, session.Environment)
	} else {
		items, err = r.Gateway.ListGatewayUpstreams(ctx, session.TenantID, session.Environment)
	}
	return toolOutcome{Result: items}, err
}

func (r *AssistantRuntime) listMCPServers(ctx context.Context, session AssistantSession) (toolOutcome, error) {
	var (
		items []model.MCPServer
		err   error
	)
	if session.AllTenants {
		items, err = r.MCP.ListAllServers(ctx, session.Environment)
	} else {
		items, err = r.MCP.ListServers(ctx, session.TenantID, session.Environment)
	}
	return toolOutcome{Result: items}, err
}

func (r *AssistantRuntime) listMCPConsumers(ctx context.Context, session AssistantSession) (toolOutcome, error) {
	var (
		items []model.MCPConsumer
		err   error
	)
	if session.AllTenants {
		items, err = r.MCPConsumer.ListAll(ctx)
	} else {
		items, err = r.MCPConsumer.List(ctx, session.TenantID)
	}
	return toolOutcome{Result: items}, err
}

func (r *AssistantRuntime) listApps(ctx context.Context, session AssistantSession) (toolOutcome, error) {
	var (
		items []model.ConsumerApp
		err   error
	)
	if session.AllTenants {
		items, err = r.Apps.ListAll(ctx)
	} else {
		items, err = r.Apps.List(ctx, session.TenantID)
	}
	return toolOutcome{Result: items}, err
}

func (r *AssistantRuntime) listCredentials(ctx context.Context, session AssistantSession) (toolOutcome, error) {
	var (
		items []model.Credential
		err   error
	)
	if session.AllTenants {
		items, err = r.Credentials.ListAll(ctx)
	} else {
		items, err = r.Credentials.List(ctx, session.TenantID)
	}
	return toolOutcome{Result: items}, err
}

func (r *AssistantRuntime) listDeployments(ctx context.Context, session AssistantSession) (toolOutcome, error) {
	if session.AllTenants {
		items, err := r.Config.ListAllDeployments(ctx, session.Environment)
		return toolOutcome{Result: items}, err
	}
	items, err := r.Config.ListDeployments(ctx, session.TenantID, session.Environment)
	return toolOutcome{Result: items}, err
}

func (r *AssistantRuntime) listVersions(ctx context.Context, session AssistantSession) (toolOutcome, error) {
	if session.AllTenants {
		items, err := r.Config.ListAll(ctx, session.Environment)
		return toolOutcome{Result: items}, err
	}
	items, err := r.Config.List(ctx, session.TenantID, session.Environment)
	return toolOutcome{Result: items}, err
}

func (r *AssistantRuntime) listAlerts(ctx context.Context, session AssistantSession) (toolOutcome, error) {
	if session.AllTenants {
		items, err := r.Alerts.ListAll(ctx)
		return toolOutcome{Result: items}, err
	}
	items, err := r.Alerts.List(ctx, session.TenantID)
	return toolOutcome{Result: items}, err
}

func (r *AssistantRuntime) listAudit(ctx context.Context, session AssistantSession, limit int) (toolOutcome, error) {
	filter := model.AuditFilter{TenantID: session.TenantID, Limit: limit}
	if session.AllTenants {
		filter.AllTenants = true
	}
	items, err := r.Audit.List(ctx, filter)
	return toolOutcome{Result: items}, err
}

func (r *AssistantRuntime) remember(ctx context.Context, session AssistantSession, content, kind string) (toolOutcome, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return toolOutcome{}, fmt.Errorf("%w: content is required", ErrInvalid)
	}
	if ContainsSecret(content) {
		return toolOutcome{}, fmt.Errorf("%w: memories cannot store secrets", ErrInvalid)
	}
	if kind == "" {
		kind = "preference"
	}
	item := &model.AssistantMemory{UserID: session.UserID, TenantID: session.TenantID, Kind: kind, Content: content}
	if err := r.Store.CreateMemory(ctx, item); err != nil {
		return toolOutcome{}, err
	}
	return toolOutcome{Result: item}, nil
}

func (r *AssistantRuntime) createAPI(ctx context.Context, session AssistantSession, args map[string]any) (toolOutcome, error) {
	name := argString(args, "name")
	host := argString(args, "host")
	routePath := argString(args, "route_path")
	if name == "" || host == "" || routePath == "" {
		return toolOutcome{}, fmt.Errorf("%w: name, host, and route_path are required", ErrInvalid)
	}
	protocol := argString(args, "protocol")
	if protocol == "" {
		protocol = "http"
	}
	port := argInt(args, "port", 80)
	svc := &model.Service{
		TenantID: session.TenantID, Name: name, Protocol: protocol, Host: host, Port: port,
		Path: defaultString(argString(args, "path"), "/"), Environment: session.Environment, Status: "active",
	}
	if err := r.Gateway.CreateService(ctx, svc); err != nil {
		return toolOutcome{}, err
	}
	routeName := defaultString(argString(args, "route_name"), name+"-api")
	route := &model.Route{TenantID: session.TenantID, ServiceID: svc.ID, Name: routeName, Environment: session.Environment, Status: "active"}
	methods := argStrings(args, "methods")
	if err := r.Gateway.CreateRoute(ctx, route, []string{routePath}, methods); err != nil {
		return toolOutcome{}, err
	}
	if rate := argInt(args, "rate_second", 0); rate > 0 {
		if err := r.Gateway.SetRouteRateLimit(ctx, route.ID, session.TenantID, rate, 0); err != nil {
			return toolOutcome{}, err
		}
	}
	result := map[string]any{"service": svc, "route": route}
	secret := ""
	auth := argString(args, "auth")
	if auth == "api_key" || auth == "jwt" {
		issued, err := r.Credentials.CreateForApp(ctx, session.TenantID, "", name+"-default", auth, session.UserID, nil)
		if err != nil {
			return toolOutcome{}, err
		}
		secret = issued.Secret
		result["credential"] = redactCredential(issued)
	}
	catalog, err := r.Catalog.Create(ctx, &model.APICatalog{
		TenantID: session.TenantID, Environment: session.Environment, Name: name, Description: "对外路径 " + routePath,
	}, &model.APIDefinition{Title: name, Description: "对外路径 " + routePath})
	if err == nil && catalog != nil {
		_, _ = r.Catalog.CreateMapping(ctx, catalog.ID, session.TenantID, &model.APIGatewayMapping{ServiceID: svc.ID, RouteID: route.ID})
		result["api"] = catalog
	}
	return toolOutcome{Result: result, SecretOnce: secret}, nil
}

func (r *AssistantRuntime) createService(ctx context.Context, session AssistantSession, args map[string]any) (toolOutcome, error) {
	svc := &model.Service{
		TenantID: session.TenantID, Name: argString(args, "name"), Protocol: defaultString(argString(args, "protocol"), "http"),
		Host: argString(args, "host"), Port: argInt(args, "port", 80), Path: defaultString(argString(args, "path"), "/"),
		Environment: session.Environment, Status: "active",
	}
	if err := r.Gateway.CreateService(ctx, svc); err != nil {
		return toolOutcome{}, err
	}
	return toolOutcome{Result: svc}, nil
}

func (r *AssistantRuntime) updateService(ctx context.Context, session AssistantSession, args map[string]any) (toolOutcome, error) {
	current, err := r.Gateway.GetService(ctx, argString(args, "id"), session.TenantID)
	if err != nil {
		return toolOutcome{}, err
	}
	if v := argString(args, "name"); v != "" {
		current.Name = v
	}
	if v := argString(args, "protocol"); v != "" {
		current.Protocol = v
	}
	if v := argString(args, "host"); v != "" {
		current.Host = v
	}
	if v := argInt(args, "port", 0); v > 0 {
		current.Port = v
	}
	if v := argString(args, "path"); v != "" {
		current.Path = v
	}
	if err := r.Gateway.UpdateService(ctx, current, session.TenantID); err != nil {
		return toolOutcome{}, err
	}
	return toolOutcome{Result: current}, nil
}

func (r *AssistantRuntime) createRoute(ctx context.Context, session AssistantSession, args map[string]any) (toolOutcome, error) {
	route := &model.Route{
		TenantID: session.TenantID, ServiceID: argString(args, "service_id"), Name: argString(args, "name"),
		Environment: session.Environment, Status: "active", StripPath: argBool(args, "strip_path"),
	}
	if err := r.Gateway.CreateRoute(ctx, route, argStrings(args, "paths"), argStrings(args, "methods")); err != nil {
		return toolOutcome{}, err
	}
	return toolOutcome{Result: route}, nil
}

func (r *AssistantRuntime) updateRoute(ctx context.Context, session AssistantSession, args map[string]any) (toolOutcome, error) {
	route := &model.Route{ID: argString(args, "id"), Name: argString(args, "name")}
	var strip *bool
	if _, ok := args["strip_path"]; ok {
		value := argBool(args, "strip_path")
		strip = &value
		route.StripPath = value
	}
	if paths := argStrings(args, "paths"); len(paths) > 0 {
		raw, _ := json.Marshal(paths)
		route.Paths = string(raw)
	}
	if methods := argStrings(args, "methods"); len(methods) > 0 {
		raw, _ := json.Marshal(methods)
		route.Methods = string(raw)
	}
	if err := r.Gateway.UpdateRoute(ctx, route, session.TenantID, strip); err != nil {
		return toolOutcome{}, err
	}
	return toolOutcome{Result: route}, nil
}

func (r *AssistantRuntime) createPlugin(ctx context.Context, session AssistantSession, args map[string]any) (toolOutcome, error) {
	config := "{}"
	if raw, ok := args["config"]; ok {
		encoded, err := json.Marshal(raw)
		if err != nil {
			return toolOutcome{}, err
		}
		config = string(encoded)
	}
	plugin := &model.Plugin{
		TenantID: session.TenantID, Name: defaultString(argString(args, "name"), argString(args, "plugin_name")),
		PluginName: argString(args, "plugin_name"), ServiceID: argString(args, "service_id"), RouteID: argString(args, "route_id"),
		ConsumerID: argString(args, "consumer_id"), Config: config, Enabled: true, Source: "user",
		Environment: session.Environment, Status: "active",
	}
	if err := r.Gateway.CreatePlugin(ctx, plugin); err != nil {
		return toolOutcome{}, err
	}
	return toolOutcome{Result: plugin}, nil
}

func (r *AssistantRuntime) updatePlugin(ctx context.Context, session AssistantSession, args map[string]any) (toolOutcome, error) {
	plugin := &model.Plugin{ID: argString(args, "id")}
	if raw, ok := args["config"]; ok {
		encoded, err := json.Marshal(raw)
		if err != nil {
			return toolOutcome{}, err
		}
		plugin.Config = string(encoded)
	}
	var enabled *bool
	if _, ok := args["enabled"]; ok {
		value := argBool(args, "enabled")
		enabled = &value
	}
	if err := r.Gateway.UpdatePlugin(ctx, plugin, session.TenantID, enabled); err != nil {
		return toolOutcome{}, err
	}
	return toolOutcome{Result: plugin}, nil
}

func (r *AssistantRuntime) createUpstream(ctx context.Context, session AssistantSession, args map[string]any) (toolOutcome, error) {
	item := &model.GatewayUpstream{
		TenantID: session.TenantID, Name: argString(args, "name"), Algorithm: defaultString(argString(args, "algorithm"), "round-robin"),
		Environment: session.Environment, Status: "active",
	}
	if err := r.Gateway.CreateGatewayUpstream(ctx, item); err != nil {
		return toolOutcome{}, err
	}
	return toolOutcome{Result: item}, nil
}

func (r *AssistantRuntime) createMCPServer(ctx context.Context, session AssistantSession, args map[string]any) (toolOutcome, error) {
	server := &model.MCPServer{
		TenantID: session.TenantID, Env: session.Environment, Name: argString(args, "name"), Slug: argString(args, "slug"),
		Description: argString(args, "description"), Mode: argString(args, "mode"),
		Transport: defaultString(argString(args, "transport"), "streamable_http"), UpstreamURL: argString(args, "upstream_url"),
		GatewayPath: argString(args, "gateway_path"), AuthType: defaultString(argString(args, "auth_type"), "none"), Status: "active",
	}
	if err := r.MCP.CreateServer(ctx, server); err != nil {
		return toolOutcome{}, err
	}
	return toolOutcome{Result: server}, nil
}

func (r *AssistantRuntime) updateMCPServer(ctx context.Context, session AssistantSession, args map[string]any) (toolOutcome, error) {
	current, err := r.MCP.GetServer(ctx, argString(args, "id"), session.TenantID)
	if err != nil {
		return toolOutcome{}, err
	}
	if v := argString(args, "name"); v != "" {
		current.Name = v
	}
	if v := argString(args, "auth_type"); v != "" {
		current.AuthType = v
	}
	if v := argString(args, "upstream_url"); v != "" {
		current.UpstreamURL = v
	}
	if v := argString(args, "gateway_path"); v != "" {
		current.GatewayPath = v
	}
	if err := r.MCP.UpdateServer(ctx, current, session.TenantID); err != nil {
		return toolOutcome{}, err
	}
	return toolOutcome{Result: current}, nil
}

func (r *AssistantRuntime) createMCPTool(ctx context.Context, session AssistantSession, args map[string]any) (toolOutcome, error) {
	tool := &model.MCPTool{
		ServerID: argString(args, "server_id"), Name: argString(args, "name"), Description: argString(args, "description"),
		HTTPMethod: argString(args, "http_method"), PathTemplate: argString(args, "path_template"),
		ServiceID: argString(args, "service_id"), RouteID: argString(args, "route_id"), Enabled: true,
	}
	if err := r.MCP.CreateTool(ctx, tool, session.TenantID); err != nil {
		return toolOutcome{}, err
	}
	return toolOutcome{Result: tool}, nil
}

func (r *AssistantRuntime) createMCPConsumer(ctx context.Context, session AssistantSession, args map[string]any) (toolOutcome, error) {
	item, err := r.MCPConsumer.Create(ctx, &model.MCPConsumer{
		TenantID: session.TenantID, Name: argString(args, "name"), Slug: argString(args, "slug"),
		AppID: argString(args, "app_id"), Description: argString(args, "description"), Status: "active",
	})
	return toolOutcome{Result: item}, err
}

func (r *AssistantRuntime) createApp(ctx context.Context, session AssistantSession, args map[string]any) (toolOutcome, error) {
	item, err := r.Apps.Create(ctx, &model.ConsumerApp{
		TenantID: session.TenantID, Name: argString(args, "name"), Slug: argString(args, "slug"),
		Description: argString(args, "description"), Status: "active",
	})
	return toolOutcome{Result: item}, err
}

func (r *AssistantRuntime) issueCredential(ctx context.Context, session AssistantSession, args map[string]any) (toolOutcome, error) {
	issued, err := r.Credentials.CreateForApp(ctx, session.TenantID, argString(args, "app_id"), argString(args, "name"), defaultString(argString(args, "type"), "api_key"), session.UserID, nil)
	if err != nil {
		return toolOutcome{}, err
	}
	return credentialOutcome(issued), nil
}

func (r *AssistantRuntime) createAlert(ctx context.Context, session AssistantSession, args map[string]any) (toolOutcome, error) {
	rule := &model.AlertRule{
		TenantID: session.TenantID, Name: argString(args, "name"), Metric: argString(args, "metric"),
		Threshold: argFloat(args, "threshold"), WindowMinutes: argInt(args, "window_minutes", 5),
		WebhookURL: argString(args, "webhook_url"), Enabled: true,
	}
	if err := r.Alerts.Create(ctx, rule); err != nil {
		return toolOutcome{}, err
	}
	return toolOutcome{Result: rule}, nil
}

func credentialOutcome(issued *IssuedCredential) toolOutcome {
	return toolOutcome{Result: redactCredential(issued), SecretOnce: issued.Secret}
}

func redactCredential(issued *IssuedCredential) map[string]any {
	if issued == nil {
		return nil
	}
	return map[string]any{
		"id": issued.ID, "app_id": issued.AppID, "type": issued.Type, "name": issued.Name,
		"key_prefix": issued.KeyPrefix, "secret_hint": issued.SecretHint,
	}
}

func ContainsSecret(value string) bool {
	return secretPattern.MatchString(value)
}

func parseArgs(raw string) map[string]any {
	args := map[string]any{}
	if strings.TrimSpace(raw) == "" {
		return args
	}
	_ = json.Unmarshal([]byte(raw), &args)
	return args
}

func argString(args map[string]any, key string) string {
	value, ok := args[key]
	if !ok || value == nil {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	default:
		return strings.TrimSpace(fmt.Sprint(typed))
	}
}

func argInt(args map[string]any, key string, fallback int) int {
	value, ok := args[key]
	if !ok || value == nil {
		return fallback
	}
	switch typed := value.(type) {
	case float64:
		return int(typed)
	case int:
		return typed
	case json.Number:
		n, _ := typed.Int64()
		return int(n)
	default:
		return fallback
	}
}

func argFloat(args map[string]any, key string) float64 {
	value, ok := args[key]
	if !ok || value == nil {
		return 0
	}
	switch typed := value.(type) {
	case float64:
		return typed
	case int:
		return float64(typed)
	default:
		return 0
	}
}

func argBool(args map[string]any, key string) bool {
	value, ok := args[key]
	if !ok {
		return false
	}
	typed, _ := value.(bool)
	return typed
}

func argStrings(args map[string]any, key string) []string {
	value, ok := args[key]
	if !ok || value == nil {
		return nil
	}
	switch typed := value.(type) {
	case []string:
		return typed
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			out = append(out, strings.TrimSpace(fmt.Sprint(item)))
		}
		return out
	case string:
		if typed == "" {
			return nil
		}
		return []string{typed}
	default:
		return nil
	}
}

func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func redactValue(value any) any {
	encoded, err := json.Marshal(value)
	if err != nil {
		return value
	}
	text := secretPattern.ReplaceAllString(string(encoded), "$1=[redacted]")
	var out any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return value
	}
	return out
}

func filterNamed(value any, query string) any {
	encoded, err := json.Marshal(value)
	if err != nil {
		return value
	}
	var rows []map[string]any
	if err := json.Unmarshal(encoded, &rows); err != nil {
		return value
	}
	out := make([]map[string]any, 0)
	for _, row := range rows {
		blob, _ := json.Marshal(row)
		if strings.Contains(strings.ToLower(string(blob)), query) {
			out = append(out, row)
		}
	}
	return out
}
