package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

type memSubscriptions struct {
	mu    sync.Mutex
	items []model.APISubscription
}

func (m *memSubscriptions) Create(ctx context.Context, item *model.APISubscription) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if item.ID == "" {
		item.ID = "sub-1"
	}
	if item.RouteIDs == nil {
		item.RouteIDs = []string{}
	}
	m.items = append(m.items, *item)
	return nil
}

func (m *memSubscriptions) Update(ctx context.Context, item *model.APISubscription) error {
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

func (m *memSubscriptions) Delete(ctx context.Context, id string) error {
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
	return nil
}

func (m *memSubscriptions) GetByID(ctx context.Context, id string) (*model.APISubscription, error) {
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

func (m *memSubscriptions) GetByAppCatalog(ctx context.Context, appID, catalogID string) (*model.APISubscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, item := range m.items {
		if item.AppID == appID && item.CatalogID == catalogID {
			copy := item
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (m *memSubscriptions) List(ctx context.Context, tenantID string) ([]model.APISubscription, error) {
	return m.filter(tenantID, "", "")
}
func (m *memSubscriptions) ListAll(ctx context.Context) ([]model.APISubscription, error) {
	return m.filter("", "", "")
}
func (m *memSubscriptions) ListByCatalog(ctx context.Context, catalogID string) ([]model.APISubscription, error) {
	return m.filter("", catalogID, "")
}
func (m *memSubscriptions) ListByApp(ctx context.Context, appID string) ([]model.APISubscription, error) {
	return m.filter("", "", appID)
}
func (m *memSubscriptions) filter(tenantID, catalogID, appID string) ([]model.APISubscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.APISubscription, 0)
	for _, item := range m.items {
		if tenantID != "" && item.TenantID != tenantID {
			continue
		}
		if catalogID != "" && item.CatalogID != catalogID {
			continue
		}
		if appID != "" && item.AppID != appID {
			continue
		}
		out = append(out, item)
	}
	return out, nil
}

type stubCatalog struct {
	item     model.APICatalog
	mappings []model.APIGatewayMapping
}

func (s stubCatalog) GetCatalog(ctx context.Context, id string) (*model.APICatalog, error) {
	if s.item.ID != id {
		return nil, repository.ErrNotFound
	}
	copy := s.item
	return &copy, nil
}
func (s stubCatalog) ListCatalog(ctx context.Context, tenantID, env string) ([]model.APICatalog, error) {
	if s.item.TenantID != tenantID {
		return []model.APICatalog{}, nil
	}
	if env != "" && s.item.Environment != env {
		return []model.APICatalog{}, nil
	}
	return []model.APICatalog{s.item}, nil
}
func (s stubCatalog) ListMappings(ctx context.Context, catalogID string) ([]model.APIGatewayMapping, error) {
	return s.mappings, nil
}

func TestSubscriptionAppliesRouteACL(t *testing.T) {
	store := &memDB{
		services: []model.Service{{ID: "svc-1", TenantID: "t1", Name: "pets", Environment: "dev", KongID: "kong-svc"}},
		routes:   []model.Route{{ID: "route-1", TenantID: "t1", ServiceID: "svc-1", Name: "pets", Environment: "dev", KongID: "kong-route"}},
	}
	apps := &memApps{items: []model.ConsumerApp{{
		ID: "app-1", TenantID: "t1", Name: "Mobile", Slug: "mobile", Status: "active",
		KongUsername: AppConsumerUsername("t1", "mobile", false), KongConsumerID: "consumer-app",
	}}}
	subs := &memSubscriptions{}
	var pluginBody string
	var aclGroup string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/acls"):
			if _, err := io.WriteString(w, `{"data":[]}`); err != nil {
				return
			}
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/acls"):
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read acl: %v", err)
				return
			}
			var body map[string]string
			if err := json.Unmarshal(raw, &body); err != nil {
				t.Errorf("acl json: %v", err)
				return
			}
			aclGroup = body["group"]
			if _, err := io.WriteString(w, `{"id":"acl-1","group":"`+aclGroup+`"}`); err != nil {
				return
			}
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/consumers/"):
			if _, err := io.WriteString(w, `{"id":"consumer-app","username":"t1--app--mobile","tags":[]}`); err != nil {
				return
			}
		case r.Method == http.MethodPost && r.URL.Path == "/plugins":
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read plugin: %v", err)
				return
			}
			pluginBody = string(raw)
			if _, err := io.WriteString(w, `{"id":"plugin-acl","name":"acl"}`); err != nil {
				return
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	client := kong.NewClient(srv.URL)
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, client)
	appSvc := NewAppService(apps, nil, client)
	svc := NewSubscriptionService(subs, apps, appSvc, stubCatalog{
		item:     model.APICatalog{ID: "api-1", TenantID: "t1", Environment: "dev", Name: "Pets", AccessPolicy: "subscription_required"},
		mappings: []model.APIGatewayMapping{{ID: "map-1", TenantID: "t1", CatalogID: "api-1", RouteID: "route-1", ServiceID: "svc-1"}},
	}, routeAdapter{store}, client, gw)
	created, err := svc.Create(context.Background(), "t1", "app-1", "api-1", "user-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if created.Status != "active" || created.Enforcement != enforcementACL {
		t.Fatalf("subscription = %+v", created)
	}
	wantGroup := AppACLGroup("t1", "mobile")
	if aclGroup != wantGroup {
		t.Fatalf("acl group = %s, want %s", aclGroup, wantGroup)
	}
	if !strings.Contains(pluginBody, `"name":"acl"`) || !strings.Contains(pluginBody, wantGroup) {
		t.Fatalf("plugin body = %s", pluginBody)
	}
	info := svc.Enforcement()
	if !info.TenantWide || info.Plugin != "acl" {
		t.Fatalf("enforcement = %+v", info)
	}
}

func TestSubscriptionEnforcementDocumentsTenantWideAuth(t *testing.T) {
	info := SubscriptionEnforcementInfo()
	if !strings.Contains(info.Summary, "access_policy") {
		t.Fatalf("summary = %s", info.Summary)
	}
	if info.Mode != enforcementACL {
		t.Fatalf("mode = %s", info.Mode)
	}
}
