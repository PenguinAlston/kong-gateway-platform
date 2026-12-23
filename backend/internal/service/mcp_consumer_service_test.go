package service

import (
	"context"
	"sync"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

type memMCPConsumers struct {
	mu     sync.Mutex
	items  []model.MCPConsumer
	grants []model.MCPToolGrant
}

func (m *memMCPConsumers) Create(ctx context.Context, item *model.MCPConsumer) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if item.ID == "" {
		item.ID = "mcp-consumer-" + item.Slug
	}
	for _, existing := range m.items {
		if existing.TenantID == item.TenantID && (existing.Slug == item.Slug || existing.AppID == item.AppID) {
			return ErrConflict
		}
	}
	m.items = append(m.items, *item)
	return nil
}

func (m *memMCPConsumers) Update(ctx context.Context, item *model.MCPConsumer) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.items {
		if m.items[i].ID == item.ID {
			m.items[i] = *item
			return nil
		}
	}
	return repository.ErrNotFound
}

func (m *memMCPConsumers) Delete(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := m.items[:0]
	found := false
	for _, item := range m.items {
		if item.ID == id {
			found = true
			continue
		}
		next = append(next, item)
	}
	m.items = next
	if !found {
		return repository.ErrNotFound
	}
	kept := m.grants[:0]
	for _, grant := range m.grants {
		if grant.ConsumerID != id {
			kept = append(kept, grant)
		}
	}
	m.grants = kept
	return nil
}

func (m *memMCPConsumers) GetByID(ctx context.Context, id string) (*model.MCPConsumer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, item := range m.items {
		if item.ID == id {
			copy := item
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (m *memMCPConsumers) GetByAppID(ctx context.Context, appID string) (*model.MCPConsumer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, item := range m.items {
		if item.AppID == appID {
			copy := item
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (m *memMCPConsumers) List(ctx context.Context, tenantID string) ([]model.MCPConsumer, error) {
	if tenantID == "" {
		return nil, repository.ErrTenantRequired
	}
	return m.list(tenantID, false)
}

func (m *memMCPConsumers) ListAll(ctx context.Context) ([]model.MCPConsumer, error) {
	return m.list("", true)
}

func (m *memMCPConsumers) list(tenantID string, all bool) ([]model.MCPConsumer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.MCPConsumer, 0)
	for _, item := range m.items {
		if all || item.TenantID == tenantID {
			out = append(out, item)
		}
	}
	return out, nil
}

func (m *memMCPConsumers) ListGrants(ctx context.Context, tenantID, consumerID, serverID string) ([]model.MCPToolGrant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.MCPToolGrant, 0)
	for _, grant := range m.grants {
		if grant.TenantID != tenantID {
			continue
		}
		if consumerID != "" && grant.ConsumerID != consumerID {
			continue
		}
		if serverID != "" && grant.ServerID != serverID {
			continue
		}
		out = append(out, grant)
	}
	return out, nil
}

func (m *memMCPConsumers) ListGrantsByConsumerServer(ctx context.Context, consumerID, serverID string) ([]model.MCPToolGrant, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.MCPToolGrant, 0)
	for _, grant := range m.grants {
		if grant.ConsumerID == consumerID && grant.ServerID == serverID {
			out = append(out, grant)
		}
	}
	return out, nil
}

func (m *memMCPConsumers) ReplaceGrants(ctx context.Context, tenantID, consumerID, serverID string, grants []model.MCPToolGrant) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := m.grants[:0]
	for _, grant := range m.grants {
		if grant.ConsumerID == consumerID && grant.ServerID == serverID {
			continue
		}
		kept = append(kept, grant)
	}
	m.grants = append(kept, grants...)
	return nil
}

type memAppLookup struct {
	apps *memApps
}

func (m memAppLookup) GetByKongUsername(ctx context.Context, username string) (*model.ConsumerApp, error) {
	list, err := m.apps.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	for _, item := range list {
		if item.KongUsername == username {
			copy := item
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (m memAppLookup) GetByKongConsumerID(ctx context.Context, consumerID string) (*model.ConsumerApp, error) {
	list, err := m.apps.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	for _, item := range list {
		if item.KongConsumerID == consumerID {
			copy := item
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

type memAPIKeys struct {
	items []model.Credential
}

func (m *memAPIKeys) ListActiveAPIKeys(ctx context.Context, tenantID string) ([]model.Credential, error) {
	out := make([]model.Credential, 0)
	for _, item := range m.items {
		if item.TenantID == tenantID && item.Status == "active" && item.Type == "api_key" {
			out = append(out, item)
		}
	}
	return out, nil
}

func newTestMCPConsumers(t *testing.T) (*MCPConsumerService, *memMCPConsumers, *memApps, *memMCP, *MCPService) {
	t.Helper()
	apps := &memApps{}
	appSvc := NewAppService(apps, nil, nil)
	store := &memMCP{}
	catalog := &memDB{}
	mcp := newTestMCP(t, store, catalog, newFakeKong())
	svc := NewMCPConsumerService(&memMCPConsumers{}, appSvc, memAppLookup{apps: apps}, store, &memAPIKeys{}, "hash-secret")
	return svc, svc.store.(*memMCPConsumers), apps, store, mcp
}

func TestMCPConsumerCreateBindsAppAndClientConfig(t *testing.T) {
	svc, _, _, store, mcp := newTestMCPConsumers(t)
	server := &model.MCPServer{TenantID: "t1", Env: "dev", Name: "Orders MCP", Slug: "orders", Mode: "rest_adapter"}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatal(err)
	}
	consumer, err := svc.Create(context.Background(), &model.MCPConsumer{TenantID: "t1", Name: "Cursor", Slug: "cursor"})
	if err != nil {
		t.Fatal(err)
	}
	if consumer.AppID == "" || consumer.KongUsername == "" {
		t.Fatalf("consumer missing app binding: %+v", consumer)
	}
	if consumer.KongUsername != AppConsumerUsername("t1", "mcp-cursor", false) {
		t.Fatalf("kong username = %s", consumer.KongUsername)
	}
	cfg, err := svc.ClientConfig(context.Background(), server.ID, consumer.ID, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ConsumerID != consumer.ID || cfg.AppID != consumer.AppID {
		t.Fatalf("client config = %+v", cfg)
	}
	entry, _ := cfg.MCPServers["orders"].(map[string]any)
	if entry["consumer"] != "cursor" {
		t.Fatalf("client config entry = %v", entry)
	}
	if _, err := store.GetServer(context.Background(), server.ID); err != nil {
		t.Fatal(err)
	}
}

func TestMCPConsumerRejectsCrossTenantRead(t *testing.T) {
	svc, _, _, _, _ := newTestMCPConsumers(t)
	consumer, err := svc.Create(context.Background(), &model.MCPConsumer{TenantID: "t1", Name: "Cursor", Slug: "cursor"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Get(context.Background(), consumer.ID, "t2"); err == nil {
		t.Fatal("expected cross-tenant read to fail")
	}
}

func TestMCPToolAuthDefaultAllowAndDeny(t *testing.T) {
	svc, consumers, apps, store, mcp := newTestMCPConsumers(t)
	audit := &memAuditor{}
	svc.SetAuditor(audit)
	server := &model.MCPServer{TenantID: "t1", Env: "dev", Name: "Orders MCP", Slug: "orders", Mode: "rest_adapter"}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatal(err)
	}
	auth, err := svc.GetToolAuth(context.Background(), server.ID, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if auth.Mode != "allow" || auth.Default != "allow" {
		t.Fatalf("default tool auth = %+v", auth)
	}
	toolA := &model.MCPTool{ID: "tool-a", TenantID: "t1", ServerID: server.ID, Name: "get_order", Enabled: true}
	toolB := &model.MCPTool{ID: "tool-b", TenantID: "t1", ServerID: server.ID, Name: "list_orders", Enabled: true}
	if err := store.CreateTool(context.Background(), toolA); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateTool(context.Background(), toolB); err != nil {
		t.Fatal(err)
	}
	consumer, err := svc.Create(context.Background(), &model.MCPConsumer{TenantID: "t1", Name: "Cursor", Slug: "cursor"})
	if err != nil {
		t.Fatal(err)
	}
	app, err := apps.GetByID(context.Background(), consumer.AppID)
	if err != nil {
		t.Fatal(err)
	}
	app.KongUsername = consumer.KongUsername
	app.KongConsumerID = "kong-consumer-1"
	if err := apps.Update(context.Background(), app); err != nil {
		t.Fatal(err)
	}

	allowed, err := svc.AllowedTools(context.Background(), server, consumer, []model.MCPTool{*toolA, *toolB})
	if err != nil {
		t.Fatal(err)
	}
	if len(allowed) != 2 {
		t.Fatalf("default allow without grants = %d", len(allowed))
	}

	if _, err := svc.ReplaceGrants(context.Background(), consumer.ID, server.ID, []string{toolA.ID}, "t1"); err != nil {
		t.Fatal(err)
	}
	allowed, err = svc.AllowedTools(context.Background(), server, consumer, []model.MCPTool{*toolA, *toolB})
	if err != nil {
		t.Fatal(err)
	}
	if len(allowed) != 1 || allowed[0].ID != toolA.ID {
		t.Fatalf("granted subset = %+v", allowed)
	}
	if err := svc.AuthorizeTool(context.Background(), server, consumer, *toolB); err == nil {
		t.Fatal("expected ungranted tool to be denied")
	}

	if _, err := svc.SetToolAuth(context.Background(), server.ID, "deny", "t1"); err != nil {
		t.Fatal(err)
	}
	updated, err := store.GetServer(context.Background(), server.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ReplaceGrants(context.Background(), consumer.ID, server.ID, nil, "t1"); err != nil {
		t.Fatal(err)
	}
	allowed, err = svc.AllowedTools(context.Background(), updated, consumer, []model.MCPTool{*toolA, *toolB})
	if err != nil {
		t.Fatal(err)
	}
	if len(allowed) != 0 {
		t.Fatalf("default deny without grants = %+v", allowed)
	}
	unidentified, err := svc.AllowedTools(context.Background(), updated, nil, []model.MCPTool{*toolA})
	if err != nil {
		t.Fatal(err)
	}
	if len(unidentified) != 0 {
		t.Fatalf("deny mode unidentified = %+v", unidentified)
	}

	resolved, err := svc.ResolveCaller(context.Background(), updated, MCPCallCredentials{ConsumerUsername: consumer.KongUsername})
	if err != nil {
		t.Fatal(err)
	}
	if resolved == nil || resolved.ID != consumer.ID {
		t.Fatalf("resolved consumer = %+v", resolved)
	}
	_ = consumers
}

func TestMCPRuntimeEnforcesToolGrantsAndAuditsDeniedCalls(t *testing.T) {
	svc, _, apps, store, mcp := newTestMCPConsumers(t)
	audit := &memAuditor{}
	svc.SetAuditor(audit)
	server := &model.MCPServer{TenantID: "t1", Env: "dev", Name: "Orders MCP", Slug: "orders", Mode: "rest_adapter"}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateTool(context.Background(), &model.MCPTool{
		ID: "tool-a", TenantID: "t1", ServerID: server.ID, Name: "get_order", HTTPMethod: "GET",
		PathTemplate: "/api/v1/orders", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateTool(context.Background(), &model.MCPTool{
		ID: "tool-b", TenantID: "t1", ServerID: server.ID, Name: "list_orders", HTTPMethod: "GET",
		PathTemplate: "/api/v1/orders", Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	consumer, err := svc.Create(context.Background(), &model.MCPConsumer{TenantID: "t1", Name: "Cursor", Slug: "cursor"})
	if err != nil {
		t.Fatal(err)
	}
	app, err := apps.GetByID(context.Background(), consumer.AppID)
	if err != nil {
		t.Fatal(err)
	}
	app.KongUsername = consumer.KongUsername
	if err := apps.Update(context.Background(), app); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetToolAuth(context.Background(), server.ID, "deny", "t1"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ReplaceGrants(context.Background(), consumer.ID, server.ID, []string{"tool-a"}, "t1"); err != nil {
		t.Fatal(err)
	}
	runtime, err := NewMCPRuntime(mcp, "http://127.0.0.1:8000")
	if err != nil {
		t.Fatal(err)
	}
	runtime.SetConsumers(svc)
	creds := MCPCallCredentials{ConsumerUsername: consumer.KongUsername}

	_, payload := runtime.Handle(context.Background(), server.ID, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`), creds)
	listed := payload.(jsonRPCResponse).Result.(map[string]any)["tools"].([]map[string]any)
	if len(listed) != 1 || listed[0]["name"] != "get_order" {
		t.Fatalf("tools/list = %+v", payload)
	}

	_, payload = runtime.Handle(context.Background(), server.ID, []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"list_orders","arguments":{}}}`), creds)
	called := payload.(jsonRPCResponse).Result.(mcpToolCallResult)
	if !called.IsError || called.Content[0].Text != "tool call denied" {
		t.Fatalf("denied call = %+v", called)
	}
	found := false
	for _, action := range audit.actions() {
		if action == "mcp.tool.denied" {
			found = true
		}
	}
	if !found {
		t.Fatalf("denied call was not audited: %+v", audit.actions())
	}
}
