package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

type memClusters struct {
	mu       sync.Mutex
	clusters []model.KongCluster
}

func (m *memClusters) List(ctx context.Context) ([]model.KongCluster, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.KongCluster, len(m.clusters))
	copy(out, m.clusters)
	return out, nil
}

func (m *memClusters) Get(ctx context.Context, id string) (*model.KongCluster, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.clusters {
		if m.clusters[i].ID == id {
			copy := m.clusters[i]
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (m *memClusters) GetDefault(ctx context.Context) (*model.KongCluster, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.clusters {
		if m.clusters[i].Name == "default" {
			copy := m.clusters[i]
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (m *memClusters) Update(ctx context.Context, cluster *model.KongCluster) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.clusters {
		if m.clusters[i].ID == cluster.ID {
			m.clusters[i] = *cluster
			return nil
		}
	}
	return repository.ErrNotFound
}

func (m *memClusters) TouchHealth(ctx context.Context, id string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.clusters {
		if m.clusters[i].ID == id {
			stamp := at
			m.clusters[i].LastHealthAt = &stamp
			return nil
		}
	}
	return repository.ErrNotFound
}

type stubRuntime struct {
	url     string
	auth    kong.Auth
	healthy error
}

func (s *stubRuntime) Configure(baseURL string, auth kong.Auth) {
	s.url = baseURL
	s.auth = auth
}

func (s *stubRuntime) Healthy(ctx context.Context) error {
	return s.healthy
}

func (s *stubRuntime) Endpoint() (string, kong.Auth) {
	return s.url, s.auth
}

func defaultCluster() model.KongCluster {
	return model.KongCluster{
		ID: "c1", Name: "default", AdminURL: "http://kong:8001", ProxyURL: "http://kong:8000",
		Environment: "dev", Status: "active", AuthType: "none", AuthAPIKeyHeader: "apikey",
	}
}

func TestClusterGetOmitsSecrets(t *testing.T) {
	store := &memClusters{clusters: []model.KongCluster{defaultCluster()}}
	store.clusters[0].AuthType = "token"
	store.clusters[0].AuthToken = "super-secret"
	svc := NewClusterService(store, &stubRuntime{}, "http://fallback:8001", "http://fallback:8000", kong.Auth{})
	got, err := svc.Get(context.Background(), "c1")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if got.AuthToken != "" || got.AuthPassword != "" || got.AuthAPIKey != "" {
		t.Fatalf("secrets leaked on struct: %+v", got)
	}
	if strings.Contains(string(raw), "super-secret") || strings.Contains(string(raw), "auth_token") {
		t.Fatalf("GET json leaked secret: %s", raw)
	}
	if !got.AuthConfigured {
		t.Fatal("expected auth_configured")
	}
}

func TestClusterUpdateAppliesRuntimeAndKeepsBlankSecrets(t *testing.T) {
	store := &memClusters{clusters: []model.KongCluster{defaultCluster()}}
	runtime := &stubRuntime{}
	svc := NewClusterService(store, runtime, "http://fallback:8001", "http://fallback:8000", kong.Auth{Token: "env-token"})
	token := "cluster-token"
	authType := "token"
	admin := "http://kong-admin:8001"
	updated, err := svc.Update(context.Background(), "c1", model.ClusterUpdate{
		AdminURL: &admin, AuthType: &authType, AuthToken: &token,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.AdminURL != admin || updated.AuthToken != "" {
		t.Fatalf("updated = %+v", updated)
	}
	if runtime.url != admin || runtime.auth.Token != "cluster-token" {
		t.Fatalf("runtime url=%s auth=%+v", runtime.url, runtime.auth)
	}
	blank := ""
	if _, err := svc.Update(context.Background(), "c1", model.ClusterUpdate{AuthToken: &blank}); err != nil {
		t.Fatal(err)
	}
	stored, err := store.Get(context.Background(), "c1")
	if err != nil {
		t.Fatal(err)
	}
	if stored.AuthToken != "cluster-token" {
		t.Fatalf("blank secret overwrote stored token: %q", stored.AuthToken)
	}
}

func TestClusterRuntimeFallsBackToConfig(t *testing.T) {
	cluster := defaultCluster()
	cluster.AdminURL = ""
	store := &memClusters{clusters: []model.KongCluster{cluster}}
	runtime := &stubRuntime{}
	svc := NewClusterService(store, runtime, "http://fallback:8001", "http://fallback:8000", kong.Auth{Token: "env-token"})
	if err := svc.ApplyRuntime(context.Background()); err != nil {
		t.Fatal(err)
	}
	if runtime.url != "http://fallback:8001" || runtime.auth.Token != "env-token" {
		t.Fatalf("runtime url=%s auth=%+v", runtime.url, runtime.auth)
	}
}

func TestClusterHealthUsesReadyzProbeAndLastHealthAt(t *testing.T) {
	store := &memClusters{clusters: []model.KongCluster{defaultCluster()}}
	runtime := &stubRuntime{}
	svc := NewClusterService(store, runtime, "http://fallback:8001", "http://fallback:8000", kong.Auth{})
	svc.probeDataPlane = func(ctx context.Context, proxyURL string) error {
		if proxyURL != "http://kong:8000" {
			t.Fatalf("proxy = %s", proxyURL)
		}
		return nil
	}
	health, err := svc.DefaultHealth(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if health.Status != "healthy" || health.ControlPlane.Status != "healthy" || health.DataPlane.Status != "healthy" {
		t.Fatalf("health = %+v", health)
	}
	if health.LastHealthAt == nil {
		t.Fatal("expected last_health_at")
	}
	runtime.healthy = errors.New("kong down")
	health, err = svc.Health(context.Background(), "c1")
	if err != nil {
		t.Fatal(err)
	}
	if health.Status != "unhealthy" || health.ControlPlane.Status != "unhealthy" {
		t.Fatalf("unhealthy health = %+v", health)
	}
}
