package service

import (
	"context"
	"errors"
	"sync"
	"testing"

	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

const sampleCatalogOpenAPI = `{
  "openapi": "3.0.3",
  "info": { "title": "Petstore", "version": "1.2.0" },
  "paths": { "/pets": { "get": { "responses": { "200": { "description": "ok" } } } } }
}`

type memAPICatalog struct {
	mu          sync.Mutex
	catalogs    []model.APICatalog
	definitions []model.APIDefinition
	mappings    []model.APIGatewayMapping
}

func (m *memAPICatalog) CreateCatalog(ctx context.Context, item *model.APICatalog) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if item.ID == "" {
		item.ID = "api-" + item.Slug
	}
	for i := range m.catalogs {
		if m.catalogs[i].TenantID == item.TenantID && m.catalogs[i].Environment == item.Environment && m.catalogs[i].Slug == item.Slug {
			return ErrConflict
		}
	}
	m.catalogs = append(m.catalogs, *item)
	return nil
}

func (m *memAPICatalog) UpdateCatalog(ctx context.Context, item *model.APICatalog) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.catalogs {
		if m.catalogs[i].ID == item.ID {
			m.catalogs[i] = *item
			return nil
		}
	}
	return repository.ErrNotFound
}

func (m *memAPICatalog) DeleteCatalog(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := m.catalogs[:0]
	found := false
	for _, item := range m.catalogs {
		if item.ID == id {
			found = true
			continue
		}
		next = append(next, item)
	}
	m.catalogs = next
	if !found {
		return repository.ErrNotFound
	}
	defs := m.definitions[:0]
	for _, item := range m.definitions {
		if item.CatalogID != id {
			defs = append(defs, item)
		}
	}
	m.definitions = defs
	maps := m.mappings[:0]
	for _, item := range m.mappings {
		if item.CatalogID != id {
			maps = append(maps, item)
		}
	}
	m.mappings = maps
	return nil
}

func (m *memAPICatalog) GetCatalog(ctx context.Context, id string) (*model.APICatalog, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.catalogs {
		if m.catalogs[i].ID == id {
			copy := m.catalogs[i]
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (m *memAPICatalog) ListCatalog(ctx context.Context, tenantID, env string) ([]model.APICatalog, error) {
	return m.listCatalog(tenantID, env, false)
}

func (m *memAPICatalog) ListAllCatalog(ctx context.Context, env string) ([]model.APICatalog, error) {
	return m.listCatalog("", env, true)
}

func (m *memAPICatalog) listCatalog(tenantID, env string, all bool) ([]model.APICatalog, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.APICatalog, 0)
	for _, item := range m.catalogs {
		if !all && item.TenantID != tenantID {
			continue
		}
		if env != "" && item.Environment != env {
			continue
		}
		out = append(out, item)
	}
	return out, nil
}

func (m *memAPICatalog) CreateDefinition(ctx context.Context, item *model.APIDefinition) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if item.ID == "" {
		item.ID = "def-" + item.CatalogID + "-" + item.Version
	}
	for i := range m.definitions {
		if m.definitions[i].CatalogID == item.CatalogID && m.definitions[i].Version == item.Version {
			return ErrConflict
		}
	}
	item.HasOpenAPI = item.OpenAPIDocument != ""
	m.definitions = append(m.definitions, *item)
	return nil
}

func (m *memAPICatalog) UpdateDefinition(ctx context.Context, item *model.APIDefinition) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.definitions {
		if m.definitions[i].ID == item.ID {
			item.HasOpenAPI = item.OpenAPIDocument != ""
			m.definitions[i] = *item
			return nil
		}
	}
	return repository.ErrNotFound
}

func (m *memAPICatalog) DeleteDefinition(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := m.definitions[:0]
	found := false
	for _, item := range m.definitions {
		if item.ID == id {
			found = true
			continue
		}
		next = append(next, item)
	}
	m.definitions = next
	if !found {
		return repository.ErrNotFound
	}
	return nil
}

func (m *memAPICatalog) GetDefinition(ctx context.Context, id string) (*model.APIDefinition, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.definitions {
		if m.definitions[i].ID == id {
			copy := m.definitions[i]
			copy.HasOpenAPI = copy.OpenAPIDocument != ""
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (m *memAPICatalog) ListDefinitions(ctx context.Context, catalogID string) ([]model.APIDefinition, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.APIDefinition, 0)
	for _, item := range m.definitions {
		if item.CatalogID == catalogID {
			item.HasOpenAPI = item.OpenAPIDocument != ""
			out = append(out, item)
		}
	}
	return out, nil
}

func (m *memAPICatalog) CreateMapping(ctx context.Context, item *model.APIGatewayMapping) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if item.ID == "" {
		item.ID = "map-" + item.CatalogID + "-" + item.ServiceID + "-" + item.RouteID
	}
	m.mappings = append(m.mappings, *item)
	return nil
}

func (m *memAPICatalog) DeleteMapping(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := m.mappings[:0]
	found := false
	for _, item := range m.mappings {
		if item.ID == id {
			found = true
			continue
		}
		next = append(next, item)
	}
	m.mappings = next
	if !found {
		return repository.ErrNotFound
	}
	return nil
}

func (m *memAPICatalog) GetMapping(ctx context.Context, id string) (*model.APIGatewayMapping, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.mappings {
		if m.mappings[i].ID == id {
			copy := m.mappings[i]
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (m *memAPICatalog) ListMappings(ctx context.Context, catalogID string) ([]model.APIGatewayMapping, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.APIGatewayMapping, 0)
	for _, item := range m.mappings {
		if item.CatalogID == catalogID {
			out = append(out, item)
		}
	}
	return out, nil
}

type memCatalogServices struct {
	items []model.Service
}

func (m *memCatalogServices) Create(ctx context.Context, s *model.Service) error { return nil }
func (m *memCatalogServices) Update(ctx context.Context, s *model.Service) error { return nil }
func (m *memCatalogServices) Delete(ctx context.Context, id string) error        { return nil }
func (m *memCatalogServices) List(ctx context.Context, tenantID, env string) ([]model.Service, error) {
	return m.items, nil
}
func (m *memCatalogServices) ListAll(ctx context.Context, env string) ([]model.Service, error) {
	return m.items, nil
}
func (m *memCatalogServices) GetByID(ctx context.Context, id string) (*model.Service, error) {
	for i := range m.items {
		if m.items[i].ID == id {
			copy := m.items[i]
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

type memCatalogRoutes struct {
	items []model.Route
}

func (m *memCatalogRoutes) Create(ctx context.Context, rt *model.Route) error { return nil }
func (m *memCatalogRoutes) Update(ctx context.Context, rt *model.Route) error { return nil }
func (m *memCatalogRoutes) Delete(ctx context.Context, id string) error       { return nil }
func (m *memCatalogRoutes) List(ctx context.Context, tenantID, env string) ([]model.Route, error) {
	return m.items, nil
}
func (m *memCatalogRoutes) ListAll(ctx context.Context, env string) ([]model.Route, error) {
	return m.items, nil
}
func (m *memCatalogRoutes) Count(ctx context.Context, tenantID string) (int, error) {
	return len(m.items), nil
}
func (m *memCatalogRoutes) GetByID(ctx context.Context, id string) (*model.Route, error) {
	for i := range m.items {
		if m.items[i].ID == id {
			copy := m.items[i]
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}
func (m *memCatalogRoutes) ListByService(ctx context.Context, serviceID string) ([]model.Route, error) {
	out := make([]model.Route, 0)
	for _, item := range m.items {
		if item.ServiceID == serviceID {
			out = append(out, item)
		}
	}
	return out, nil
}

type memCatalogUsage struct {
	routes   []model.UsageBreakdown
	services []model.UsageBreakdown
}

func (m *memCatalogUsage) Breakdown(ctx context.Context, tenantID string, days int) ([]model.UsageBreakdown, []model.UsageBreakdown, error) {
	return m.routes, m.services, nil
}
func (m *memCatalogUsage) BreakdownAll(ctx context.Context, days int) ([]model.UsageBreakdown, []model.UsageBreakdown, error) {
	return m.routes, m.services, nil
}

type memCatalogConfigs struct {
	items []model.ConfigVersion
}

func (m *memCatalogConfigs) Create(ctx context.Context, v *model.ConfigVersion) error { return nil }
func (m *memCatalogConfigs) UpdateStatus(ctx context.Context, id, status string, publishedAt *time.Time) error {
	return nil
}
func (m *memCatalogConfigs) Get(ctx context.Context, id string) (*model.ConfigVersion, error) {
	return nil, repository.ErrNotFound
}
func (m *memCatalogConfigs) List(ctx context.Context, tenantID, env string) ([]model.ConfigVersion, error) {
	return m.items, nil
}
func (m *memCatalogConfigs) ListAll(ctx context.Context, env string) ([]model.ConfigVersion, error) {
	return m.items, nil
}
func (m *memCatalogConfigs) NextVersion(ctx context.Context, tenantID, env string) (int, error) {
	return 1, nil
}
func (m *memCatalogConfigs) DefaultClusterID(ctx context.Context) (string, error) {
	return "default", nil
}

func catalogFixture() (*APICatalogService, *memAPICatalog, *memCatalogServices, *memCatalogRoutes) {
	store := &memAPICatalog{}
	services := &memCatalogServices{items: []model.Service{
		{ID: "s1", TenantID: "t1", Name: "pets", Environment: "dev"},
		{ID: "s2", TenantID: "t2", Name: "other", Environment: "dev"},
		{ID: "s3", TenantID: "t1", Name: "prod-pets", Environment: "prod"},
	}}
	routes := &memCatalogRoutes{items: []model.Route{
		{ID: "r1", TenantID: "t1", ServiceID: "s1", Name: "pets-route", Environment: "dev"},
		{ID: "r2", TenantID: "t2", ServiceID: "s2", Name: "other-route", Environment: "dev"},
	}}
	return NewAPICatalogService(store, services, routes), store, services, routes
}

func TestAPICatalogCRUDAndTenantScope(t *testing.T) {
	svc, _, _, _ := catalogFixture()
	ctx := context.Background()
	created, err := svc.Create(ctx, &model.APICatalog{TenantID: "t1", Name: "Pet Store", Environment: "dev", Description: "pets"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if created.Slug != "pet-store" {
		t.Fatalf("slug = %s", created.Slug)
	}
	if len(created.Definitions) != 1 || created.Definitions[0].Version != "v1" {
		t.Fatalf("definitions = %#v", created.Definitions)
	}
	list, err := svc.List(ctx, "t1", "dev")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("list = %d", len(list))
	}
	other, err := svc.List(ctx, "t2", "dev")
	if err != nil {
		t.Fatal(err)
	}
	if len(other) != 0 {
		t.Fatalf("other tenant saw catalog: %#v", other)
	}
	if _, err := svc.Get(ctx, created.ID, "t2"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("cross-tenant get: %v", err)
	}
	updated, err := svc.Update(ctx, &model.APICatalog{ID: created.ID, Name: "Pets", Description: "updated", Status: "active"}, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Pets" {
		t.Fatalf("name = %s", updated.Name)
	}
	if err := svc.Delete(ctx, created.ID, "t2"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("cross-tenant delete: %v", err)
	}
	if err := svc.Delete(ctx, created.ID, "t1"); err != nil {
		t.Fatal(err)
	}
}

func TestAPICatalogMappingRequiresExistingSameTenantResources(t *testing.T) {
	svc, _, _, _ := catalogFixture()
	ctx := context.Background()
	created, err := svc.Create(ctx, &model.APICatalog{TenantID: "t1", Name: "Pets", Environment: "dev"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateMapping(ctx, created.ID, "t1", &model.APIGatewayMapping{ServiceID: "missing"}); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("missing service: %v", err)
	}
	if _, err := svc.CreateMapping(ctx, created.ID, "t1", &model.APIGatewayMapping{ServiceID: "s2"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("other tenant service: %v", err)
	}
	if _, err := svc.CreateMapping(ctx, created.ID, "t1", &model.APIGatewayMapping{ServiceID: "s3"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("env mismatch: %v", err)
	}
	mapped, err := svc.CreateMapping(ctx, created.ID, "t1", &model.APIGatewayMapping{RouteID: "r1"})
	if err != nil {
		t.Fatal(err)
	}
	if mapped.ServiceID != "s1" || mapped.RouteName != "pets-route" {
		t.Fatalf("mapping = %#v", mapped)
	}
	if _, err := svc.CreateMapping(ctx, created.ID, "t1", &model.APIGatewayMapping{RouteID: "r1"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate mapping: %v", err)
	}
}

func TestAPIDefinitionVersionsAndOpenAPI(t *testing.T) {
	svc, _, _, _ := catalogFixture()
	ctx := context.Background()
	created, err := svc.Create(ctx, &model.APICatalog{TenantID: "t1", Name: "Pets", Environment: "dev"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	def, err := svc.CreateDefinition(ctx, created.ID, "t1", &model.APIDefinition{Version: "v2", Title: "Pets v2"})
	if err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListDefinitions(ctx, created.ID, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("versions = %d", len(list))
	}
	stored, err := svc.PutOpenAPI(ctx, created.ID, def.ID, "t1", sampleCatalogOpenAPI)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Title != "Petstore" || stored.SpecType != "openapi" {
		t.Fatalf("openapi = %#v", stored)
	}
	got, err := svc.GetOpenAPI(ctx, created.ID, def.ID, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Document == "" {
		t.Fatal("expected stored document")
	}
	if _, err := svc.GetOpenAPI(ctx, created.ID, created.Definitions[0].ID, "t1"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("missing openapi: %v", err)
	}
	if err := svc.DeleteDefinition(ctx, created.ID, def.ID, "t1"); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteDefinition(ctx, created.ID, created.Definitions[0].ID, "t1"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("last definition delete: %v", err)
	}
}

func TestAPICatalogAttachImportMapsRoutes(t *testing.T) {
	svc, _, _, routes := catalogFixture()
	ctx := context.Background()
	created, err := svc.Create(ctx, &model.APICatalog{TenantID: "t1", Name: "Pets", Environment: "dev"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	routes.items = append(routes.items, model.Route{ID: "r3", TenantID: "t1", ServiceID: "s1", Name: "petstore-pets", Environment: "dev"})
	if err := svc.AttachImport(ctx, "t1", created.Definitions[0].ID, "s1", sampleCatalogOpenAPI, []string{"petstore-pets"}); err != nil {
		t.Fatal(err)
	}
	detail, err := svc.Get(ctx, created.ID, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if !detail.HasOpenAPI {
		t.Fatal("expected openapi after attach")
	}
	if len(detail.Mappings) < 2 {
		t.Fatalf("mappings = %#v", detail.Mappings)
	}
}

func TestAPIPublishHistoryAndTrafficEmptyWithoutMapping(t *testing.T) {
	svc, _, _, _ := catalogFixture()
	svc.SetRelease(&memCatalogConfigs{items: []model.ConfigVersion{{ID: "rev1", TenantID: "t1", Environment: "dev", VersionNumber: 1}}}, nil)
	svc.SetUsage(&memCatalogUsage{
		routes:   []model.UsageBreakdown{{RouteID: "r1", RouteName: "pets-route", RequestCount: 9}},
		services: []model.UsageBreakdown{{ServiceID: "s1", ServiceName: "pets", RequestCount: 9}},
	})
	ctx := context.Background()
	created, err := svc.Create(ctx, &model.APICatalog{TenantID: "t1", Name: "Pets", Environment: "dev"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	history, err := svc.PublishHistory(ctx, created.ID, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if history.Mapped || len(history.Revisions) != 0 {
		t.Fatalf("unmapped history = %#v", history)
	}
	traffic, err := svc.Traffic(ctx, created.ID, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if traffic.Mapped || traffic.RequestCount != 0 {
		t.Fatalf("unmapped traffic = %#v", traffic)
	}
	if _, err := svc.CreateMapping(ctx, created.ID, "t1", &model.APIGatewayMapping{RouteID: "r1"}); err != nil {
		t.Fatal(err)
	}
	history, err = svc.PublishHistory(ctx, created.ID, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if !history.Mapped || len(history.Revisions) != 1 {
		t.Fatalf("mapped history = %#v", history)
	}
	traffic, err = svc.Traffic(ctx, created.ID, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if !traffic.Mapped || traffic.RequestCount != 9 || len(traffic.RouteUsage) != 1 {
		t.Fatalf("mapped traffic = %#v", traffic)
	}
}
