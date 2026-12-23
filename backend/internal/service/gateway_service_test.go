package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

type memDB struct {
	mu        sync.Mutex
	services  []model.Service
	routes    []model.Route
	plugins   []model.Plugin
	versions  []model.ConfigVersion
	upstreams []model.GatewayUpstream
	targets   []model.GatewayTarget
}

func (m *memDB) Create(ctx context.Context, s *model.Service) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s.ID == "" {
		s.ID = fmt.Sprintf("svc-%d", len(m.services)+1)
	}
	for _, existing := range m.services {
		if existing.ID == s.ID {
			return fmt.Errorf("duplicate service %s", s.ID)
		}
	}
	m.services = append(m.services, *s)
	return nil
}

func (m *memDB) Update(ctx context.Context, s *model.Service) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.services {
		if m.services[i].ID == s.ID {
			m.services[i] = *s
			return nil
		}
	}
	return repository.ErrNotFound
}

func (m *memDB) Delete(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := m.services[:0]
	found := false
	for _, svc := range m.services {
		if svc.ID == id {
			found = true
			continue
		}
		next = append(next, svc)
	}
	if !found {
		return repository.ErrNotFound
	}
	m.services = next
	routes := m.routes[:0]
	for _, rt := range m.routes {
		if rt.ServiceID != id {
			routes = append(routes, rt)
		}
	}
	m.routes = routes
	plugins := m.plugins[:0]
	for _, plugin := range m.plugins {
		if plugin.ServiceID != id {
			plugins = append(plugins, plugin)
		}
	}
	m.plugins = plugins
	return nil
}

func (m *memDB) GetByID(ctx context.Context, id string) (*model.Service, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, svc := range m.services {
		if svc.ID == id {
			copy := svc
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (m *memDB) List(ctx context.Context, tenantID, env string) ([]model.Service, error) {
	if tenantID == "" {
		return nil, repository.ErrTenantRequired
	}
	return m.listServices(tenantID, env, false)
}

func (m *memDB) ListAll(ctx context.Context, env string) ([]model.Service, error) {
	return m.listServices("", env, true)
}

func (m *memDB) listServices(tenantID, env string, allTenants bool) ([]model.Service, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.Service, 0)
	for _, svc := range m.services {
		if (allTenants || svc.TenantID == tenantID) && (env == "" || svc.Environment == env) {
			out = append(out, svc)
		}
	}
	return out, nil
}

func (m *memDB) Replace(ctx context.Context, tenantID, env string, services []model.Service, routes []model.Route, plugins []model.Plugin, upstreams []model.GatewayUpstream, targets []model.GatewayTarget) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := make([]model.Service, 0, len(m.services))
	for _, svc := range m.services {
		if svc.TenantID == tenantID && svc.Environment == env {
			continue
		}
		kept = append(kept, svc)
	}
	m.services = append(kept, services...)
	keptUpstreams := make([]model.GatewayUpstream, 0, len(m.upstreams))
	for _, item := range m.upstreams {
		if item.TenantID == tenantID && item.Environment == env {
			continue
		}
		keptUpstreams = append(keptUpstreams, item)
	}
	m.upstreams = append(keptUpstreams, upstreams...)
	keptTargets := make([]model.GatewayTarget, 0, len(m.targets))
	for _, item := range m.targets {
		if item.TenantID == tenantID && item.Environment == env {
			continue
		}
		keptTargets = append(keptTargets, item)
	}
	m.targets = append(keptTargets, targets...)
	return nil
}

func (m *memDB) routeCreate(ctx context.Context, rt *model.Route) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if rt.ID == "" {
		rt.ID = fmt.Sprintf("rt-%d", len(m.routes)+1)
	}
	m.routes = append(m.routes, *rt)
	return nil
}

type routeAdapter struct{ *memDB }

func (a routeAdapter) Create(ctx context.Context, rt *model.Route) error {
	return a.routeCreate(ctx, rt)
}
func (a routeAdapter) Update(ctx context.Context, rt *model.Route) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.routes {
		if a.routes[i].ID == rt.ID {
			a.routes[i] = *rt
			return nil
		}
	}
	return repository.ErrNotFound
}
func (a routeAdapter) Delete(ctx context.Context, id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	next := a.routes[:0]
	found := false
	for _, rt := range a.routes {
		if rt.ID == id {
			found = true
			continue
		}
		next = append(next, rt)
	}
	if !found {
		return repository.ErrNotFound
	}
	a.routes = next
	return nil
}
func (a routeAdapter) GetByID(ctx context.Context, id string) (*model.Route, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, rt := range a.routes {
		if rt.ID == id {
			copy := rt
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}
func (a routeAdapter) List(ctx context.Context, tenantID, env string) ([]model.Route, error) {
	if tenantID == "" {
		return nil, repository.ErrTenantRequired
	}
	return a.listRoutes(tenantID, env, false)
}
func (a routeAdapter) ListAll(ctx context.Context, env string) ([]model.Route, error) {
	return a.listRoutes("", env, true)
}
func (a routeAdapter) listRoutes(tenantID, env string, allTenants bool) ([]model.Route, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]model.Route, 0)
	for _, rt := range a.routes {
		if (allTenants || rt.TenantID == tenantID) && (env == "" || rt.Environment == env) {
			out = append(out, rt)
		}
	}
	return out, nil
}
func (a routeAdapter) ListByService(ctx context.Context, serviceID string) ([]model.Route, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]model.Route, 0)
	for _, rt := range a.routes {
		if rt.ServiceID == serviceID {
			out = append(out, rt)
		}
	}
	return out, nil
}
func (a routeAdapter) Count(ctx context.Context, tenantID string) (int, error) {
	return 0, nil
}

type pluginAdapter struct{ *memDB }

func (a pluginAdapter) Create(ctx context.Context, p *model.Plugin) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if p.ID == "" {
		p.ID = fmt.Sprintf("pl-%d", len(a.plugins)+1)
	}
	a.plugins = append(a.plugins, *p)
	return nil
}
func (a pluginAdapter) Update(ctx context.Context, p *model.Plugin) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.plugins {
		if a.plugins[i].ID == p.ID {
			a.plugins[i] = *p
			return nil
		}
	}
	return repository.ErrNotFound
}
func (a pluginAdapter) Delete(ctx context.Context, id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	next := a.plugins[:0]
	found := false
	for _, plugin := range a.plugins {
		if plugin.ID == id {
			found = true
			continue
		}
		next = append(next, plugin)
	}
	if !found {
		return repository.ErrNotFound
	}
	a.plugins = next
	return nil
}
func (a pluginAdapter) GetByID(ctx context.Context, id string) (*model.Plugin, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, plugin := range a.plugins {
		if plugin.ID == id {
			copy := plugin
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}
func (a pluginAdapter) List(ctx context.Context, tenantID, env string) ([]model.Plugin, error) {
	if tenantID == "" {
		return nil, repository.ErrTenantRequired
	}
	return a.listPlugins(tenantID, env, false)
}
func (a pluginAdapter) ListAll(ctx context.Context, env string) ([]model.Plugin, error) {
	return a.listPlugins("", env, true)
}
func (a pluginAdapter) listPlugins(tenantID, env string, allTenants bool) ([]model.Plugin, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]model.Plugin, 0)
	for _, plugin := range a.plugins {
		global := plugin.ServiceID == "" && plugin.RouteID == "" && plugin.ConsumerID == ""
		if (allTenants || plugin.TenantID == tenantID || global) && (env == "" || plugin.Environment == env) {
			out = append(out, plugin)
		}
	}
	return out, nil
}
func (a pluginAdapter) ListByService(ctx context.Context, serviceID string) ([]model.Plugin, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	routeService := map[string]string{}
	for _, rt := range a.routes {
		routeService[rt.ID] = rt.ServiceID
	}
	out := make([]model.Plugin, 0)
	seen := map[string]bool{}
	for _, plugin := range a.plugins {
		match := plugin.ServiceID == serviceID || (plugin.RouteID != "" && routeService[plugin.RouteID] == serviceID)
		if !match || seen[plugin.ID] {
			continue
		}
		seen[plugin.ID] = true
		out = append(out, plugin)
	}
	return out, nil
}
func (a pluginAdapter) ListByRoute(ctx context.Context, routeID string) ([]model.Plugin, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]model.Plugin, 0)
	for _, plugin := range a.plugins {
		if plugin.RouteID == routeID {
			out = append(out, plugin)
		}
	}
	return out, nil
}

func TestCreateServiceRollsBackWhenKongFails(t *testing.T) {
	store := &memDB{}
	client := kong.NewClient(httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, `{"message":"down"}`)
	})).URL)
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, client)
	err := gw.CreateService(context.Background(), &model.Service{TenantID: "t1", Name: "api", Host: "example.com"})
	if err == nil {
		t.Fatal("expected kong failure")
	}
	list, err := store.List(context.Background(), "t1", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Fatalf("services left in platform db: %+v", list)
	}
}

func TestUpdateServiceRollsBackWhenKongFails(t *testing.T) {
	store := &memDB{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPatch {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"message":"patch failed"}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"kong-svc","name":"api"}`)
	}))
	defer srv.Close()
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, kong.NewClient(srv.URL))
	created := &model.Service{TenantID: "t1", Name: "api", Host: "old.example"}
	if err := gw.CreateService(context.Background(), created); err != nil {
		t.Fatalf("create: %v", err)
	}
	updated := &model.Service{ID: created.ID, Host: "new.example"}
	if err := gw.UpdateService(context.Background(), updated, "t1"); err == nil {
		t.Fatal("expected update failure")
	}
	got, err := store.GetByID(context.Background(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Host != "old.example" {
		t.Fatalf("host = %s, want old.example", got.Host)
	}
}

func TestDeleteServiceRollsBackWhenKongFails(t *testing.T) {
	store := &memDB{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"message":"nope"}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"kong-svc"}`)
	}))
	defer srv.Close()
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, kong.NewClient(srv.URL))
	created := &model.Service{TenantID: "t1", Name: "api", Host: "example.com"}
	if err := gw.CreateService(context.Background(), created); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := gw.DeleteService(context.Background(), created.ID, "t1"); err == nil {
		t.Fatal("expected delete failure")
	}
	got, err := store.GetByID(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("service was not restored: %v", err)
	}
	if got.Host != "example.com" {
		t.Fatalf("host = %s", got.Host)
	}
	if got.Status != "active" {
		t.Fatalf("status = %s, want active after compensation", got.Status)
	}
}

func TestDeleteServiceKeepsChildrenWhenKongFails(t *testing.T) {
	store := &memDB{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"message":"nope"}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"kong-`+r.URL.Path+`"}`)
	}))
	defer srv.Close()
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, kong.NewClient(srv.URL))
	created := &model.Service{TenantID: "t1", Name: "api", Host: "example.com"}
	if err := gw.CreateService(context.Background(), created); err != nil {
		t.Fatalf("create: %v", err)
	}
	route := &model.Route{TenantID: "t1", ServiceID: created.ID, Name: "r1", Environment: "dev"}
	if err := gw.CreateRoute(context.Background(), route, []string{"/api"}, []string{"GET"}); err != nil {
		t.Fatalf("create route: %v", err)
	}
	if err := gw.DeleteService(context.Background(), created.ID, "t1"); err == nil {
		t.Fatal("expected delete failure")
	}
	routes, err := routeAdapter{store}.ListByService(context.Background(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(routes) != 1 || routes[0].Status != "active" {
		t.Fatalf("routes = %+v", routes)
	}
}

func TestDeleteServiceSucceedsWhenKongAlreadyGone(t *testing.T) {
	store := &memDB{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"kong-svc"}`)
	}))
	defer srv.Close()
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, kong.NewClient(srv.URL))
	created := &model.Service{TenantID: "t1", Name: "api", Host: "example.com"}
	if err := gw.CreateService(context.Background(), created); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := gw.DeleteService(context.Background(), created.ID, "t1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := store.GetByID(context.Background(), created.ID); err == nil {
		t.Fatal("service should be removed after idempotent kong delete")
	}
}

func TestConfigRollbackRestoresPlatformStateWhenKongFails(t *testing.T) {
	store := &memDB{}
	fake := newFakeKong()
	mcp := newTestMCP(t, &memMCP{}, store, fake)
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, mcp.kong)
	configs := &memConfigs{}
	cfg := NewConfigService(gw, configs)
	cfg.SetDeployments(&memDeployments{})

	created := &model.Service{TenantID: "t1", Name: "api", Host: "a.example"}
	if err := gw.CreateService(context.Background(), created); err != nil {
		t.Fatalf("create: %v", err)
	}
	deployed, err := cfg.Deploy(context.Background(), "t1", "dev", "user-1", "initial")
	if err != nil {
		t.Fatalf("deploy: %v", err)
	}
	if err := store.Update(context.Background(), &model.Service{
		ID: created.ID, TenantID: "t1", Name: "api", Protocol: "http", Host: "b.example", Port: 80, Path: "/",
		Status: "active", KongID: created.KongID, Environment: "dev",
	}); err != nil {
		t.Fatal(err)
	}
	fake.fail = true
	if _, err := cfg.RollbackDeployment(context.Background(), "t1", deployed.Deployment.ID, "user-1"); err == nil {
		t.Fatal("expected rollback kong failure")
	}
	got, err := store.GetByID(context.Background(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Host != "b.example" {
		t.Fatalf("host = %s, want platform state restored to b.example", got.Host)
	}
}

type memConfigs struct {
	mu       sync.Mutex
	versions []model.ConfigVersion
}

func (m *memConfigs) Create(ctx context.Context, v *model.ConfigVersion) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if v.ID == "" {
		v.ID = "ver-" + strconv.Itoa(len(m.versions)+1)
	}
	m.versions = append(m.versions, *v)
	return nil
}
func (m *memConfigs) UpdateStatus(ctx context.Context, id, status string, publishedAt *time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.versions {
		if m.versions[i].ID == id {
			m.versions[i].Status = status
			return nil
		}
	}
	return repository.ErrNotFound
}
func (m *memConfigs) Get(ctx context.Context, id string) (*model.ConfigVersion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, version := range m.versions {
		if version.ID == id {
			copy := version
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}
func (m *memConfigs) List(ctx context.Context, tenantID, env string) ([]model.ConfigVersion, error) {
	if tenantID == "" {
		return nil, repository.ErrTenantRequired
	}
	return m.list(tenantID, env, false)
}
func (m *memConfigs) ListAll(ctx context.Context, env string) ([]model.ConfigVersion, error) {
	return m.list("", env, true)
}
func (m *memConfigs) list(tenantID, env string, allTenants bool) ([]model.ConfigVersion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.ConfigVersion, 0)
	for _, version := range m.versions {
		if (allTenants || version.TenantID == tenantID) && (env == "" || version.Environment == env) {
			out = append(out, version)
		}
	}
	return out, nil
}
func (m *memConfigs) NextVersion(ctx context.Context, tenantID, env string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.versions) + 1, nil
}
func (m *memConfigs) DefaultClusterID(ctx context.Context) (string, error) {
	return "cluster-1", nil
}

func (m *memDB) CreateUpstream(ctx context.Context, item *model.GatewayUpstream) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if item.ID == "" {
		item.ID = fmt.Sprintf("up-%d", len(m.upstreams)+1)
	}
	m.upstreams = append(m.upstreams, *item)
	return nil
}

func (m *memDB) UpdateUpstream(ctx context.Context, item *model.GatewayUpstream) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.upstreams {
		if m.upstreams[i].ID == item.ID {
			m.upstreams[i] = *item
			return nil
		}
	}
	return repository.ErrNotFound
}

func (m *memDB) DeleteUpstream(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := m.upstreams[:0]
	found := false
	for _, item := range m.upstreams {
		if item.ID == id {
			found = true
			continue
		}
		next = append(next, item)
	}
	if !found {
		return repository.ErrNotFound
	}
	m.upstreams = next
	targets := m.targets[:0]
	for _, item := range m.targets {
		if item.UpstreamID != id {
			targets = append(targets, item)
		}
	}
	m.targets = targets
	return nil
}

func (m *memDB) GetUpstream(ctx context.Context, id string) (*model.GatewayUpstream, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, item := range m.upstreams {
		if item.ID == id {
			copy := item
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (m *memDB) ListUpstreams(ctx context.Context, tenantID, env string) ([]model.GatewayUpstream, error) {
	if tenantID == "" {
		return nil, repository.ErrTenantRequired
	}
	return m.listUpstreams(tenantID, env, false)
}

func (m *memDB) ListAllUpstreams(ctx context.Context, env string) ([]model.GatewayUpstream, error) {
	return m.listUpstreams("", env, true)
}

func (m *memDB) listUpstreams(tenantID, env string, allTenants bool) ([]model.GatewayUpstream, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.GatewayUpstream, 0)
	for _, item := range m.upstreams {
		if (allTenants || item.TenantID == tenantID) && (env == "" || item.Environment == env) {
			out = append(out, item)
		}
	}
	return out, nil
}

func (m *memDB) CountServicesByUpstream(ctx context.Context, upstreamID string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	for _, svc := range m.services {
		if svc.UpstreamID == upstreamID {
			count++
		}
	}
	return count, nil
}

func (m *memDB) CreateTarget(ctx context.Context, item *model.GatewayTarget) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if item.ID == "" {
		item.ID = fmt.Sprintf("tg-%d", len(m.targets)+1)
	}
	m.targets = append(m.targets, *item)
	return nil
}

func (m *memDB) UpdateTarget(ctx context.Context, item *model.GatewayTarget) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.targets {
		if m.targets[i].ID == item.ID {
			m.targets[i] = *item
			return nil
		}
	}
	return repository.ErrNotFound
}

func (m *memDB) DeleteTarget(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := m.targets[:0]
	found := false
	for _, item := range m.targets {
		if item.ID == id {
			found = true
			continue
		}
		next = append(next, item)
	}
	if !found {
		return repository.ErrNotFound
	}
	m.targets = next
	return nil
}

func (m *memDB) GetTarget(ctx context.Context, id string) (*model.GatewayTarget, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, item := range m.targets {
		if item.ID == id {
			copy := item
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (m *memDB) ListTargets(ctx context.Context, tenantID, env string) ([]model.GatewayTarget, error) {
	if tenantID == "" {
		return nil, repository.ErrTenantRequired
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.GatewayTarget, 0)
	for _, item := range m.targets {
		if item.TenantID == tenantID && (env == "" || item.Environment == env) {
			out = append(out, item)
		}
	}
	return out, nil
}

func (m *memDB) ListAllTargets(ctx context.Context, env string) ([]model.GatewayTarget, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.GatewayTarget, 0)
	for _, item := range m.targets {
		if env == "" || item.Environment == env {
			out = append(out, item)
		}
	}
	return out, nil
}

func (m *memDB) ListTargetsByUpstream(ctx context.Context, upstreamID string) ([]model.GatewayTarget, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.GatewayTarget, 0)
	for _, item := range m.targets {
		if item.UpstreamID == upstreamID {
			out = append(out, item)
		}
	}
	return out, nil
}
