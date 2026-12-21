package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

// kongCall is one request the fake Kong Admin API received.
type kongCall struct {
	Method string
	Path   string
	Body   map[string]any
}

// fakeKong stands in for the Kong Admin API. It hands out fresh ids for every
// create, echoes the ownership tags of created objects on later reads, and
// records every request so tests can assert what reached Kong.
type fakeKong struct {
	server  *httptest.Server
	mu      sync.Mutex
	seq     atomic.Int32
	calls   []kongCall
	objects map[string][]string
}

func newFakeKong(t *testing.T) *fakeKong {
	t.Helper()
	fake := &fakeKong{objects: map[string][]string{}}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := map[string]any{}
		if r.Body != nil {
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil && err != io.EOF {
				t.Errorf("decode %s %s: %v", r.Method, r.URL.Path, err)
			}
		}
		fake.mu.Lock()
		fake.calls = append(fake.calls, kongCall{Method: r.Method, Path: r.URL.Path, Body: body})
		fake.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case http.MethodGet:
			fake.mu.Lock()
			tags, seen := fake.objects[strings.TrimPrefix(r.URL.Path, "/routes/")]
			fake.mu.Unlock()
			if !seen {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": strings.TrimPrefix(r.URL.Path, "/routes/"), "tags": tags})
		default:
			id := fmt.Sprintf("kong-%d", fake.seq.Add(1))
			var tags []string
			if raw, ok := body["tags"].([]any); ok {
				for _, item := range raw {
					if text, ok := item.(string); ok {
						tags = append(tags, text)
					}
				}
			}
			fake.mu.Lock()
			fake.objects[id] = tags
			fake.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"id": id})
		}
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

func (f *fakeKong) gateway() KongGateway {
	return kong.NewClient(f.server.URL)
}

// writes lists the create and update calls Kong received under a path prefix.
func (f *fakeKong) writes(pathPrefix string) []kongCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]kongCall, 0)
	for _, call := range f.calls {
		if call.Method != http.MethodGet && strings.HasPrefix(call.Path, pathPrefix) {
			out = append(out, call)
		}
	}
	return out
}

// seededStore returns an in-memory catalog with one Kong-synced service.
func seededStore(t *testing.T, tenantID, serviceID, name, env string) *memDB {
	t.Helper()
	store := &memDB{}
	if err := store.Create(context.Background(), &model.Service{
		ID: serviceID, TenantID: tenantID, Name: name, Host: "example.com", Protocol: "http", Port: 80, Path: "/",
		Environment: env, KongID: "kong-svc-" + serviceID,
	}); err != nil {
		t.Fatal(err)
	}
	return store
}

func TestCreateRouteAttachesTenantRateLimit(t *testing.T) {
	store := seededStore(t, "t1", "s1", "api", "dev")
	fake := newFakeKong(t)
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, fake.gateway())
	gw.SetTenantReader(quotaTenants{quota: 50})

	created := &model.Route{TenantID: "t1", ServiceID: "s1", Name: "users"}
	if err := gw.CreateRoute(context.Background(), created, []string{"/users"}, []string{"GET"}); err != nil {
		t.Fatalf("create route under a tenant qps quota: %v", err)
	}

	plugins, err := pluginAdapter{store}.ListByRoute(context.Background(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(plugins) != 1 || plugins[0].PluginName != "rate-limiting" {
		t.Fatalf("route plugins = %+v", plugins)
	}
	var createdRoutes []kongCall
	for _, call := range fake.writes("/services/kong-svc-s1/routes") {
		createdRoutes = append(createdRoutes, call)
	}
	if len(createdRoutes) != 1 {
		t.Fatalf("kong route writes = %+v", fake.writes("/services/"))
	}
}
