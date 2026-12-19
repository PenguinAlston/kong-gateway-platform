package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

func TestTenantScopedListRejectsEmptyTenant(t *testing.T) {
	store := &memDB{}
	if err := store.Create(context.Background(), &model.Service{ID: "s1", TenantID: "t1", Name: "api", Host: "a.example", Environment: "dev"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Create(context.Background(), &model.Service{ID: "s2", TenantID: "t2", Name: "api", Host: "b.example", Environment: "dev"}); err != nil {
		t.Fatal(err)
	}
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, nil)
	if _, err := gw.ListServices(context.Background(), "", ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty tenant list err = %v", err)
	}
	list, err := gw.ListServices(context.Background(), "t1", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].TenantID != "t1" {
		t.Fatalf("tenant list = %+v", list)
	}
	all, err := gw.ListAllServices(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("global list = %+v", all)
	}
	if _, err := store.List(context.Background(), "", ""); !errors.Is(err, repository.ErrTenantRequired) {
		t.Fatalf("repo empty tenant err = %v", err)
	}
}

func TestCrossTenantIDORRejected(t *testing.T) {
	store := &memDB{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"kong-obj"}`)
	}))
	defer srv.Close()
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, kong.NewClient(srv.URL))
	ctx := context.Background()
	created := &model.Service{TenantID: "t1", Name: "api", Host: "example.com"}
	if err := gw.CreateService(ctx, created); err != nil {
		t.Fatal(err)
	}
	route := &model.Route{TenantID: "t1", ServiceID: created.ID, Name: "users", Environment: "dev"}
	if err := gw.CreateRoute(ctx, route, []string{"/users"}, []string{"GET"}); err != nil {
		t.Fatal(err)
	}
	plugin := &model.Plugin{TenantID: "t1", Name: "cors", PluginName: "cors", ServiceID: created.ID, Config: "{}", Enabled: true}
	if err := gw.CreatePlugin(ctx, plugin); err != nil {
		t.Fatal(err)
	}

	if _, err := gw.GetService(ctx, created.ID, "t2"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("detail err = %v", err)
	}
	if err := gw.UpdateService(ctx, &model.Service{ID: created.ID, Host: "evil.example"}, "t2"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("update service err = %v", err)
	}
	if err := gw.DeleteService(ctx, created.ID, "t2"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("delete service err = %v", err)
	}
	if err := gw.UpdateRoute(ctx, &model.Route{ID: route.ID, Name: "stolen"}, "t2", nil); !errors.Is(err, ErrForbidden) {
		t.Fatalf("update route err = %v", err)
	}
	if err := gw.DeleteRoute(ctx, route.ID, "t2"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("delete route err = %v", err)
	}
	if err := gw.UpdatePlugin(ctx, &model.Plugin{ID: plugin.ID, Name: "stolen"}, "t2", nil); !errors.Is(err, ErrForbidden) {
		t.Fatalf("update plugin err = %v", err)
	}
	if err := gw.DeletePlugin(ctx, plugin.ID, "t2"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("delete plugin err = %v", err)
	}
	list, err := gw.ListServices(ctx, "t2", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Fatalf("cross-tenant list = %+v", list)
	}
}

func TestKongOwnershipTagsAndForeignReject(t *testing.T) {
	store := &memDB{}
	var createdTags []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/services":
			var body kong.Service
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode: %v", err)
			}
			createdTags = body.Tags
			_, _ = io.WriteString(w, `{"id":"kong-svc","tags":["kgp"]}`)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/services/"):
			_, _ = io.WriteString(w, `{"id":"kong-svc","tags":["kgp","tenant:other","rid:foreign"]}`)
		default:
			_, _ = io.WriteString(w, `{"id":"kong-svc"}`)
		}
	}))
	defer srv.Close()
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, kong.NewClient(srv.URL))
	created := &model.Service{TenantID: "t1", Name: "api", Host: "example.com"}
	if err := gw.CreateService(context.Background(), created); err != nil {
		t.Fatal(err)
	}
	if !containsTag(createdTags, "kgp") || !containsTag(createdTags, "tenant:t1") || !containsTag(createdTags, "rid:"+created.ID) {
		t.Fatalf("tags = %v", createdTags)
	}
	if err := gw.UpdateService(context.Background(), &model.Service{ID: created.ID, Host: "new.example"}, "t1"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("foreign tagged update err = %v", err)
	}
}

func TestKongUntaggedLegacyResourceStillUpdates(t *testing.T) {
	store := &memDB{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"kong-svc"}`)
	}))
	defer srv.Close()
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, kong.NewClient(srv.URL))
	created := &model.Service{TenantID: "t1", Name: "api", Host: "old.example"}
	if err := gw.CreateService(context.Background(), created); err != nil {
		t.Fatal(err)
	}
	if err := gw.UpdateService(context.Background(), &model.Service{ID: created.ID, Host: "new.example"}, "t1"); err != nil {
		t.Fatalf("legacy untagged update: %v", err)
	}
}

func TestPublishSucceedsWhenAuditFails(t *testing.T) {
	store := &memDB{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"kong-svc"}`)
	}))
	defer srv.Close()
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, kong.NewClient(srv.URL))
	gw.SetAuditor(failingAuditor{})
	cfg := NewConfigService(gw, &memConfigs{})
	cfg.SetAuditor(failingAuditor{})
	created := &model.Service{TenantID: "t1", Name: "api", Host: "a.example"}
	if err := gw.CreateService(context.Background(), created); err != nil {
		t.Fatal(err)
	}
	version, err := cfg.Publish(context.Background(), "t1", "dev", "user-1", "initial")
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if version.Status != "published" {
		t.Fatalf("status = %s", version.Status)
	}
}

func TestDeleteRetryAfterKongDeletedStatus(t *testing.T) {
	store := &memDB{}
	var deletes atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			deletes.Add(1)
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"kong-svc"}`)
	}))
	defer srv.Close()
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, kong.NewClient(srv.URL))
	created := &model.Service{TenantID: "t1", Name: "api", Host: "example.com"}
	if err := gw.CreateService(context.Background(), created); err != nil {
		t.Fatal(err)
	}
	if err := store.Update(context.Background(), &model.Service{
		ID: created.ID, TenantID: "t1", Name: "api", Protocol: "http", Host: "example.com", Port: 80, Path: "/",
		Status: statusKongDeleted, KongID: created.KongID, Environment: "dev",
	}); err != nil {
		t.Fatal(err)
	}
	if err := gw.DeleteService(context.Background(), created.ID, "t1"); err != nil {
		t.Fatal(err)
	}
	if deletes.Load() != 0 {
		t.Fatalf("kong deletes = %d, want 0 for kong_deleted retry", deletes.Load())
	}
	if _, err := store.GetByID(context.Background(), created.ID); err == nil {
		t.Fatal("platform row should be gone")
	}
}

func TestDebugProxyRejectsLinkLocalAndIgnoresProxyEnv(t *testing.T) {
	if _, err := NewDebugService("http://169.254.169.254", fakeRoutes{}); err == nil {
		t.Fatal("link-local proxy url was accepted")
	}
	proxyHits := 0
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits++
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `ok`)
	}))
	defer proxy.Close()
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	t.Setenv("http_proxy", "http://127.0.0.1:1")
	debug, err := NewDebugService(proxy.URL, fakeRoutes{items: []model.Route{{
		ID: "r1", TenantID: "t1", ServiceID: "s1", Name: "users", Paths: `["/users"]`, Methods: `["GET"]`, Environment: "dev",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := debug.Send(context.Background(), "t1", DebugRequest{Method: "GET", Path: "/users/1"}); err != nil {
		t.Fatal(err)
	}
	if proxyHits != 1 {
		t.Fatalf("proxy hits = %d", proxyHits)
	}
}

func TestDebugProxyRejectsReboundLinkLocal(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer proxy.Close()
	debug, err := NewDebugService(proxy.URL, fakeRoutes{items: []model.Route{{
		ID: "r1", TenantID: "t1", ServiceID: "s1", Name: "users", Paths: `["/users"]`, Methods: `["GET"]`, Environment: "dev",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	debug.client = newDebugHTTPClient(debug.proxy, func(ctx context.Context, host string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("169.254.169.254")}, nil
	})
	if _, err := debug.Send(context.Background(), "t1", DebugRequest{Method: "GET", Path: "/users/1"}); err == nil {
		t.Fatal("rebound metadata address was accepted")
	}
}

type failingAuditor struct{}

func (failingAuditor) Record(ctx context.Context, entry model.AuditLog) error {
	return errors.New("audit store down")
}

func containsTag(tags []string, want string) bool {
	for _, tag := range tags {
		if tag == want {
			return true
		}
	}
	return false
}
