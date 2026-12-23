package service

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

const (
	mcpModeProxy       = "proxy"
	mcpModeRestAdapter = "rest_adapter"
	mcpTag             = "mcp"
	mcpRuntimeHeader   = "X-MCP-Runtime-Secret"
	defaultMCPReadMs   = 300000
	defaultMCPWriteMs  = 300000
	defaultMCPConnect  = 10000
)

var (
	mcpSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	mcpToolPattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,64}$`)
	mcpPathPattern = regexp.MustCompile(`^/mcp(/[A-Za-z0-9._~-]+)+$`)
)

type MCPStore interface {
	CreateServer(ctx context.Context, s *model.MCPServer) error
	UpdateServer(ctx context.Context, s *model.MCPServer) error
	DeleteServer(ctx context.Context, id string) error
	GetServer(ctx context.Context, id string) (*model.MCPServer, error)
	ListServers(ctx context.Context, tenantID, env string) ([]model.MCPServer, error)
	ListAllServers(ctx context.Context, env string) ([]model.MCPServer, error)
	CreateUpstream(ctx context.Context, u *model.MCPUpstream) error
	UpdateUpstream(ctx context.Context, u *model.MCPUpstream) error
	DeleteUpstream(ctx context.Context, id string) error
	GetUpstream(ctx context.Context, id string) (*model.MCPUpstream, error)
	ListUpstreams(ctx context.Context, tenantID, env string) ([]model.MCPUpstream, error)
	ListAllUpstreams(ctx context.Context, env string) ([]model.MCPUpstream, error)
	CountServersByUpstream(ctx context.Context, upstreamID string) (int, error)
	CreateTool(ctx context.Context, t *model.MCPTool) error
	UpdateTool(ctx context.Context, t *model.MCPTool) error
	DeleteTool(ctx context.Context, id string) error
	GetTool(ctx context.Context, id string) (*model.MCPTool, error)
	ListTools(ctx context.Context, tenantID, serverID string) ([]model.MCPTool, error)
	ListToolsByTenantEnv(ctx context.Context, tenantID, env string) ([]model.MCPTool, error)
	ListEnabledTools(ctx context.Context, serverID string) ([]model.MCPTool, error)
	GetToolByName(ctx context.Context, serverID, name string) (*model.MCPTool, error)
	CreateResource(ctx context.Context, item *model.MCPResource) error
	UpdateResource(ctx context.Context, item *model.MCPResource) error
	DeleteResource(ctx context.Context, id string) error
	GetResource(ctx context.Context, id string) (*model.MCPResource, error)
	ListResources(ctx context.Context, tenantID, serverID string) ([]model.MCPResource, error)
	ListResourcesByTenantEnv(ctx context.Context, tenantID, env string) ([]model.MCPResource, error)
	ListEnabledResources(ctx context.Context, serverID string) ([]model.MCPResource, error)
	GetResourceByURI(ctx context.Context, serverID, uri string) (*model.MCPResource, error)
	CreatePrompt(ctx context.Context, item *model.MCPPrompt) error
	UpdatePrompt(ctx context.Context, item *model.MCPPrompt) error
	DeletePrompt(ctx context.Context, id string) error
	GetPrompt(ctx context.Context, id string) (*model.MCPPrompt, error)
	ListPrompts(ctx context.Context, tenantID, serverID string) ([]model.MCPPrompt, error)
	ListPromptsByTenantEnv(ctx context.Context, tenantID, env string) ([]model.MCPPrompt, error)
	ListEnabledPrompts(ctx context.Context, serverID string) ([]model.MCPPrompt, error)
	GetPromptByName(ctx context.Context, serverID, name string) (*model.MCPPrompt, error)
	CreateServerUpstream(ctx context.Context, item *model.MCPServerUpstream) error
	DeleteServerUpstream(ctx context.Context, id string) error
	GetServerUpstream(ctx context.Context, id string) (*model.MCPServerUpstream, error)
	ListServerUpstreams(ctx context.Context, serverID string) ([]model.MCPServerUpstream, error)
	ListServerUpstreamsByTenantEnv(ctx context.Context, tenantID, env string) ([]model.MCPServerUpstream, error)
	CountServerUpstreams(ctx context.Context, serverID string) (int, error)
	ReplaceEnvironment(ctx context.Context, tenantID, env string, upstreams []model.MCPUpstream, servers []model.MCPServer, tools []model.MCPTool, resources []model.MCPResource, prompts []model.MCPPrompt, bindings []model.MCPServerUpstream) error
}

type MCPService struct {
	store          MCPStore
	services       ServiceStore
	routes         RouteStore
	kong           KongGateway
	tenants        TenantReader
	auditor        Auditor
	platformURL    *url.URL
	publicProxyURL string
	runtimeSecret  string
	deployed       DeployedCatalog
	usageIngest    string
	usageToken     string
	plugins        PluginStore
}

func NewMCPService(store MCPStore, services ServiceStore, routes RouteStore, kongClient KongGateway, platformInternalURL, publicProxyURL, runtimeSecret string) (*MCPService, error) {
	parsed, err := parseInternalURL(platformInternalURL)
	if err != nil {
		return nil, err
	}
	publicProxyURL = strings.TrimRight(strings.TrimSpace(publicProxyURL), "/")
	if publicProxyURL == "" {
		publicProxyURL = "http://localhost:8000"
	}
	return &MCPService{
		store: store, services: services, routes: routes, kong: kongClient,
		platformURL: parsed, publicProxyURL: publicProxyURL, runtimeSecret: runtimeSecret,
	}, nil
}

func (s *MCPService) SetTenantReader(tenants TenantReader) { s.tenants = tenants }
func (s *MCPService) SetAuditor(auditor Auditor)           { s.auditor = auditor }

func (s *MCPService) SetDeployedCatalog(catalog DeployedCatalog) {
	s.deployed = catalog
}

func (s *MCPService) SetUsageIngest(endpoint, token string) {
	s.usageIngest = endpoint
	s.usageToken = token
}

func (s *MCPService) SetPlugins(plugins PluginStore) {
	s.plugins = plugins
}

func (s *MCPService) RuntimeSecret() string { return s.runtimeSecret }

func (s *MCPService) ListServers(ctx context.Context, tenantID, env string) ([]model.MCPServer, error) {
	if err := requireTenantID(tenantID); err != nil {
		return nil, err
	}
	env, err := optionalEnv(env)
	if err != nil {
		return nil, err
	}
	list, err := s.store.ListServers(ctx, tenantID, env)
	if err != nil {
		return nil, err
	}
	if err := s.decorateServers(ctx, list); err != nil {
		return nil, err
	}
	return list, nil
}

func (s *MCPService) ListAllServers(ctx context.Context, env string) ([]model.MCPServer, error) {
	env, err := optionalEnv(env)
	if err != nil {
		return nil, err
	}
	list, err := s.store.ListAllServers(ctx, env)
	if err != nil {
		return nil, err
	}
	if err := s.decorateServers(ctx, list); err != nil {
		return nil, err
	}
	return list, nil
}

func (s *MCPService) GetServer(ctx context.Context, id, callerTenant string) (*model.MCPServer, error) {
	server, err := s.store.GetServer(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := authorizeRead(ctx, server.TenantID, callerTenant); err != nil {
		return nil, err
	}
	if err := s.decorateServer(ctx, server); err != nil {
		return nil, err
	}
	return server, nil
}

func (s *MCPService) ListUpstreams(ctx context.Context, tenantID, env string) ([]model.MCPUpstream, error) {
	if err := requireTenantID(tenantID); err != nil {
		return nil, err
	}
	env, err := optionalEnv(env)
	if err != nil {
		return nil, err
	}
	return s.store.ListUpstreams(ctx, tenantID, env)
}

func (s *MCPService) ListAllUpstreams(ctx context.Context, env string) ([]model.MCPUpstream, error) {
	env, err := optionalEnv(env)
	if err != nil {
		return nil, err
	}
	return s.store.ListAllUpstreams(ctx, env)
}

func (s *MCPService) GetUpstream(ctx context.Context, id, callerTenant string) (*model.MCPUpstream, error) {
	upstream, err := s.store.GetUpstream(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := authorizeRead(ctx, upstream.TenantID, callerTenant); err != nil {
		return nil, err
	}
	return upstream, nil
}

func (s *MCPService) CreateServer(ctx context.Context, server *model.MCPServer) error {
	if server.ID == "" {
		server.ID = uuid.NewString()
	}
	if err := s.prepareServer(ctx, server, true); err != nil {
		return err
	}
	upstream := upstreamFromServer(server)
	if err := s.store.CreateUpstream(ctx, upstream); err != nil {
		return err
	}
	server.UpstreamID = upstream.ID
	server.Upstream = upstream
	if err := s.store.CreateServer(ctx, server); err != nil {
		return rolledBack(err, s.store.DeleteUpstream(ctx, upstream.ID))
	}
	if err := s.ensurePrimaryBinding(ctx, server); err != nil {
		delServer := s.store.DeleteServer(ctx, server.ID)
		delUpstream := s.store.DeleteUpstream(ctx, upstream.ID)
		if delServer != nil {
			return rolledBack(err, delServer)
		}
		return rolledBack(err, delUpstream)
	}
	if LiveSync(server.Env) {
		if err := s.pushServer(ctx, server); err != nil {
			if cleanupErr := s.cleanupKong(ctx, server); cleanupErr != nil {
				err = fmt.Errorf("%w; kong cleanup: %v", err, cleanupErr)
			}
			delServer := s.store.DeleteServer(ctx, server.ID)
			delUpstream := s.store.DeleteUpstream(ctx, upstream.ID)
			if delServer != nil {
				return rolledBack(err, delServer)
			}
			return rolledBack(err, delUpstream)
		}
	}
	if err := s.decorateServer(ctx, server); err != nil {
		return err
	}
	return recordChange(ctx, s.auditor, "mcp_server.create", "mcp_server", server.ID, server.TenantID, nil, server)
}

func (s *MCPService) UpdateServer(ctx context.Context, incoming *model.MCPServer, callerTenant string) error {
	prev, err := s.store.GetServer(ctx, incoming.ID)
	if err != nil {
		return err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return err
	}
	if err := s.attachUpstream(ctx, prev); err != nil {
		return err
	}
	next := mergeMCPServer(prev, incoming)
	if err := s.prepareServer(ctx, next, false); err != nil {
		return err
	}
	prevUpstream, err := s.ensureUpstream(ctx, prev)
	if err != nil {
		return err
	}
	next.UpstreamID = prevUpstream.ID
	nextUpstream := upstreamFromServer(next)
	nextUpstream.ID = prevUpstream.ID
	nextUpstream.CreatedAt = prevUpstream.CreatedAt
	if err := s.store.UpdateUpstream(ctx, nextUpstream); err != nil {
		return err
	}
	if err := s.store.UpdateServer(ctx, next); err != nil {
		return rolledBack(err, s.store.UpdateUpstream(ctx, prevUpstream))
	}
	if LiveSync(next.Env) {
		if err := s.pushServer(ctx, next); err != nil {
			restoreUpstream := s.store.UpdateUpstream(ctx, prevUpstream)
			restoreServer := s.store.UpdateServer(ctx, prev)
			if restoreUpstream != nil {
				return rolledBack(err, restoreUpstream)
			}
			return rolledBack(err, restoreServer)
		}
	}
	if err := s.decorateServer(ctx, next); err != nil {
		return err
	}
	*incoming = *next
	return recordChange(ctx, s.auditor, "mcp_server.update", "mcp_server", next.ID, next.TenantID, prev, next)
}

func (s *MCPService) DeleteServer(ctx context.Context, id, callerTenant string) error {
	prev, err := s.store.GetServer(ctx, id)
	if err != nil {
		return err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return err
	}
	if err := s.collectServerUpstreamIDs(ctx, prev); err != nil {
		return err
	}
	if LiveSync(prev.Env) {
		previousStatus := prev.Status
		if prev.Status != statusKongDeleted {
			if prev.Status != statusDeleting {
				marked := *prev
				marked.Status = statusDeleting
				if err := s.store.UpdateServer(ctx, &marked); err != nil {
					return err
				}
			}
			if err := s.deleteServerFromKong(ctx, prev); err != nil {
				restored := *prev
				restored.Status = previousStatus
				return rolledBack(err, s.store.UpdateServer(ctx, &restored))
			}
			marked := *prev
			marked.Status = statusKongDeleted
			if err := s.store.UpdateServer(ctx, &marked); err != nil {
				return fmt.Errorf("%w; kong resource removed, retry delete to finish platform cleanup", err)
			}
		}
		if err := s.store.DeleteServer(ctx, id); err != nil {
			return fmt.Errorf("%w; kong resource removed, retry delete to finish platform cleanup", err)
		}
		if err := s.deleteCollectedUpstreams(ctx, prev); err != nil {
			return fmt.Errorf("%w; kong resource removed, retry delete to finish platform cleanup", err)
		}
	} else {
		if err := s.store.DeleteServer(ctx, id); err != nil {
			return err
		}
		if err := s.deleteCollectedUpstreams(ctx, prev); err != nil {
			return err
		}
	}
	return recordChange(ctx, s.auditor, "mcp_server.delete", "mcp_server", prev.ID, prev.TenantID, prev, nil)
}

func (s *MCPService) ListTools(ctx context.Context, serverID, callerTenant string) ([]model.MCPTool, error) {
	server, err := s.GetServer(ctx, serverID, callerTenant)
	if err != nil {
		return nil, err
	}
	if callerTenant == "" {
		callerTenant = server.TenantID
	}
	return s.store.ListTools(ctx, callerTenant, server.ID)
}

func (s *MCPService) CreateTool(ctx context.Context, tool *model.MCPTool, callerTenant string) error {
	server, err := s.store.GetServer(ctx, tool.ServerID)
	if err != nil {
		return err
	}
	if err := authorize(server.TenantID, callerTenant); err != nil {
		return err
	}
	if server.Mode != mcpModeRestAdapter {
		return fmt.Errorf("%w: tools can only be attached to a rest_adapter MCP server", ErrInvalid)
	}
	tool.TenantID = server.TenantID
	if err := s.prepareTool(ctx, tool, server); err != nil {
		return err
	}
	if err := s.rejectToolNameConflict(ctx, server, tool); err != nil {
		return err
	}
	if err := s.store.CreateTool(ctx, tool); err != nil {
		return err
	}
	return recordChange(ctx, s.auditor, "mcp_tool.create", "mcp_tool", tool.ID, tool.TenantID, nil, tool)
}

func (s *MCPService) UpdateTool(ctx context.Context, incoming *model.MCPTool, callerTenant string) error {
	prev, err := s.store.GetTool(ctx, incoming.ID)
	if err != nil {
		return err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return err
	}
	if incoming.ServerID != "" && incoming.ServerID != prev.ServerID {
		return fmt.Errorf("%w: tool cannot move to another MCP server", ErrInvalid)
	}
	server, err := s.store.GetServer(ctx, prev.ServerID)
	if err != nil {
		return err
	}
	next := mergeMCPTool(prev, incoming)
	if err := s.prepareTool(ctx, next, server); err != nil {
		return err
	}
	if err := s.rejectToolNameConflict(ctx, server, next); err != nil {
		return err
	}
	if err := s.store.UpdateTool(ctx, next); err != nil {
		return err
	}
	*incoming = *next
	return recordChange(ctx, s.auditor, "mcp_tool.update", "mcp_tool", next.ID, next.TenantID, prev, next)
}

func (s *MCPService) DeleteTool(ctx context.Context, serverID, toolID, callerTenant string) error {
	prev, err := s.store.GetTool(ctx, toolID)
	if err != nil {
		return err
	}
	if prev.ServerID != serverID {
		return ErrForbidden
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return err
	}
	if err := s.store.DeleteTool(ctx, toolID); err != nil {
		return err
	}
	return recordChange(ctx, s.auditor, "mcp_tool.delete", "mcp_tool", prev.ID, prev.TenantID, prev, nil)
}

func (s *MCPService) prepareServer(ctx context.Context, server *model.MCPServer, creating bool) error {
	server.Name = strings.TrimSpace(server.Name)
	server.Slug = strings.ToLower(strings.TrimSpace(server.Slug))
	server.Description = strings.TrimSpace(server.Description)
	server.Mode = strings.TrimSpace(server.Mode)
	server.Transport = strings.TrimSpace(server.Transport)
	server.UpstreamURL = strings.TrimSpace(server.UpstreamURL)
	server.GatewayPath = strings.TrimSpace(server.GatewayPath)
	server.AuthType = strings.TrimSpace(server.AuthType)
	if server.Name == "" || server.TenantID == "" {
		return fmt.Errorf("%w: name and tenant_id are required", ErrInvalid)
	}
	env, err := NormalizeEnv(server.Env)
	if err != nil {
		return err
	}
	server.Env = env
	if server.Slug == "" {
		server.Slug = slugify(server.Name)
	}
	if !mcpSlugPattern.MatchString(server.Slug) {
		return fmt.Errorf("%w: slug must match %s", ErrInvalid, mcpSlugPattern.String())
	}
	if server.Mode == "" {
		server.Mode = mcpModeProxy
	}
	if server.Mode != mcpModeProxy && server.Mode != mcpModeRestAdapter {
		return fmt.Errorf("%w: mode must be proxy or rest_adapter", ErrInvalid)
	}
	if server.Transport == "" {
		server.Transport = mcpTransportStreamableHTTP
	}
	if err := ValidateMCPTransport(server.Mode, server.Transport); err != nil {
		return err
	}
	if server.AuthType == "" {
		server.AuthType = "key-auth"
	}
	if server.AuthType != "key-auth" && server.AuthType != "jwt" && server.AuthType != "none" {
		return fmt.Errorf("%w: auth_type must be key-auth, jwt, or none", ErrInvalid)
	}
	if server.ReadTimeoutMs <= 0 {
		server.ReadTimeoutMs = defaultMCPReadMs
	}
	if server.WriteTimeoutMs <= 0 {
		server.WriteTimeoutMs = defaultMCPWriteMs
	}
	if server.ConnectTimeoutMs <= 0 {
		server.ConnectTimeoutMs = defaultMCPConnect
	}
	if server.RateLimitRPM != nil && *server.RateLimitRPM < 0 {
		return fmt.Errorf("%w: rate_limit_rpm cannot be negative", ErrInvalid)
	}
	if server.Status == "" {
		server.Status = "active"
	}
	if server.ToolAuthMode != "" && server.ToolAuthMode != mcpToolAuthAllow && server.ToolAuthMode != mcpToolAuthDeny {
		return fmt.Errorf("%w: tool_auth_mode must be allow or deny", ErrInvalid)
	}
	server.ToolAuthMode = toolAuthMode(server.ToolAuthMode)
	if server.Status != "active" && server.Status != "disabled" && !creating {
		if server.Status != statusDeleting && server.Status != statusKongDeleted {
			return fmt.Errorf("%w: status must be active or disabled", ErrInvalid)
		}
	}
	if creating {
		server.Status = "active"
	}
	if server.GatewayPath == "" {
		path, err := s.defaultGatewayPath(ctx, server)
		if err != nil {
			return err
		}
		server.GatewayPath = path
	}
	if !mcpPathPattern.MatchString(server.GatewayPath) {
		return fmt.Errorf("%w: gateway_path must be a /mcp/... path without wildcards", ErrInvalid)
	}
	if server.Mode == mcpModeRestAdapter {
		server.UpstreamURL = s.runtimeUpstream(server.ID)
		if server.ID == "" {
			server.UpstreamURL = strings.TrimRight(s.platformURL.String(), "/") + "/mcp/runtime/pending"
		}
	}
	if err := validateMCPUpstream(server.UpstreamURL, server.Mode); err != nil {
		return err
	}
	return nil
}

func (s *MCPService) prepareTool(ctx context.Context, tool *model.MCPTool, server *model.MCPServer) error {
	tool.Name = strings.TrimSpace(tool.Name)
	tool.Description = strings.TrimSpace(tool.Description)
	tool.HTTPMethod = strings.ToUpper(strings.TrimSpace(tool.HTTPMethod))
	tool.PathTemplate = strings.TrimSpace(tool.PathTemplate)
	if err := s.ensurePrimaryBinding(ctx, server); err != nil {
		return err
	}
	aggregated, err := s.serverAggregated(ctx, server)
	if err != nil {
		return err
	}
	if tool.UpstreamID == "" {
		tool.UpstreamID = server.UpstreamID
	}
	binding, err := s.bindingForTool(ctx, server, tool.UpstreamID)
	if err != nil {
		return err
	}
	sourceName := strings.TrimSpace(tool.SourceName)
	if sourceName == "" {
		sourceName = tool.Name
	}
	published, err := publishedToolName(binding.Namespace, sourceName, aggregated)
	if err != nil {
		return err
	}
	tool.SourceName = strings.TrimPrefix(sourceName, binding.Namespace+".")
	if tool.SourceName == "" {
		tool.SourceName = sourceName
	}
	tool.Name = published
	tool.UpstreamID = binding.UpstreamID
	switch tool.HTTPMethod {
	case "GET", "POST", "PUT", "PATCH", "DELETE":
	default:
		return fmt.Errorf("%w: http_method must be GET, POST, PUT, PATCH, or DELETE", ErrInvalid)
	}
	if err := validateToolPath(tool.PathTemplate); err != nil {
		return err
	}
	if tool.TimeoutMs <= 0 {
		tool.TimeoutMs = 30000
	}
	if tool.TimeoutMs > 120000 {
		return fmt.Errorf("%w: timeout_ms cannot exceed 120000", ErrInvalid)
	}
	if len(tool.InputSchema) == 0 {
		tool.InputSchema = []byte(`{"type":"object","properties":{}}`)
	}
	if err := validateJSONObject(tool.InputSchema, "input_schema"); err != nil {
		return err
	}
	if len(tool.ParamMapping) == 0 {
		tool.ParamMapping = []byte(`{}`)
	}
	if err := validateJSONObject(tool.ParamMapping, "param_mapping"); err != nil {
		return err
	}
	if tool.ServiceID != "" {
		svc, err := s.services.GetByID(ctx, tool.ServiceID)
		if err != nil {
			return err
		}
		if svc.TenantID != server.TenantID || svc.Environment != server.Env {
			return fmt.Errorf("%w: service must belong to the same tenant and environment", ErrInvalid)
		}
	}
	if tool.RouteID != "" {
		rt, err := s.routes.GetByID(ctx, tool.RouteID)
		if err != nil {
			return err
		}
		if rt.TenantID != server.TenantID || rt.Environment != server.Env {
			return fmt.Errorf("%w: route must belong to the same tenant and environment", ErrInvalid)
		}
		if tool.ServiceID == "" {
			tool.ServiceID = rt.ServiceID
		} else if tool.ServiceID != rt.ServiceID {
			return fmt.Errorf("%w: route does not belong to the selected service", ErrInvalid)
		}
	}
	return nil
}

func (s *MCPService) defaultGatewayPath(ctx context.Context, server *model.MCPServer) (string, error) {
	tenantKey := server.TenantID
	if s.tenants != nil {
		tenant, err := s.tenants.GetByID(ctx, server.TenantID)
		if err != nil {
			return "", err
		}
		if tenant != nil && strings.TrimSpace(tenant.Code) != "" {
			tenantKey = tenant.Code
		}
	}
	return "/mcp/" + slugify(tenantKey) + "/" + server.Slug, nil
}

func (s *MCPService) runtimeUpstream(serverID string) string {
	base := strings.TrimRight(s.platformURL.String(), "/")
	if serverID == "" {
		return base + "/mcp/runtime/pending"
	}
	return base + "/mcp/runtime/" + serverID
}

func (s *MCPService) decorateServers(ctx context.Context, list []model.MCPServer) error {
	for i := range list {
		if err := s.decorateServer(ctx, &list[i]); err != nil {
			return err
		}
	}
	return nil
}

func (s *MCPService) DecorateServer(ctx context.Context, server *model.MCPServer) error {
	return s.decorateServer(ctx, server)
}

func (s *MCPService) decorateServer(ctx context.Context, server *model.MCPServer) error {
	if server == nil {
		return nil
	}
	server.GatewayURL = s.publicProxyURL + server.GatewayPath
	server.ToolAuthMode = toolAuthMode(server.ToolAuthMode)
	if err := s.attachUpstream(ctx, server); err != nil {
		return err
	}
	if err := s.ensurePrimaryBinding(ctx, server); err != nil {
		return err
	}
	bindings, err := s.store.ListServerUpstreams(ctx, server.ID)
	if err != nil {
		return err
	}
	decorated, err := s.decorateBindings(ctx, bindings)
	if err != nil {
		return err
	}
	server.Upstreams = decorated
	server.Aggregated = len(decorated) > 1
	return nil
}

func (s *MCPService) attachUpstream(ctx context.Context, server *model.MCPServer) error {
	if server == nil || server.UpstreamID == "" {
		return nil
	}
	upstream, err := s.store.GetUpstream(ctx, server.UpstreamID)
	if err != nil {
		if err == repository.ErrNotFound {
			return nil
		}
		return err
	}
	server.Upstream = upstream
	if strings.TrimSpace(upstream.URL) != "" {
		server.UpstreamURL = upstream.URL
	}
	return nil
}

func (s *MCPService) resolvedUpstreamURL(ctx context.Context, server *model.MCPServer) (string, error) {
	if err := s.attachUpstream(ctx, server); err != nil {
		return "", err
	}
	if server.Upstream != nil && strings.TrimSpace(server.Upstream.URL) != "" {
		return server.Upstream.URL, nil
	}
	return server.UpstreamURL, nil
}

func (s *MCPService) ensureUpstream(ctx context.Context, server *model.MCPServer) (*model.MCPUpstream, error) {
	if server.UpstreamID != "" {
		upstream, err := s.store.GetUpstream(ctx, server.UpstreamID)
		if err == nil {
			return upstream, nil
		}
		if err != repository.ErrNotFound {
			return nil, err
		}
	}
	upstream := upstreamFromServer(server)
	if err := s.store.CreateUpstream(ctx, upstream); err != nil {
		return nil, err
	}
	server.UpstreamID = upstream.ID
	server.Upstream = upstream
	if err := s.store.UpdateServer(ctx, server); err != nil {
		return nil, err
	}
	return upstream, nil
}

func (s *MCPService) persistResolvedUpstream(ctx context.Context, server *model.MCPServer) error {
	if server.UpstreamID == "" {
		return nil
	}
	upstream, err := s.store.GetUpstream(ctx, server.UpstreamID)
	if err != nil {
		return err
	}
	upstream.URL = server.UpstreamURL
	upstream.Mode = server.Mode
	upstream.Env = server.Env
	upstream.Name = server.Name
	if err := s.store.UpdateUpstream(ctx, upstream); err != nil {
		return err
	}
	server.Upstream = upstream
	return s.store.UpdateServer(ctx, server)
}

func (s *MCPService) collectServerUpstreamIDs(ctx context.Context, server *model.MCPServer) error {
	if server == nil {
		return nil
	}
	bindings, err := s.store.ListServerUpstreams(ctx, server.ID)
	if err != nil {
		return err
	}
	server.Upstreams = append([]model.MCPServerUpstream(nil), bindings...)
	return nil
}

func (s *MCPService) deleteCollectedUpstreams(ctx context.Context, server *model.MCPServer) error {
	if server == nil {
		return nil
	}
	seen := map[string]bool{}
	if server.UpstreamID != "" {
		seen[server.UpstreamID] = true
	}
	for _, binding := range server.Upstreams {
		if binding.UpstreamID != "" {
			seen[binding.UpstreamID] = true
		}
	}
	for upstreamID := range seen {
		if err := s.deleteUnusedUpstream(ctx, upstreamID); err != nil {
			return err
		}
	}
	return nil
}

func (s *MCPService) bindingForTool(ctx context.Context, server *model.MCPServer, upstreamID string) (*model.MCPServerUpstream, error) {
	list, err := s.store.ListServerUpstreams(ctx, server.ID)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].UpstreamID == upstreamID {
			copy := list[i]
			return &copy, nil
		}
	}
	return nil, fmt.Errorf("%w: tool upstream is not attached to this Gateway Server", ErrInvalid)
}

func (s *MCPService) rejectToolNameConflict(ctx context.Context, server *model.MCPServer, tool *model.MCPTool) error {
	existing, err := s.store.GetToolByName(ctx, server.ID, tool.Name)
	if err != nil {
		if err == repository.ErrNotFound {
			return nil
		}
		return err
	}
	if existing.ID != tool.ID {
		return fmt.Errorf("%w: tool name %s already exists on this Gateway Server", ErrInvalid, tool.Name)
	}
	return nil
}

func (s *MCPService) deleteUnusedUpstream(ctx context.Context, upstreamID string) error {
	if upstreamID == "" {
		return nil
	}
	n, err := s.store.CountServersByUpstream(ctx, upstreamID)
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	if err := s.store.DeleteUpstream(ctx, upstreamID); err != nil && err != repository.ErrNotFound {
		return err
	}
	return nil
}

func upstreamFromServer(server *model.MCPServer) *model.MCPUpstream {
	status := server.Status
	if status != "active" && status != "disabled" {
		status = "active"
	}
	name := strings.TrimSpace(server.Name)
	if name == "" {
		name = "mcp-upstream"
	}
	return &model.MCPUpstream{
		TenantID: server.TenantID,
		Env:      server.Env,
		Name:     name,
		Mode:     server.Mode,
		URL:      server.UpstreamURL,
		Status:   status,
	}
}

func (s *MCPService) pushServer(ctx context.Context, server *model.MCPServer) error {
	if s.kong == nil {
		return fmt.Errorf("%w: kong client is required", ErrInvalid)
	}
	runtime, err := s.usesRuntime(ctx, server)
	if err != nil {
		return err
	}
	if runtime {
		server.UpstreamURL = s.runtimeUpstream(server.ID)
		if server.Mode == mcpModeRestAdapter {
			if err := s.persistResolvedUpstream(ctx, server); err != nil {
				return err
			}
		}
	} else {
		resolved, err := s.resolvedUpstreamURL(ctx, server)
		if err != nil {
			return err
		}
		server.UpstreamURL = resolved
	}
	upstream, err := parseMCPUpstream(server.UpstreamURL)
	if err != nil {
		return err
	}
	tags := mcpOwnershipTags(server.TenantID, server.Env, server.ID, server.UpdatedAt)
	body := kong.Service{
		Name:           KongObjectName(server.TenantID, server.Env, "mcp-"+server.Slug),
		Protocol:       upstream.Scheme,
		Host:           upstream.Hostname(),
		Port:           upstreamPort(upstream),
		Path:           upstreamPath(upstream),
		ConnectTimeout: server.ConnectTimeoutMs,
		ReadTimeout:    server.ReadTimeoutMs,
		WriteTimeout:   server.WriteTimeoutMs,
		Tags:           tags,
	}
	if err := s.pushMCPService(ctx, server, body); err != nil {
		return err
	}
	if err := s.pushMCPRoute(ctx, server, tags); err != nil {
		return err
	}
	if err := s.syncAuthPlugin(ctx, server, tags); err != nil {
		return err
	}
	if err := s.syncRatePlugin(ctx, server, tags); err != nil {
		return err
	}
	if err := s.syncTransformPlugin(ctx, server, tags); err != nil {
		return err
	}
	return s.syncLogPlugin(ctx, server, tags)
}

func (s *MCPService) syncLogPlugin(ctx context.Context, server *model.MCPServer, tags []string) error {
	if strings.TrimSpace(s.usageIngest) == "" {
		return s.deletePluginIfPresent(ctx, server, &server.KongLogPluginID)
	}
	cfg := map[string]any{
		"http_endpoint": s.usageIngest,
		"method":        "POST",
		"timeout":       1000,
		"keepalive":     1000,
		"content_type":  "application/json",
		"headers":       map[string]string{"X-Usage-Token": s.usageToken},
	}
	return s.upsertRoutePlugin(ctx, server, &server.KongLogPluginID, "http-log", cfg, tags)
}

func (s *MCPService) pushMCPService(ctx context.Context, server *model.MCPServer, body kong.Service) error {
	if server.KongServiceID == "" {
		created, err := s.kong.CreateService(ctx, body)
		if err != nil {
			return err
		}
		server.KongServiceID = created.ID
		return s.store.UpdateServer(ctx, server)
	}
	if err := s.ensureOwned(ctx, "service", server.ID, server.TenantID, server.KongServiceID); err != nil {
		return err
	}
	_, err := s.kong.UpdateService(ctx, server.KongServiceID, body)
	if kong.NotFound(err) {
		server.KongServiceID = ""
		if saveErr := s.store.UpdateServer(ctx, server); saveErr != nil {
			return saveErr
		}
		return s.pushMCPService(ctx, server, body)
	}
	return err
}

func (s *MCPService) pushMCPRoute(ctx context.Context, server *model.MCPServer, tags []string) error {
	strip := true
	// Streamable HTTP uses POST for JSON-RPC, GET for the optional SSE stream, and DELETE to end a session.
	methods := []string{"GET", "POST", "DELETE"}
	body := kong.Route{
		Name:      KongObjectName(server.TenantID, server.Env, "mcp-"+server.Slug+"-route"),
		Paths:     []string{server.GatewayPath},
		Methods:   methods,
		StripPath: boolPtr(strip),
		Service:   &kong.Ref{ID: server.KongServiceID},
		Tags:      tags,
	}
	if server.KongRouteID == "" {
		created, err := s.kong.CreateRoute(ctx, server.KongServiceID, body)
		if err != nil {
			return err
		}
		server.KongRouteID = created.ID
		return s.store.UpdateServer(ctx, server)
	}
	if err := s.ensureOwned(ctx, "route", server.ID, server.TenantID, server.KongRouteID); err != nil {
		return err
	}
	_, err := s.kong.UpdateRoute(ctx, server.KongRouteID, body)
	if kong.NotFound(err) {
		server.KongRouteID = ""
		if saveErr := s.store.UpdateServer(ctx, server); saveErr != nil {
			return saveErr
		}
		return s.pushMCPRoute(ctx, server, tags)
	}
	return err
}

func (s *MCPService) syncAuthPlugin(ctx context.Context, server *model.MCPServer, tags []string) error {
	if server.AuthType == "none" {
		return s.deletePluginIfPresent(ctx, server, &server.KongAuthPluginID)
	}
	cfg := map[string]any{}
	if server.AuthType == "key-auth" {
		hide := server.Mode != mcpModeRestAdapter
		cfg["key_names"] = []string{"apikey"}
		cfg["hide_credentials"] = hide
	}
	return s.upsertRoutePlugin(ctx, server, &server.KongAuthPluginID, server.AuthType, cfg, tags)
}

func (s *MCPService) syncRatePlugin(ctx context.Context, server *model.MCPServer, tags []string) error {
	if server.RateLimitRPM == nil || *server.RateLimitRPM <= 0 {
		return s.deletePluginIfPresent(ctx, server, &server.KongRatePluginID)
	}
	cfg := map[string]any{"minute": *server.RateLimitRPM, "policy": "local"}
	return s.upsertRoutePlugin(ctx, server, &server.KongRatePluginID, "rate-limiting", cfg, tags)
}

func (s *MCPService) syncTransformPlugin(ctx context.Context, server *model.MCPServer, tags []string) error {
	runtime, err := s.usesRuntime(ctx, server)
	if err != nil {
		return err
	}
	if !runtime {
		return s.deletePluginIfPresent(ctx, server, &server.KongTransformPluginID)
	}
	if strings.TrimSpace(s.runtimeSecret) == "" {
		return fmt.Errorf("%w: MCP runtime secret is required for rest_adapter servers", ErrInvalid)
	}
	cfg := map[string]any{
		"add": map[string]any{
			"headers": []string{mcpRuntimeHeader + ":" + s.runtimeSecret},
		},
	}
	return s.upsertRoutePlugin(ctx, server, &server.KongTransformPluginID, "request-transformer", cfg, tags)
}

func (s *MCPService) upsertRoutePlugin(ctx context.Context, server *model.MCPServer, id *string, name string, cfg map[string]any, tags []string) error {
	enabled := server.Status != "disabled"
	body := kong.Plugin{
		Name:    name,
		Config:  cfg,
		Enabled: boolPtr(enabled),
		Route:   &kong.Ref{ID: server.KongRouteID},
		Tags:    tags,
	}
	if *id == "" {
		created, err := s.kong.CreatePlugin(ctx, body)
		if err != nil {
			return err
		}
		*id = created.ID
		return s.store.UpdateServer(ctx, server)
	}
	if err := s.ensureOwned(ctx, "plugin", server.ID, server.TenantID, *id); err != nil {
		return err
	}
	_, err := s.kong.UpdatePlugin(ctx, *id, body)
	if kong.NotFound(err) {
		*id = ""
		if saveErr := s.store.UpdateServer(ctx, server); saveErr != nil {
			return saveErr
		}
		return s.upsertRoutePlugin(ctx, server, id, name, cfg, tags)
	}
	return err
}

func (s *MCPService) deletePluginIfPresent(ctx context.Context, server *model.MCPServer, id *string) error {
	if *id == "" {
		return nil
	}
	if err := s.ensureOwned(ctx, "plugin", server.ID, server.TenantID, *id); err != nil {
		return err
	}
	if err := s.kong.DeletePlugin(ctx, *id); err != nil {
		return err
	}
	*id = ""
	return s.store.UpdateServer(ctx, server)
}

func (s *MCPService) deleteServerFromKong(ctx context.Context, server *model.MCPServer) error {
	for _, pluginID := range []string{server.KongAuthPluginID, server.KongRatePluginID, server.KongTransformPluginID, server.KongLogPluginID} {
		if pluginID == "" {
			continue
		}
		if err := s.ensureOwned(ctx, "plugin", server.ID, server.TenantID, pluginID); err != nil {
			return err
		}
		if err := s.kong.DeletePlugin(ctx, pluginID); err != nil {
			return err
		}
	}
	if server.KongRouteID != "" {
		if err := s.ensureOwned(ctx, "route", server.ID, server.TenantID, server.KongRouteID); err != nil {
			return err
		}
		if err := s.kong.DeleteRoute(ctx, server.KongRouteID); err != nil {
			return err
		}
	}
	if server.KongServiceID != "" {
		if err := s.ensureOwned(ctx, "service", server.ID, server.TenantID, server.KongServiceID); err != nil {
			return err
		}
		if err := s.kong.DeleteService(ctx, server.KongServiceID); err != nil {
			return err
		}
	}
	return nil
}

func (s *MCPService) cleanupKong(ctx context.Context, server *model.MCPServer) error {
	return s.deleteServerFromKong(ctx, server)
}

func (s *MCPService) ensureOwned(ctx context.Context, kind, id, tenantID, kongID string) error {
	if kongID == "" || s.kong == nil {
		return nil
	}
	switch kind {
	case "service":
		current, err := s.kong.GetService(ctx, kongID)
		if err != nil {
			if kong.NotFound(err) {
				return nil
			}
			return err
		}
		return kongOwned(current.Tags, tenantID, id)
	case "route":
		current, err := s.kong.GetRoute(ctx, kongID)
		if err != nil {
			if kong.NotFound(err) {
				return nil
			}
			return err
		}
		return kongOwned(current.Tags, tenantID, id)
	default:
		current, err := s.kong.GetPlugin(ctx, kongID)
		if err != nil {
			if kong.NotFound(err) {
				return nil
			}
			return err
		}
		return kongOwned(current.Tags, tenantID, id)
	}
}

func mcpOwnershipTags(tenantID, env, resourceID string, rev time.Time) []string {
	return append(ownershipTags(tenantID, env, resourceID, rev), mcpTag)
}

func mergeMCPServer(prev, incoming *model.MCPServer) *model.MCPServer {
	next := *prev
	if incoming.Name != "" {
		next.Name = incoming.Name
	}
	if incoming.Description != "" || incoming.Name != "" {
		next.Description = incoming.Description
	}
	if incoming.Transport != "" {
		next.Transport = incoming.Transport
	}
	if incoming.UpstreamURL != "" {
		next.UpstreamURL = incoming.UpstreamURL
	}
	if incoming.GatewayPath != "" {
		next.GatewayPath = incoming.GatewayPath
	}
	if incoming.AuthType != "" {
		next.AuthType = incoming.AuthType
	}
	next.RateLimitRPM = incoming.RateLimitRPM
	if incoming.ReadTimeoutMs != 0 {
		next.ReadTimeoutMs = incoming.ReadTimeoutMs
	}
	if incoming.WriteTimeoutMs != 0 {
		next.WriteTimeoutMs = incoming.WriteTimeoutMs
	}
	if incoming.ConnectTimeoutMs != 0 {
		next.ConnectTimeoutMs = incoming.ConnectTimeoutMs
	}
	if incoming.Status != "" {
		next.Status = incoming.Status
	}
	if incoming.ToolAuthMode != "" {
		next.ToolAuthMode = incoming.ToolAuthMode
	}
	if incoming.Env != "" {
		next.Env = incoming.Env
	}
	return &next
}

func mergeMCPTool(prev, incoming *model.MCPTool) *model.MCPTool {
	next := *prev
	if incoming.Name != "" {
		next.Name = incoming.Name
	}
	if incoming.SourceName != "" {
		next.SourceName = incoming.SourceName
	}
	if incoming.UpstreamID != "" {
		next.UpstreamID = incoming.UpstreamID
	}
	next.Description = incoming.Description
	if incoming.HTTPMethod != "" {
		next.HTTPMethod = incoming.HTTPMethod
	}
	if incoming.PathTemplate != "" {
		next.PathTemplate = incoming.PathTemplate
	}
	if len(incoming.InputSchema) > 0 {
		next.InputSchema = incoming.InputSchema
	}
	if incoming.ParamMapping != nil {
		next.ParamMapping = incoming.ParamMapping
	}
	if incoming.TimeoutMs != 0 {
		next.TimeoutMs = incoming.TimeoutMs
	}
	next.Enabled = incoming.Enabled
	if incoming.ServiceID != "" || incoming.RouteID != "" || incoming.Name != "" {
		next.ServiceID = incoming.ServiceID
		next.RouteID = incoming.RouteID
	}
	return &next
}

func parseInternalURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = "http://backend:8080"
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("%w: PLATFORM_INTERNAL_URL must be an http(s) URL", ErrInvalid)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("%w: PLATFORM_INTERNAL_URL must be http or https", ErrInvalid)
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed, nil
}

func parseMCPUpstream(raw string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("%w: upstream_url must be an http(s) URL", ErrInvalid)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("%w: upstream_url must be http or https", ErrInvalid)
	}
	if parsed.User != nil {
		return nil, fmt.Errorf("%w: upstream_url must not include credentials", ErrInvalid)
	}
	return parsed, nil
}

func validateMCPUpstream(raw, mode string) error {
	parsed, err := parseMCPUpstream(raw)
	if err != nil {
		return err
	}
	host := parsed.Hostname()
	if ip := net.ParseIP(host); ip != nil {
		if err := validateDebugIP(ip); err != nil {
			return fmt.Errorf("%w: upstream_url resolved to a disallowed address", ErrInvalid)
		}
	}
	if strings.Contains(host, "metadata") {
		return fmt.Errorf("%w: upstream_url host is not allowed", ErrInvalid)
	}
	if mode == mcpModeProxy && (host == "" || strings.ContainsAny(raw, " \t\r\n")) {
		return fmt.Errorf("%w: upstream_url is invalid", ErrInvalid)
	}
	return nil
}

func validateToolPath(path string) error {
	if path == "" || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return fmt.Errorf("%w: path_template must start with /", ErrInvalid)
	}
	if strings.Contains(path, "://") || strings.Contains(path, "..") || strings.ContainsAny(path, "\\@\r\n") {
		return fmt.Errorf("%w: path_template is not allowed", ErrInvalid)
	}
	return nil
}

func validateJSONObject(raw []byte, field string) error {
	var obj map[string]any
	if err := jsonUnmarshalObject(raw, &obj); err != nil {
		return fmt.Errorf("%w: %s must be a JSON object", ErrInvalid, field)
	}
	return nil
}

func upstreamPort(u *url.URL) int {
	if u.Port() != "" {
		var port int
		_, _ = fmt.Sscanf(u.Port(), "%d", &port)
		if port > 0 {
			return port
		}
	}
	if u.Scheme == "https" {
		return 443
	}
	return 80
}

func upstreamPath(u *url.URL) string {
	if u.Path == "" {
		return "/"
	}
	return u.Path
}

func slugify(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	lastDash := false
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			lastDash = false
		default:
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "mcp"
	}
	if len(out) > 63 {
		return out[:63]
	}
	return out
}

// Snapshot captures MCP upstreams, gateway servers, and tools for one tenant environment.
func (s *MCPService) Snapshot(ctx context.Context, tenantID, env string) ([]model.MCPUpstream, []model.MCPServer, []model.MCPTool, error) {
	if err := requireTenantID(tenantID); err != nil {
		return nil, nil, nil, err
	}
	upstreams, err := s.store.ListUpstreams(ctx, tenantID, env)
	if err != nil {
		return nil, nil, nil, err
	}
	servers, err := s.store.ListServers(ctx, tenantID, env)
	if err != nil {
		return nil, nil, nil, err
	}
	if err := s.decorateServers(ctx, servers); err != nil {
		return nil, nil, nil, err
	}
	for i := range servers {
		servers[i].GatewayURL = ""
		servers[i].Upstream = nil
	}
	tools, err := s.store.ListToolsByTenantEnv(ctx, tenantID, env)
	if err != nil {
		return nil, nil, nil, err
	}
	if upstreams == nil {
		upstreams = []model.MCPUpstream{}
	}
	if servers == nil {
		servers = []model.MCPServer{}
	}
	if tools == nil {
		tools = []model.MCPTool{}
	}
	return upstreams, servers, tools, nil
}

// SnapshotCatalog captures resources, prompts, and upstream bindings for one tenant environment.
func (s *MCPService) SnapshotCatalog(ctx context.Context, tenantID, env string) ([]model.MCPResource, []model.MCPPrompt, []model.MCPServerUpstream, error) {
	if err := requireTenantID(tenantID); err != nil {
		return nil, nil, nil, err
	}
	resources, err := s.store.ListResourcesByTenantEnv(ctx, tenantID, env)
	if err != nil {
		return nil, nil, nil, err
	}
	prompts, err := s.store.ListPromptsByTenantEnv(ctx, tenantID, env)
	if err != nil {
		return nil, nil, nil, err
	}
	bindings, err := s.store.ListServerUpstreamsByTenantEnv(ctx, tenantID, env)
	if err != nil {
		return nil, nil, nil, err
	}
	if resources == nil {
		resources = []model.MCPResource{}
	}
	if prompts == nil {
		prompts = []model.MCPPrompt{}
	}
	if bindings == nil {
		bindings = []model.MCPServerUpstream{}
	}
	return resources, prompts, bindings, nil
}

// RestoreToolLinks puts service_id and route_id back on tools after an unmanaged
// MCP rollback replaced services and routes. Catalog deletes SET NULL those FKs.
func (s *MCPService) RestoreToolLinks(ctx context.Context, tools []model.MCPTool) error {
	for i := range tools {
		want := tools[i]
		current, err := s.store.GetTool(ctx, want.ID)
		if err != nil {
			if err == repository.ErrNotFound {
				continue
			}
			return err
		}
		current.ServiceID = want.ServiceID
		current.RouteID = want.RouteID
		if err := s.store.UpdateTool(ctx, current); err != nil {
			return err
		}
	}
	return nil
}

// ReplaceEnvironment rewrites MCP rows for one tenant environment from a snapshot.
func (s *MCPService) ReplaceEnvironment(ctx context.Context, tenantID, env string, snap model.Snapshot) error {
	upstreams := append([]model.MCPUpstream(nil), snap.MCPUpstreams...)
	servers := append([]model.MCPServer(nil), snap.MCPServers...)
	tools := append([]model.MCPTool(nil), snap.MCPTools...)
	for i := range servers {
		servers[i].TenantID = tenantID
		servers[i].Env = env
		servers[i].GatewayURL = ""
		servers[i].Upstream = nil
	}
	for i := range upstreams {
		upstreams[i].TenantID = tenantID
		upstreams[i].Env = env
	}
	for i := range tools {
		tools[i].TenantID = tenantID
	}
	resources := append([]model.MCPResource(nil), snap.MCPResources...)
	prompts := append([]model.MCPPrompt(nil), snap.MCPPrompts...)
	bindings := append([]model.MCPServerUpstream(nil), snap.MCPServerUpstreams...)
	if !snapshotHasKind(snap, "mcp_resources") {
		live, _, _, err := s.SnapshotCatalog(ctx, tenantID, env)
		if err != nil {
			return err
		}
		resources = live
	}
	if !snapshotHasKind(snap, "mcp_prompts") {
		_, live, _, err := s.SnapshotCatalog(ctx, tenantID, env)
		if err != nil {
			return err
		}
		prompts = live
	}
	if !snapshotHasKind(snap, "mcp_server_upstreams") {
		_, _, live, err := s.SnapshotCatalog(ctx, tenantID, env)
		if err != nil {
			return err
		}
		bindings = live
	}
	for i := range resources {
		resources[i].TenantID = tenantID
	}
	for i := range prompts {
		prompts[i].TenantID = tenantID
	}
	for i := range bindings {
		bindings[i].TenantID = tenantID
	}
	return s.store.ReplaceEnvironment(ctx, tenantID, env, upstreams, servers, tools, resources, prompts, bindings)
}

// Reconcile pushes snapshot MCP servers to Kong and retags owned objects.
func (s *MCPService) Reconcile(ctx context.Context, snap model.Snapshot) error {
	for i := range snap.MCPServers {
		server := snap.MCPServers[i]
		runtime, err := s.usesRuntime(ctx, &server)
		if err != nil {
			return err
		}
		if runtime {
			server.UpstreamURL = s.runtimeUpstream(server.ID)
		}
		if err := s.pushServer(ctx, &server); err != nil {
			return err
		}
	}
	return nil
}

// RestoreKongIDs copies last-success Kong identifiers back onto desired MCP rows.
func (s *MCPService) RestoreKongIDs(ctx context.Context, previous, desired model.Snapshot) error {
	prev := map[string]model.MCPServer{}
	for _, server := range previous.MCPServers {
		prev[server.ID] = server
	}
	for _, server := range desired.MCPServers {
		current, err := s.store.GetServer(ctx, server.ID)
		if err != nil {
			continue
		}
		want := model.MCPServer{}
		if item, ok := prev[server.ID]; ok {
			want = item
		}
		if current.KongServiceID == want.KongServiceID && current.KongRouteID == want.KongRouteID &&
			current.KongAuthPluginID == want.KongAuthPluginID && current.KongRatePluginID == want.KongRatePluginID &&
			current.KongTransformPluginID == want.KongTransformPluginID &&
			current.KongLogPluginID == want.KongLogPluginID {
			continue
		}
		current.KongServiceID = want.KongServiceID
		current.KongRouteID = want.KongRouteID
		current.KongAuthPluginID = want.KongAuthPluginID
		current.KongRatePluginID = want.KongRatePluginID
		current.KongTransformPluginID = want.KongTransformPluginID
		current.KongLogPluginID = want.KongLogPluginID
		if err := s.store.UpdateServer(ctx, current); err != nil {
			return err
		}
	}
	return nil
}

func (s *MCPService) runtimeTools(ctx context.Context, server *model.MCPServer) ([]model.MCPTool, error) {
	if LiveSync(server.Env) || s.deployed == nil {
		return s.store.ListEnabledTools(ctx, server.ID)
	}
	snap, ok, err := s.deployed.LatestSucceededSnapshot(ctx, server.TenantID, server.Env)
	if err != nil {
		return nil, err
	}
	if !ok || snap == nil {
		return []model.MCPTool{}, nil
	}
	out := make([]model.MCPTool, 0)
	for _, tool := range snap.MCPTools {
		if tool.ServerID == server.ID && tool.Enabled {
			out = append(out, tool)
		}
	}
	return out, nil
}

func (s *MCPService) runtimeToolByName(ctx context.Context, server *model.MCPServer, name string) (*model.MCPTool, error) {
	if LiveSync(server.Env) || s.deployed == nil {
		return s.store.GetToolByName(ctx, server.ID, name)
	}
	tools, err := s.runtimeTools(ctx, server)
	if err != nil {
		return nil, err
	}
	for i := range tools {
		if tools[i].Name == name {
			copy := tools[i]
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

// DeleteExtras removes Kong objects for MCP servers that are not in the desired snapshot.
func (s *MCPService) DeleteExtras(ctx context.Context, previous, desired model.Snapshot) error {
	keep := map[string]bool{}
	for _, server := range desired.MCPServers {
		keep[server.ID] = true
	}
	for i := range previous.MCPServers {
		server := previous.MCPServers[i]
		if keep[server.ID] {
			continue
		}
		if err := s.deleteServerFromKong(ctx, &server); err != nil {
			return err
		}
	}
	return nil
}
