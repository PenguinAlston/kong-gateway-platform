package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

type memApps struct {
	mu    sync.Mutex
	items []model.ConsumerApp
}

func (m *memApps) Create(ctx context.Context, item *model.ConsumerApp) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if item.ID == "" {
		item.ID = "app-" + item.Slug
	}
	for _, existing := range m.items {
		if existing.TenantID == item.TenantID && existing.Slug == item.Slug {
			return ErrConflict
		}
		if item.IsDefault && existing.TenantID == item.TenantID && existing.IsDefault {
			return ErrConflict
		}
	}
	m.items = append(m.items, *item)
	return nil
}

func (m *memApps) Update(ctx context.Context, item *model.ConsumerApp) error {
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

func (m *memApps) Delete(ctx context.Context, id string) error {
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

func (m *memApps) GetByID(ctx context.Context, id string) (*model.ConsumerApp, error) {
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

func (m *memApps) GetDefault(ctx context.Context, tenantID string) (*model.ConsumerApp, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, item := range m.items {
		if item.TenantID == tenantID && item.IsDefault {
			copy := item
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (m *memApps) List(ctx context.Context, tenantID string) ([]model.ConsumerApp, error) {
	if tenantID == "" {
		return nil, repository.ErrTenantRequired
	}
	return m.list(tenantID, false)
}

func (m *memApps) ListAll(ctx context.Context) ([]model.ConsumerApp, error) {
	return m.list("", true)
}

func (m *memApps) list(tenantID string, all bool) ([]model.ConsumerApp, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.ConsumerApp, 0)
	for _, item := range m.items {
		if all || item.TenantID == tenantID {
			out = append(out, item)
		}
	}
	return out, nil
}

func TestEnsureDefaultAppKeepsTenantConsumerName(t *testing.T) {
	store := &memApps{}
	svc := NewAppService(store, nil, nil)
	app, err := svc.EnsureDefault(context.Background(), "tenant-1")
	if err != nil {
		t.Fatal(err)
	}
	if !app.IsDefault || app.Slug != "default" {
		t.Fatalf("default app = %+v", app)
	}
	if app.KongUsername != DefaultConsumerUsername("tenant-1") {
		t.Fatalf("kong username = %s", app.KongUsername)
	}
	if app.KongUsername != KongObjectName("tenant-1", "consumer", "default") {
		t.Fatalf("default consumer naming drifted: %s", app.KongUsername)
	}
}

func TestCreateAppUsesTenantSafeConsumerName(t *testing.T) {
	store := &memApps{}
	var createdUser string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet:
			http.NotFound(w, r)
		case r.Method == http.MethodPost:
			createdUser = r.URL.Path
			w.Header().Set("Content-Type", "application/json")
			if _, err := io.WriteString(w, `{"id":"consumer-app","username":"tenant-1--app--mobile"}`); err != nil {
				return
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	svc := NewAppService(store, nil, kong.NewClient(srv.URL))
	app, err := svc.Create(context.Background(), &model.ConsumerApp{TenantID: "tenant-1", Name: "Mobile", Slug: "mobile"})
	if err != nil {
		t.Fatal(err)
	}
	want := KongObjectName("tenant-1", "app", "mobile")
	if app.KongUsername != want {
		t.Fatalf("username = %s, want %s", app.KongUsername, want)
	}
	if app.KongConsumerID != "consumer-app" {
		t.Fatalf("kong consumer id = %s", app.KongConsumerID)
	}
	if createdUser != "/consumers" {
		t.Fatalf("kong path = %s", createdUser)
	}
}

func TestCreateCredentialSelectsAppConsumer(t *testing.T) {
	apps := &memApps{}
	creds := &memCredentials{}
	var consumerPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && containsPath(r.URL.Path, "/consumers/"):
			http.NotFound(w, r)
		case r.Method == http.MethodPost && containsPath(r.URL.Path, "/key-auth"):
			w.Header().Set("Content-Type", "application/json")
			if _, err := io.WriteString(w, `{"id":"key-1"}`); err != nil {
				return
			}
		case r.Method == http.MethodPost:
			consumerPath = r.URL.Path
			w.Header().Set("Content-Type", "application/json")
			if _, err := io.WriteString(w, `{"id":"consumer-mobile","username":"tenant-1--app--mobile"}`); err != nil {
				return
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	client := kong.NewClient(srv.URL)
	appSvc := NewAppService(apps, creds, client)
	created, err := appSvc.Create(context.Background(), &model.ConsumerApp{TenantID: "tenant-1", Name: "Mobile", Slug: "mobile"})
	if err != nil {
		t.Fatal(err)
	}
	credSvc := NewCredentialService(creds, client, nopPlugins{}, "test-hash-secret")
	credSvc.SetApps(appSvc)
	issued, err := credSvc.CreateForApp(context.Background(), "tenant-1", created.ID, "mobile-key", "api_key", "user-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if issued.AppID != created.ID {
		t.Fatalf("issued app = %s", issued.AppID)
	}
	list, err := creds.List(context.Background(), "tenant-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].AppID != created.ID {
		t.Fatalf("stored credential = %+v", list)
	}
	if consumerPath != "/consumers" {
		t.Fatalf("consumer create path = %s", consumerPath)
	}
}

func TestDeleteDefaultAppRejected(t *testing.T) {
	store := &memApps{}
	svc := NewAppService(store, nil, nil)
	app, err := svc.EnsureDefault(context.Background(), "tenant-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(context.Background(), app.ID, "tenant-1"); err == nil {
		t.Fatal("expected default app delete to fail")
	}
}
