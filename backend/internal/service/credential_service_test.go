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

type memCredentials struct {
	mu    sync.Mutex
	items []model.Credential
}

func (m *memCredentials) Create(ctx context.Context, c *model.Credential) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c.ID == "" {
		c.ID = "cred-1"
	}
	m.items = append(m.items, *c)
	return nil
}
func (m *memCredentials) Update(ctx context.Context, c *model.Credential) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.items {
		if m.items[i].ID == c.ID {
			m.items[i] = *c
			return nil
		}
	}
	return repository.ErrNotFound
}
func (m *memCredentials) Delete(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := make([]model.Credential, 0, len(m.items))
	found := false
	for _, item := range m.items {
		if item.ID == id {
			found = true
			continue
		}
		next = append(next, item)
	}
	if !found {
		return repository.ErrNotFound
	}
	m.items = next
	return nil
}
func (m *memCredentials) GetByID(ctx context.Context, id string) (*model.Credential, error) {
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
func (m *memCredentials) List(ctx context.Context, tenantID string) ([]model.Credential, error) {
	if tenantID == "" {
		return nil, repository.ErrTenantRequired
	}
	return m.list(tenantID, false)
}
func (m *memCredentials) ListAll(ctx context.Context) ([]model.Credential, error) {
	return m.list("", true)
}
func (m *memCredentials) list(tenantID string, allTenants bool) ([]model.Credential, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.Credential, 0)
	for _, item := range m.items {
		if allTenants || item.TenantID == tenantID {
			item.KeyHash = ""
			out = append(out, item)
		}
	}
	return out, nil
}
func (m *memCredentials) CountActiveByApp(ctx context.Context, appID string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, item := range m.items {
		if item.AppID == appID && item.Status == "active" {
			n++
		}
	}
	return n, nil
}
func (m *memCredentials) ActiveTypes(ctx context.Context, tenantID string) (map[string]bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]bool{}
	for _, item := range m.items {
		if item.TenantID == tenantID && item.Status == "active" {
			out[item.Type] = true
		}
	}
	return out, nil
}

type nopPlugins struct{}

func (nopPlugins) EnsureTenantPlugins(ctx context.Context, tenantID, typ string) error { return nil }

func TestCreateCredentialRollsBackWhenKongFails(t *testing.T) {
	store := &memCredentials{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet:
			http.NotFound(w, r)
		case r.Method == http.MethodPost && len(r.URL.Path) > 0 && containsPath(r.URL.Path, "/key-auth"):
			w.WriteHeader(http.StatusInternalServerError)
			if _, err := io.WriteString(w, `{"message":"nope"}`); err != nil {
				return
			}
		case r.Method == http.MethodPost:
			w.Header().Set("Content-Type", "application/json")
			if _, err := io.WriteString(w, `{"id":"consumer-1","username":"tenant"}`); err != nil {
				return
			}
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	svc := NewCredentialService(store, kong.NewClient(srv.URL), nopPlugins{}, "test-hash-secret")
	_, err := svc.Create(context.Background(), "tenant-1", "mobile", "api_key", "user-1", nil)
	if err == nil {
		t.Fatal("expected kong failure")
	}
	list, err := store.List(context.Background(), "tenant-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Fatalf("credentials left behind: %+v", list)
	}
}

func TestRevokeRestoresStatusWhenKongFails(t *testing.T) {
	store := &memCredentials{}
	if err := store.Create(context.Background(), &model.Credential{
		ID: "cred-1", TenantID: "tenant-1", Type: "api_key", Name: "mobile", Status: "active",
		ConsumerID: "consumer-1", KongCredentialID: "key-1",
	}); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		if _, err := io.WriteString(w, `{"message":"nope"}`); err != nil {
			return
		}
	}))
	defer srv.Close()
	svc := NewCredentialService(store, kong.NewClient(srv.URL), nopPlugins{}, "test-hash-secret")
	if err := svc.Revoke(context.Background(), "cred-1", "tenant-1"); err == nil {
		t.Fatal("expected revoke failure")
	}
	got, err := store.GetByID(context.Background(), "cred-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "active" {
		t.Fatalf("status = %s, want active", got.Status)
	}
}

func containsPath(path, part string) bool {
	return len(path) >= len(part) && (path == part || (len(path) > 0 && indexOf(path, part) >= 0))
}

func indexOf(path, part string) int {
	for i := 0; i+len(part) <= len(path); i++ {
		if path[i:i+len(part)] == part {
			return i
		}
	}
	return -1
}
