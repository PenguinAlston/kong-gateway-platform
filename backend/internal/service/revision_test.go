package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

func TestRevisionSnapshotIsImmutableAndRequiresCluster(t *testing.T) {
	store := &memDB{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"kong-svc"}`)
	}))
	defer srv.Close()
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, kong.NewClient(srv.URL))
	configs := &memConfigs{}
	cfg := NewConfigService(gw, configs)

	created := &model.Service{TenantID: "t1", Name: "api", Host: "a.example", Protocol: "http", Port: 80, Path: "/"}
	if err := gw.CreateService(context.Background(), created); err != nil {
		t.Fatal(err)
	}
	first, err := cfg.Publish(context.Background(), "t1", "dev", "user-1", "initial")
	if err != nil {
		t.Fatal(err)
	}
	if first.ClusterID != "cluster-1" {
		t.Fatalf("cluster_id = %q", first.ClusterID)
	}
	if len(first.ResourceKinds) != 3 {
		t.Fatalf("resource_kinds = %v", first.ResourceKinds)
	}
	original := first.ConfigSnapshot

	current, err := store.GetByID(context.Background(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	current.Host = "b.example"
	if err := store.Update(context.Background(), current); err != nil {
		t.Fatal(err)
	}
	second, err := cfg.Publish(context.Background(), "t1", "dev", "user-1", "second")
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := cfg.Get(context.Background(), first.ID, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.ConfigSnapshot != original {
		t.Fatalf("old snapshot mutated: %s", reloaded.ConfigSnapshot)
	}
	if second.ConfigSnapshot == original {
		t.Fatal("new revision reused the previous snapshot")
	}
	var snap model.Snapshot
	if err := json.Unmarshal([]byte(second.ConfigSnapshot), &snap); err != nil {
		t.Fatal(err)
	}
	if snap.ClusterID != "cluster-1" || len(snap.ResourceKinds) != 3 {
		t.Fatalf("snapshot = %+v", snap)
	}

	listed, err := cfg.List(context.Background(), "t1", "dev")
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 {
		t.Fatalf("list = %d", len(listed))
	}
	if _, err := cfg.List(context.Background(), "", "dev"); err == nil {
		t.Fatal("expected tenant-scoped list to reject empty tenant")
	}
	if _, err := cfg.Get(context.Background(), first.ID, "other-tenant"); err == nil {
		t.Fatal("expected tenant-scoped get to reject another tenant")
	}
}

func TestPublishRequiresClusterID(t *testing.T) {
	store := &memDB{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"kong-svc"}`)
	}))
	defer srv.Close()
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, kong.NewClient(srv.URL))
	cfg := NewConfigService(gw, &emptyClusterConfigs{memConfigs: &memConfigs{}})
	if _, err := cfg.Publish(context.Background(), "t1", "dev", "user-1", "initial"); err == nil {
		t.Fatal("expected cluster_id required")
	}
}

type emptyClusterConfigs struct {
	*memConfigs
}

func (e *emptyClusterConfigs) DefaultClusterID(ctx context.Context) (string, error) {
	return "", nil
}
