package service

import (
	"context"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

func TestShouldAlert(t *testing.T) {
	fired, value, err := ShouldAlert("error_rate", 5, 100, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !fired || value != 10 {
		t.Fatalf("fired=%v value=%v", fired, value)
	}
	fired, _, err = ShouldAlert("latency_ms", 200, 4, 0, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if !fired {
		t.Fatal("expected latency alert")
	}
	fired, _, err = ShouldAlert("error_rate", 50, 0, 0, 0)
	if err != nil || fired {
		t.Fatalf("empty traffic fired=%v err=%v", fired, err)
	}
}

func TestSnapshotToDeckSkipsManagedPlugins(t *testing.T) {
	file, err := snapshotToDeck(model.Snapshot{
		Environment: "dev",
		Services:    []model.Service{{ID: "s1", Name: "api", Protocol: "http", Host: "example.com", Port: 80, Path: "/"}},
		Routes:      []model.Route{{ID: "r1", ServiceID: "s1", Name: "users", Paths: `["/users"]`, Methods: `["GET"]`, StripPath: true}},
		Plugins: []model.Plugin{
			{ID: "p1", ServiceID: "s1", PluginName: "request-transformer", Config: `{"add":{"headers":["X-Test:1"]}}`},
			{ID: "p2", RouteID: "r1", PluginName: "rate-limiting", Config: `{"second":10}`},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(file.Services) != 1 || len(file.Services[0].Plugins) != 1 {
		t.Fatalf("services = %+v", file.Services)
	}
	if file.Services[0].Plugins[0].Name != "request-transformer" {
		t.Fatalf("plugin = %s", file.Services[0].Plugins[0].Name)
	}
	if len(file.Services[0].Routes) != 1 || len(file.Services[0].Routes[0].Plugins) != 0 {
		t.Fatalf("routes = %+v", file.Services[0].Routes)
	}
}

type quotaRoutes struct {
	routeAdapter
	count int
}

func (q quotaRoutes) Count(ctx context.Context, tenantID string) (int, error) {
	return q.count, nil
}

type quotaTenants struct {
	quota int
}

func (q quotaTenants) GetByID(ctx context.Context, id string) (*model.Tenant, error) {
	return &model.Tenant{ID: id, QuotaRoutes: q.quota, QuotaQPS: 10}, nil
}

func TestRouteQuotaBlocksCreate(t *testing.T) {
	store := &memDB{}
	if err := store.Create(context.Background(), &model.Service{ID: "s1", TenantID: "t1", Name: "api", Host: "example.com", Protocol: "http", Port: 80, Path: "/", Environment: "dev", KongID: "kong-svc"}); err != nil {
		t.Fatal(err)
	}
	gw := NewGatewayService(store, quotaRoutes{routeAdapter: routeAdapter{store}, count: 2}, pluginAdapter{store}, store, nil)
	gw.SetTenantReader(quotaTenants{quota: 2})
	err := gw.CreateRoute(context.Background(), &model.Route{TenantID: "t1", ServiceID: "s1", Name: "extra"}, []string{"/extra"}, nil)
	if err == nil {
		t.Fatal("expected quota error")
	}
}

func TestAuditRecordAndList(t *testing.T) {
	store := &memAudit{}
	audit := NewAuditService(store)
	ctx := WithActor(context.Background(), Actor{UserID: "u1", Username: "ada", TenantID: "t1"})
	if err := recordChangeStrict(ctx, audit, "service.create", "service", "s1", "t1", nil, map[string]string{"name": "api"}); err != nil {
		t.Fatal(err)
	}
	list, err := audit.List(context.Background(), model.AuditFilter{TenantID: "t1", Action: "service.create"})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Username != "ada" || list[0].ResourceID != "s1" {
		t.Fatalf("list = %+v", list)
	}
}

type memAudit struct {
	items []model.AuditLog
}

func (m *memAudit) Create(ctx context.Context, entry *model.AuditLog) error {
	if entry.ID == "" {
		entry.ID = "a1"
	}
	m.items = append(m.items, *entry)
	return nil
}

func (m *memAudit) List(ctx context.Context, filter model.AuditFilter) ([]model.AuditLog, error) {
	out := make([]model.AuditLog, 0)
	for _, item := range m.items {
		if filter.TenantID != "" && item.TenantID != filter.TenantID {
			continue
		}
		if filter.Action != "" && item.Action != filter.Action {
			continue
		}
		out = append(out, item)
	}
	return out, nil
}
