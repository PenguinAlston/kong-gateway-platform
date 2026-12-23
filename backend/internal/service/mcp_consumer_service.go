package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

const (
	mcpConsumerStatusActive   = "active"
	mcpConsumerStatusDisabled = "disabled"
	mcpToolAuthAllow          = "allow"
	mcpToolAuthDeny           = "deny"
)

var mcpConsumerSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// MCPConsumerStore persists MCP client identities and tool grants.
type MCPConsumerStore interface {
	Create(ctx context.Context, item *model.MCPConsumer) error
	Update(ctx context.Context, item *model.MCPConsumer) error
	Delete(ctx context.Context, id string) error
	GetByID(ctx context.Context, id string) (*model.MCPConsumer, error)
	GetByAppID(ctx context.Context, appID string) (*model.MCPConsumer, error)
	List(ctx context.Context, tenantID string) ([]model.MCPConsumer, error)
	ListAll(ctx context.Context) ([]model.MCPConsumer, error)
	ListGrants(ctx context.Context, tenantID, consumerID, serverID string) ([]model.MCPToolGrant, error)
	ListGrantsByConsumerServer(ctx context.Context, consumerID, serverID string) ([]model.MCPToolGrant, error)
	ReplaceGrants(ctx context.Context, tenantID, consumerID, serverID string, grants []model.MCPToolGrant) error
}

// MCPConsumerApps resolves and creates the App that owns MCP client credentials.
type MCPConsumerApps interface {
	Get(ctx context.Context, id, callerTenant string) (*model.ConsumerApp, error)
	Create(ctx context.Context, item *model.ConsumerApp) (*model.ConsumerApp, error)
	ResolveForIssue(ctx context.Context, tenantID, appID string) (*model.ConsumerApp, error)
}

// MCPConsumerAppLookup finds Apps from Kong consumer identity.
type MCPConsumerAppLookup interface {
	GetByKongUsername(ctx context.Context, username string) (*model.ConsumerApp, error)
	GetByKongConsumerID(ctx context.Context, consumerID string) (*model.ConsumerApp, error)
}

// MCPConsumerServers loads Gateway Servers and tools for grants and client config.
type MCPConsumerServers interface {
	GetServer(ctx context.Context, id string) (*model.MCPServer, error)
	UpdateServer(ctx context.Context, s *model.MCPServer) error
	GetTool(ctx context.Context, id string) (*model.MCPTool, error)
	ListTools(ctx context.Context, tenantID, serverID string) ([]model.MCPTool, error)
}

// MCPAPIKeyLookup lists active API keys so the runtime can identify a caller.
type MCPAPIKeyLookup interface {
	ListActiveAPIKeys(ctx context.Context, tenantID string) ([]model.Credential, error)
}

// MCPConsumerService manages MCP client identities, credentials binding, and tool grants.
type MCPConsumerService struct {
	store    MCPConsumerStore
	apps     MCPConsumerApps
	appFind  MCPConsumerAppLookup
	servers  MCPConsumerServers
	keys     MCPAPIKeyLookup
	hashKey  []byte
	auditor  Auditor
	decorate func(ctx context.Context, server *model.MCPServer) error
}

func NewMCPConsumerService(store MCPConsumerStore, apps MCPConsumerApps, appFind MCPConsumerAppLookup, servers MCPConsumerServers, keys MCPAPIKeyLookup, hashSecret string) *MCPConsumerService {
	return &MCPConsumerService{store: store, apps: apps, appFind: appFind, servers: servers, keys: keys, hashKey: []byte(hashSecret)}
}

func (s *MCPConsumerService) SetAuditor(auditor Auditor) {
	s.auditor = auditor
}

func (s *MCPConsumerService) SetServerDecorator(decorate func(ctx context.Context, server *model.MCPServer) error) {
	s.decorate = decorate
}

func (s *MCPConsumerService) List(ctx context.Context, tenantID string) ([]model.MCPConsumer, error) {
	if err := requireTenantID(tenantID); err != nil {
		return nil, err
	}
	return s.store.List(ctx, tenantID)
}

func (s *MCPConsumerService) ListAll(ctx context.Context) ([]model.MCPConsumer, error) {
	return s.store.ListAll(ctx)
}

func (s *MCPConsumerService) Get(ctx context.Context, id, callerTenant string) (*model.MCPConsumer, error) {
	item, err := s.store.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := authorizeRead(ctx, item.TenantID, callerTenant); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *MCPConsumerService) Create(ctx context.Context, item *model.MCPConsumer) (*model.MCPConsumer, error) {
	if err := s.prepare(item, true); err != nil {
		return nil, err
	}
	app, createdApp, err := s.resolveApp(ctx, item)
	if err != nil {
		return nil, err
	}
	item.AppID = app.ID
	item.AppName = app.Name
	item.KongUsername = app.KongUsername
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	if err := s.store.Create(ctx, item); err != nil {
		if createdApp {
			if delErr := s.deleteCreatedApp(ctx, app); delErr != nil {
				return nil, fmt.Errorf("%w; app cleanup: %v", err, delErr)
			}
		}
		return nil, err
	}
	if err := recordChange(ctx, s.auditor, "mcp_consumer.create", "mcp_consumer", item.ID, item.TenantID, nil, item); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *MCPConsumerService) Update(ctx context.Context, incoming *model.MCPConsumer, callerTenant string) (*model.MCPConsumer, error) {
	prev, err := s.store.GetByID(ctx, incoming.ID)
	if err != nil {
		return nil, err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return nil, err
	}
	next := *prev
	if strings.TrimSpace(incoming.Name) != "" {
		next.Name = incoming.Name
	}
	next.Description = incoming.Description
	if incoming.Status != "" {
		next.Status = incoming.Status
	}
	if incoming.Slug != "" && incoming.Slug != prev.Slug {
		return nil, fmt.Errorf("%w: mcp consumer slug cannot change after create", ErrInvalid)
	}
	if incoming.AppID != "" && incoming.AppID != prev.AppID {
		return nil, fmt.Errorf("%w: mcp consumer app cannot change after create", ErrInvalid)
	}
	if err := s.prepare(&next, false); err != nil {
		return nil, err
	}
	if err := s.store.Update(ctx, &next); err != nil {
		return nil, err
	}
	if err := recordChange(ctx, s.auditor, "mcp_consumer.update", "mcp_consumer", next.ID, next.TenantID, prev, next); err != nil {
		return nil, err
	}
	return &next, nil
}

func (s *MCPConsumerService) Delete(ctx context.Context, id, callerTenant string) error {
	prev, err := s.store.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return err
	}
	if err := s.store.Delete(ctx, prev.ID); err != nil {
		return err
	}
	return recordChange(ctx, s.auditor, "mcp_consumer.delete", "mcp_consumer", prev.ID, prev.TenantID, prev, nil)
}

func (s *MCPConsumerService) ClientConfig(ctx context.Context, serverID, consumerID, callerTenant string) (*model.MCPClientConfig, error) {
	server, err := s.servers.GetServer(ctx, serverID)
	if err != nil {
		return nil, err
	}
	if err := authorizeRead(ctx, server.TenantID, callerTenant); err != nil {
		return nil, err
	}
	if s.decorate != nil {
		if err := s.decorate(ctx, server); err != nil {
			return nil, err
		}
	}
	cfg := &model.MCPClientConfig{
		ServerID:   server.ID,
		GatewayURL: server.GatewayURL,
		AuthType:   server.AuthType,
	}
	if cfg.GatewayURL == "" {
		cfg.GatewayURL = server.GatewayPath
	}
	headers := map[string]string{}
	switch server.AuthType {
	case "jwt":
		headers["Authorization"] = "Bearer <JWT>"
	case "none":
	default:
		headers["apikey"] = "<API_KEY>"
	}
	entry := map[string]any{"url": cfg.GatewayURL, "headers": headers}
	if strings.TrimSpace(consumerID) != "" {
		consumer, err := s.Get(ctx, consumerID, callerTenant)
		if err != nil {
			return nil, err
		}
		if consumer.TenantID != server.TenantID {
			return nil, ErrForbidden
		}
		cfg.ConsumerID = consumer.ID
		cfg.ConsumerName = consumer.Name
		cfg.ConsumerSlug = consumer.Slug
		cfg.AppID = consumer.AppID
		entry["consumer"] = consumer.Slug
		entry["consumer_id"] = consumer.ID
		entry["app_id"] = consumer.AppID
	}
	name := server.Slug
	if name == "" {
		name = server.Name
	}
	cfg.MCPServers = map[string]any{name: entry}
	return cfg, nil
}

func (s *MCPConsumerService) GetToolAuth(ctx context.Context, serverID, callerTenant string) (*model.MCPToolAuth, error) {
	server, err := s.servers.GetServer(ctx, serverID)
	if err != nil {
		return nil, err
	}
	if err := authorizeRead(ctx, server.TenantID, callerTenant); err != nil {
		return nil, err
	}
	return describeToolAuth(server), nil
}

func (s *MCPConsumerService) SetToolAuth(ctx context.Context, serverID, mode, callerTenant string) (*model.MCPToolAuth, error) {
	server, err := s.servers.GetServer(ctx, serverID)
	if err != nil {
		return nil, err
	}
	if err := authorize(server.TenantID, callerTenant); err != nil {
		return nil, err
	}
	mode = strings.TrimSpace(mode)
	if mode != mcpToolAuthAllow && mode != mcpToolAuthDeny {
		return nil, fmt.Errorf("%w: tool_auth_mode must be allow or deny", ErrInvalid)
	}
	prev := *server
	server.ToolAuthMode = mode
	if err := s.servers.UpdateServer(ctx, server); err != nil {
		return nil, err
	}
	if err := recordChange(ctx, s.auditor, "mcp.tool_auth.update", "mcp_server", server.ID, server.TenantID, map[string]string{"tool_auth_mode": toolAuthMode(prev.ToolAuthMode)}, map[string]string{"tool_auth_mode": mode}); err != nil {
		return nil, err
	}
	return describeToolAuth(server), nil
}

func (s *MCPConsumerService) ListGrants(ctx context.Context, consumerID, serverID, callerTenant string) ([]model.MCPToolGrant, error) {
	consumer, err := s.Get(ctx, consumerID, callerTenant)
	if err != nil {
		return nil, err
	}
	if serverID != "" {
		server, err := s.servers.GetServer(ctx, serverID)
		if err != nil {
			return nil, err
		}
		if server.TenantID != consumer.TenantID {
			return nil, ErrForbidden
		}
	}
	list, err := s.store.ListGrants(ctx, consumer.TenantID, consumer.ID, serverID)
	if err != nil {
		return nil, err
	}
	if list == nil {
		list = []model.MCPToolGrant{}
	}
	return list, nil
}

func (s *MCPConsumerService) ReplaceGrants(ctx context.Context, consumerID, serverID string, toolIDs []string, callerTenant string) ([]model.MCPToolGrant, error) {
	consumer, err := s.store.GetByID(ctx, consumerID)
	if err != nil {
		return nil, err
	}
	if err := authorize(consumer.TenantID, callerTenant); err != nil {
		return nil, err
	}
	server, err := s.servers.GetServer(ctx, serverID)
	if err != nil {
		return nil, err
	}
	if server.TenantID != consumer.TenantID {
		return nil, ErrForbidden
	}
	prev, err := s.store.ListGrantsByConsumerServer(ctx, consumer.ID, server.ID)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	grants := make([]model.MCPToolGrant, 0, len(toolIDs))
	for _, toolID := range toolIDs {
		toolID = strings.TrimSpace(toolID)
		if toolID == "" || seen[toolID] {
			continue
		}
		tool, err := s.servers.GetTool(ctx, toolID)
		if err != nil {
			return nil, err
		}
		if tool.TenantID != consumer.TenantID || tool.ServerID != server.ID {
			return nil, fmt.Errorf("%w: tool does not belong to this MCP server", ErrInvalid)
		}
		seen[toolID] = true
		grants = append(grants, model.MCPToolGrant{
			ID: uuid.NewString(), TenantID: consumer.TenantID, ConsumerID: consumer.ID, ServerID: server.ID, ToolID: tool.ID, ToolName: tool.Name,
		})
	}
	if err := s.store.ReplaceGrants(ctx, consumer.TenantID, consumer.ID, server.ID, grants); err != nil {
		return nil, err
	}
	if err := recordChange(ctx, s.auditor, "mcp_tool_grant.replace", "mcp_consumer", consumer.ID, consumer.TenantID, prev, grants); err != nil {
		return nil, err
	}
	return s.store.ListGrantsByConsumerServer(ctx, consumer.ID, server.ID)
}

func (s *MCPConsumerService) ResolveCaller(ctx context.Context, server *model.MCPServer, creds MCPCallCredentials) (*model.MCPConsumer, error) {
	if server == nil {
		return nil, fmt.Errorf("%w: mcp server is required", ErrInvalid)
	}
	app, err := s.lookupApp(ctx, server.TenantID, creds)
	if err != nil {
		return nil, err
	}
	if app == nil {
		return nil, nil
	}
	if app.TenantID != server.TenantID {
		return nil, ErrForbidden
	}
	consumer, err := s.store.GetByAppID(ctx, app.ID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if consumer.TenantID != server.TenantID {
		return nil, ErrForbidden
	}
	return consumer, nil
}

func (s *MCPConsumerService) AllowedTools(ctx context.Context, server *model.MCPServer, consumer *model.MCPConsumer, tools []model.MCPTool) ([]model.MCPTool, error) {
	allowed := make([]model.MCPTool, 0, len(tools))
	for _, tool := range tools {
		ok, err := s.toolAllowed(ctx, server, consumer, tool)
		if err != nil {
			return nil, err
		}
		if ok {
			allowed = append(allowed, tool)
		}
	}
	return allowed, nil
}

func (s *MCPConsumerService) AuthorizeTool(ctx context.Context, server *model.MCPServer, consumer *model.MCPConsumer, tool model.MCPTool) error {
	ok, err := s.toolAllowed(ctx, server, consumer, tool)
	if err != nil {
		return err
	}
	if ok {
		return nil
	}
	return ErrForbidden
}

func (s *MCPConsumerService) RecordDeniedCall(ctx context.Context, server *model.MCPServer, consumer *model.MCPConsumer, toolName, reason string) {
	if s.auditor == nil || server == nil {
		return
	}
	after := map[string]string{
		"server_id": server.ID,
		"tool":      toolName,
		"reason":    reason,
		"mode":      toolAuthMode(server.ToolAuthMode),
	}
	resourceID := server.ID
	if consumer != nil {
		after["consumer_id"] = consumer.ID
		after["consumer_slug"] = consumer.Slug
		resourceID = consumer.ID
	}
	if err := recordChange(ctx, s.auditor, "mcp.tool.denied", "mcp_tool", resourceID, server.TenantID, nil, after); err != nil {
		return
	}
}

func (s *MCPConsumerService) toolAllowed(ctx context.Context, server *model.MCPServer, consumer *model.MCPConsumer, tool model.MCPTool) (bool, error) {
	mode := toolAuthMode(server.ToolAuthMode)
	if consumer != nil && consumer.Status != mcpConsumerStatusActive {
		return false, nil
	}
	if consumer == nil {
		return mode == mcpToolAuthAllow, nil
	}
	grants, err := s.store.ListGrantsByConsumerServer(ctx, consumer.ID, server.ID)
	if err != nil {
		return false, err
	}
	if mode == mcpToolAuthAllow && len(grants) == 0 {
		return true, nil
	}
	for _, grant := range grants {
		if grant.ToolID == tool.ID {
			return true, nil
		}
	}
	return false, nil
}

func (s *MCPConsumerService) lookupApp(ctx context.Context, tenantID string, creds MCPCallCredentials) (*model.ConsumerApp, error) {
	if s.appFind != nil {
		if username := strings.TrimSpace(creds.ConsumerUsername); username != "" {
			app, err := s.appFind.GetByKongUsername(ctx, username)
			if err == nil {
				return app, nil
			}
			if !errors.Is(err, repository.ErrNotFound) {
				return nil, err
			}
		}
		if consumerID := strings.TrimSpace(creds.ConsumerID); consumerID != "" {
			app, err := s.appFind.GetByKongConsumerID(ctx, consumerID)
			if err == nil {
				return app, nil
			}
			if !errors.Is(err, repository.ErrNotFound) {
				return nil, err
			}
		}
	}
	if s.keys == nil || strings.TrimSpace(creds.APIKey) == "" {
		return nil, nil
	}
	list, err := s.keys.ListActiveAPIKeys(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if !VerifyAPIKey(s.hashKey, list[i].KeyHash, creds.APIKey) {
			continue
		}
		if list[i].AppID == "" || s.apps == nil {
			return nil, nil
		}
		return s.apps.ResolveForIssue(ctx, tenantID, list[i].AppID)
	}
	return nil, nil
}

func (s *MCPConsumerService) resolveApp(ctx context.Context, item *model.MCPConsumer) (*model.ConsumerApp, bool, error) {
	if s.apps == nil {
		return nil, false, fmt.Errorf("%w: app service is required", ErrInvalid)
	}
	if strings.TrimSpace(item.AppID) != "" {
		app, err := s.apps.ResolveForIssue(ctx, item.TenantID, item.AppID)
		if err != nil {
			return nil, false, err
		}
		existing, err := s.store.GetByAppID(ctx, app.ID)
		if err == nil && existing != nil {
			return nil, false, fmt.Errorf("%w: app is already bound to an MCP consumer", ErrConflict)
		}
		if err != nil && !errors.Is(err, repository.ErrNotFound) {
			return nil, false, err
		}
		return app, false, nil
	}
	slug := "mcp-" + item.Slug
	if len(slug) > 63 {
		slug = slug[:63]
	}
	app, err := s.apps.Create(ctx, &model.ConsumerApp{
		TenantID:    item.TenantID,
		Name:        item.Name,
		Slug:        slug,
		Description: "MCP consumer " + item.Slug,
		Status:      appStatusActive,
	})
	if err != nil {
		return nil, false, err
	}
	return app, true, nil
}

type mcpConsumerAppDeleter interface {
	Delete(ctx context.Context, id, callerTenant string) error
}

func (s *MCPConsumerService) deleteCreatedApp(ctx context.Context, app *model.ConsumerApp) error {
	deleter, ok := s.apps.(mcpConsumerAppDeleter)
	if !ok || app == nil {
		return nil
	}
	return deleter.Delete(ctx, app.ID, app.TenantID)
}

func (s *MCPConsumerService) prepare(item *model.MCPConsumer, creating bool) error {
	if err := requireTenantID(item.TenantID); err != nil {
		return err
	}
	item.Name = strings.TrimSpace(item.Name)
	item.Slug = strings.TrimSpace(strings.ToLower(item.Slug))
	item.Description = strings.TrimSpace(item.Description)
	item.AppID = strings.TrimSpace(item.AppID)
	if item.Name == "" {
		return fmt.Errorf("%w: name is required", ErrInvalid)
	}
	if creating {
		if item.Slug == "" {
			item.Slug = appSlugFromName(item.Name)
		}
		if !mcpConsumerSlugPattern.MatchString(item.Slug) {
			return fmt.Errorf("%w: slug must be lowercase letters, digits, or hyphens", ErrInvalid)
		}
	}
	if item.Status == "" {
		item.Status = mcpConsumerStatusActive
	}
	if item.Status != mcpConsumerStatusActive && item.Status != mcpConsumerStatusDisabled {
		return fmt.Errorf("%w: status must be active or disabled", ErrInvalid)
	}
	return nil
}

func describeToolAuth(server *model.MCPServer) *model.MCPToolAuth {
	mode := toolAuthMode(server.ToolAuthMode)
	effect := "Consumers with no grants keep every enabled tool. A consumer that has grants is limited to that subset."
	if mode == mcpToolAuthDeny {
		effect = "Consumers can call only granted tools. Unidentified callers receive no tools."
	}
	return &model.MCPToolAuth{
		ServerID:    server.ID,
		Mode:        mode,
		Default:     mode,
		GrantEffect: effect,
		Enforcement: "rest_adapter runtime tools/list and tools/call enforce grants. proxy mode forwards to the upstream and does not filter tools.",
		AppliesTo:   "rest_adapter",
	}
}

func toolAuthMode(mode string) string {
	if mode == mcpToolAuthDeny {
		return mcpToolAuthDeny
	}
	return mcpToolAuthAllow
}
