package service

import (
	"context"
	"strings"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

func TestEffectiveServicePoliciesShowsScopesAndRateLimitConflict(t *testing.T) {
	store := &memDB{}
	ctx := context.Background()
	if err := store.Create(ctx, &model.Service{ID: "s1", TenantID: "t1", Name: "orders", Environment: "dev"}); err != nil {
		t.Fatal(err)
	}
	if err := (routeAdapter{store}).Create(ctx, &model.Route{
		ID: "r1", TenantID: "t1", ServiceID: "s1", Name: "orders-route", Paths: `["/orders"]`, Environment: "dev",
	}); err != nil {
		t.Fatal(err)
	}
	plugins := pluginAdapter{store}
	for _, plugin := range []model.Plugin{
		{ID: "p-svc", TenantID: "t1", Name: "svc-limit", PluginName: "rate-limiting", ServiceID: "s1", Config: `{"second":5}`, Enabled: true, Source: "system", Environment: "dev"},
		{ID: "p-route", TenantID: "t1", Name: "route-limit", PluginName: "rate-limiting", RouteID: "r1", Config: `{"second":2}`, Enabled: true, Source: "user", Environment: "dev"},
		{ID: "p-cors", TenantID: "t1", Name: "cors", PluginName: "cors", ServiceID: "s1", Config: `{}`, Enabled: true, Source: "user", Environment: "dev"},
		{ID: "p-off", TenantID: "t1", Name: "jwt", PluginName: "jwt", RouteID: "r1", Config: `{}`, Enabled: false, Source: "system", Environment: "dev"},
	} {
		item := plugin
		if err := plugins.Create(ctx, &item); err != nil {
			t.Fatal(err)
		}
	}
	gw := NewGatewayService(store, routeAdapter{store}, plugins, store, nil)
	view, err := gw.EffectiveServicePolicies(ctx, "s1", "t1")
	if err != nil {
		t.Fatal(err)
	}
	if view.Kind != "service" || len(view.Services) != 1 {
		t.Fatalf("view = %+v", view)
	}
	svc := view.Services[0]
	if len(svc.ServicePlugins) != 2 {
		t.Fatalf("service plugins = %+v", svc.ServicePlugins)
	}
	if len(svc.Routes) != 1 {
		t.Fatalf("routes = %+v", svc.Routes)
	}
	route := svc.Routes[0]
	if len(route.RoutePlugins) != 2 {
		t.Fatalf("route plugins = %+v", route.RoutePlugins)
	}
	if len(route.Enabled) != 3 {
		t.Fatalf("enabled = %+v", route.Enabled)
	}
	foundSystem := false
	for _, plugin := range route.Enabled {
		if plugin.ID == "p-svc" && plugin.SystemManaged {
			foundSystem = true
		}
		if plugin.ID == "p-off" {
			t.Fatal("disabled plugin should not be in the enabled set")
		}
	}
	if !foundSystem {
		t.Fatal("system-managed plugin missing from enabled set")
	}
	if len(view.Conflicts) != 1 || view.Conflicts[0].Kind != conflictDuplicateRateLimiting {
		t.Fatalf("conflicts = %+v", view.Conflicts)
	}
}

func TestEffectiveServicePoliciesRejectsOtherTenant(t *testing.T) {
	store := &memDB{}
	ctx := context.Background()
	if err := store.Create(ctx, &model.Service{ID: "s1", TenantID: "t1", Name: "orders", Environment: "dev"}); err != nil {
		t.Fatal(err)
	}
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, nil)
	if _, err := gw.EffectiveServicePolicies(ctx, "s1", "t2"); err == nil {
		t.Fatal("expected tenant isolation error")
	}
}

func TestAPICatalogEffectivePoliciesUsesMappings(t *testing.T) {
	svc, store, _, _ := catalogFixture()
	ctx := context.Background()
	created, err := svc.Create(ctx, &model.APICatalog{TenantID: "t1", Name: "Pet Store", Environment: "dev"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateMapping(ctx, created.ID, "t1", &model.APIGatewayMapping{ServiceID: "s1", RouteID: "r1"}); err != nil {
		t.Fatal(err)
	}
	plugins := &memPolicyPlugins{items: []model.Plugin{
		{ID: "p1", TenantID: "t1", Name: "limit", PluginName: "rate-limiting", ServiceID: "s1", Enabled: true, Source: "system", Config: "{}"},
		{ID: "p2", TenantID: "t1", Name: "route-limit", PluginName: "rate-limiting", RouteID: "r1", Enabled: true, Source: "user", Config: "{}"},
	}}
	svc.SetPlugins(plugins)
	view, err := svc.EffectivePolicies(ctx, created.ID, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if !view.Mapped || len(view.Services) != 1 || len(view.Conflicts) != 1 {
		t.Fatalf("view = %+v", view)
	}
	if _, err := svc.EffectivePolicies(ctx, created.ID, "t2"); err == nil {
		t.Fatal("expected tenant isolation error")
	}
	_ = store
}

func TestMCPEffectivePoliciesBadgesSystemPlugins(t *testing.T) {
	store := &memMCP{}
	catalog := &memDB{}
	mcp := newTestMCP(t, store, catalog, newFakeKong())
	rpm := 30
	server := &model.MCPServer{
		TenantID: "t1", Env: "dev", Name: "Docs", Slug: "docs", Mode: "rest_adapter",
		AuthType: "key-auth", RateLimitRPM: &rpm,
	}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatal(err)
	}
	view, err := mcp.EffectivePolicies(context.Background(), server.ID, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if view.Kind != "mcp" || len(view.RoutePlugins) < 3 {
		t.Fatalf("view = %+v", view)
	}
	for _, plugin := range view.RoutePlugins {
		if !plugin.SystemManaged {
			t.Fatalf("mcp plugin should be system-managed: %+v", plugin)
		}
		if plugin.PluginName == "request-transformer" && !strings.Contains(plugin.Config, redactedHeaderValue) {
			t.Fatalf("runtime secret leaked: %s", plugin.Config)
		}
	}
	if _, err := mcp.EffectivePolicies(context.Background(), server.ID, "t2"); err == nil {
		t.Fatal("expected tenant isolation error")
	}
}

type memPolicyPlugins struct {
	items []model.Plugin
}

func (m *memPolicyPlugins) Create(ctx context.Context, p *model.Plugin) error { return nil }
func (m *memPolicyPlugins) Update(ctx context.Context, p *model.Plugin) error { return nil }
func (m *memPolicyPlugins) Delete(ctx context.Context, id string) error       { return nil }
func (m *memPolicyPlugins) GetByID(ctx context.Context, id string) (*model.Plugin, error) {
	return nil, nil
}
func (m *memPolicyPlugins) List(ctx context.Context, tenantID, env string) ([]model.Plugin, error) {
	return m.items, nil
}
func (m *memPolicyPlugins) ListAll(ctx context.Context, env string) ([]model.Plugin, error) {
	return m.items, nil
}
func (m *memPolicyPlugins) ListByRoute(ctx context.Context, routeID string) ([]model.Plugin, error) {
	out := make([]model.Plugin, 0)
	for _, item := range m.items {
		if item.RouteID == routeID {
			out = append(out, item)
		}
	}
	return out, nil
}
func (m *memPolicyPlugins) ListByService(ctx context.Context, serviceID string) ([]model.Plugin, error) {
	out := make([]model.Plugin, 0)
	for _, item := range m.items {
		if item.ServiceID == serviceID || item.RouteID != "" {
			out = append(out, item)
		}
	}
	return out, nil
}
