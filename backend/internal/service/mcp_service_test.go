package service

import (
	"context"
	"encoding/json"
	"errors"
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

type memMCP struct {
	mu      sync.Mutex
	servers []model.MCPServer
	tools   []model.MCPTool
}

func (m *memMCP) CreateServer(ctx context.Context, s *model.MCPServer) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s.ID == "" {
		s.ID = "mcp-" + s.Slug
	}
	m.servers = append(m.servers, *s)
	return nil
}
func (m *memMCP) UpdateServer(ctx context.Context, s *model.MCPServer) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.servers {
		if m.servers[i].ID == s.ID {
			m.servers[i] = *s
			return nil
		}
	}
	return repository.ErrNotFound
}
func (m *memMCP) DeleteServer(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := m.servers[:0]
	found := false
	for _, server := range m.servers {
		if server.ID == id {
			found = true
			continue
		}
		next = append(next, server)
	}
	if !found {
		return repository.ErrNotFound
	}
	m.servers = next
	tools := m.tools[:0]
	for _, tool := range m.tools {
		if tool.ServerID != id {
			tools = append(tools, tool)
		}
	}
	m.tools = tools
	return nil
}
func (m *memMCP) GetServer(ctx context.Context, id string) (*model.MCPServer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, server := range m.servers {
		if server.ID == id {
			copy := server
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}
func (m *memMCP) ListServers(ctx context.Context, tenantID, env string) ([]model.MCPServer, error) {
	if tenantID == "" {
		return nil, repository.ErrTenantRequired
	}
	return m.listServers(tenantID, env, false)
}
func (m *memMCP) ListAllServers(ctx context.Context, env string) ([]model.MCPServer, error) {
	return m.listServers("", env, true)
}
func (m *memMCP) listServers(tenantID, env string, all bool) ([]model.MCPServer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.MCPServer, 0)
	for _, server := range m.servers {
		if (all || server.TenantID == tenantID) && (env == "" || server.Env == env) {
			out = append(out, server)
		}
	}
	return out, nil
}
func (m *memMCP) CreateTool(ctx context.Context, t *model.MCPTool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t.ID == "" {
		t.ID = "tool-" + t.Name
	}
	m.tools = append(m.tools, *t)
	return nil
}
func (m *memMCP) UpdateTool(ctx context.Context, t *model.MCPTool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.tools {
		if m.tools[i].ID == t.ID {
			m.tools[i] = *t
			return nil
		}
	}
	return repository.ErrNotFound
}
func (m *memMCP) DeleteTool(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := m.tools[:0]
	found := false
	for _, tool := range m.tools {
		if tool.ID == id {
			found = true
			continue
		}
		next = append(next, tool)
	}
	if !found {
		return repository.ErrNotFound
	}
	m.tools = next
	return nil
}
func (m *memMCP) GetTool(ctx context.Context, id string) (*model.MCPTool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, tool := range m.tools {
		if tool.ID == id {
			copy := tool
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}
func (m *memMCP) ListTools(ctx context.Context, tenantID, serverID string) ([]model.MCPTool, error) {
	if tenantID == "" {
		return nil, repository.ErrTenantRequired
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.MCPTool, 0)
	for _, tool := range m.tools {
		if tool.TenantID == tenantID && tool.ServerID == serverID {
			out = append(out, tool)
		}
	}
	return out, nil
}
func (m *memMCP) ListEnabledTools(ctx context.Context, serverID string) ([]model.MCPTool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.MCPTool, 0)
	for _, tool := range m.tools {
		if tool.ServerID == serverID && tool.Enabled {
			out = append(out, tool)
		}
	}
	return out, nil
}
func (m *memMCP) GetToolByName(ctx context.Context, serverID, name string) (*model.MCPTool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, tool := range m.tools {
		if tool.ServerID == serverID && tool.Name == name {
			copy := tool
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

type fakeKong struct {
	mu       sync.Mutex
	fail     bool
	services map[string]kong.Service
	routes   map[string]kong.Route
	plugins  map[string]kong.Plugin
	seq      int
}

func newFakeKong() *fakeKong {
	return &fakeKong{services: map[string]kong.Service{}, routes: map[string]kong.Route{}, plugins: map[string]kong.Plugin{}}
}

func (f *fakeKong) next(prefix string) string {
	f.seq++
	return prefix + "-" + itoa(f.seq)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func (f *fakeKong) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.fail && r.Method != http.MethodGet {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"message":"down"}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/services":
			var body kong.Service
			_ = json.NewDecoder(r.Body).Decode(&body)
			body.ID = f.next("svc")
			f.services[body.ID] = body
			_ = json.NewEncoder(w).Encode(body)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/services/"):
			id := strings.TrimPrefix(r.URL.Path, "/services/")
			svc, ok := f.services[id]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(svc)
		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/services/"):
			id := strings.TrimPrefix(r.URL.Path, "/services/")
			var body kong.Service
			_ = json.NewDecoder(r.Body).Decode(&body)
			body.ID = id
			f.services[id] = body
			_ = json.NewEncoder(w).Encode(body)
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/services/"):
			delete(f.services, strings.TrimPrefix(r.URL.Path, "/services/"))
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/routes"):
			var body kong.Route
			_ = json.NewDecoder(r.Body).Decode(&body)
			body.ID = f.next("rt")
			f.routes[body.ID] = body
			_ = json.NewEncoder(w).Encode(body)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/routes/"):
			id := strings.TrimPrefix(r.URL.Path, "/routes/")
			rt, ok := f.routes[id]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(rt)
		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/routes/"):
			id := strings.TrimPrefix(r.URL.Path, "/routes/")
			var body kong.Route
			_ = json.NewDecoder(r.Body).Decode(&body)
			body.ID = id
			f.routes[id] = body
			_ = json.NewEncoder(w).Encode(body)
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/routes/"):
			delete(f.routes, strings.TrimPrefix(r.URL.Path, "/routes/"))
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/plugins":
			var body kong.Plugin
			_ = json.NewDecoder(r.Body).Decode(&body)
			body.ID = f.next("pl")
			f.plugins[body.ID] = body
			_ = json.NewEncoder(w).Encode(body)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/plugins/"):
			id := strings.TrimPrefix(r.URL.Path, "/plugins/")
			plugin, ok := f.plugins[id]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(plugin)
		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/plugins/"):
			id := strings.TrimPrefix(r.URL.Path, "/plugins/")
			var body kong.Plugin
			_ = json.NewDecoder(r.Body).Decode(&body)
			body.ID = id
			f.plugins[id] = body
			_ = json.NewEncoder(w).Encode(body)
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/plugins/"):
			delete(f.plugins, strings.TrimPrefix(r.URL.Path, "/plugins/"))
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
}

func newTestMCP(t *testing.T, store *memMCP, catalog *memDB, fake *fakeKong) *MCPService {
	t.Helper()
	srv := httptest.NewServer(fake.handler())
	t.Cleanup(srv.Close)
	svc, err := NewMCPService(store, catalog, routeAdapter{catalog}, kong.NewClient(srv.URL), "http://backend:8080", "http://localhost:8000", "dev-mcp-runtime-secret")
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestCreateMCPServerRollsBackWhenKongFails(t *testing.T) {
	store := &memMCP{}
	catalog := &memDB{}
	fake := newFakeKong()
	fake.fail = true
	mcp := newTestMCP(t, store, catalog, fake)
	err := mcp.CreateServer(context.Background(), &model.MCPServer{
		TenantID: "t1", Name: "Docs", Slug: "docs", Mode: "proxy", UpstreamURL: "http://mcp.internal:8081",
	})
	if err == nil {
		t.Fatal("expected kong failure")
	}
	list, err := store.ListServers(context.Background(), "t1", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Fatalf("servers left after rollback: %+v", list)
	}
}

func TestCreateMCPServerSyncsKongAndTags(t *testing.T) {
	store := &memMCP{}
	catalog := &memDB{}
	fake := newFakeKong()
	mcp := newTestMCP(t, store, catalog, fake)
	rpm := 60
	server := &model.MCPServer{
		TenantID: "t1", Name: "Docs", Slug: "docs", Mode: "proxy", UpstreamURL: "http://mcp.internal:8081",
		AuthType: "key-auth", RateLimitRPM: &rpm,
	}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatalf("create: %v", err)
	}
	if server.KongServiceID == "" || server.KongRouteID == "" || server.KongAuthPluginID == "" || server.KongRatePluginID == "" {
		t.Fatalf("kong ids missing: %+v", server)
	}
	if server.GatewayPath != "/mcp/t1/docs" {
		t.Fatalf("gateway path = %s", server.GatewayPath)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	svc := fake.services[server.KongServiceID]
	if svc.ReadTimeout != 300000 || svc.ConnectTimeout != 10000 {
		t.Fatalf("timeouts = %+v", svc)
	}
	foundMCP := false
	for _, tag := range svc.Tags {
		if tag == "mcp" {
			foundMCP = true
		}
	}
	if !foundMCP {
		t.Fatalf("missing mcp tag: %v", svc.Tags)
	}
}

func TestDeleteMCPServerLifecycle(t *testing.T) {
	store := &memMCP{}
	catalog := &memDB{}
	fake := newFakeKong()
	mcp := newTestMCP(t, store, catalog, fake)
	server := &model.MCPServer{TenantID: "t1", Name: "Docs", Slug: "docs", Mode: "proxy", UpstreamURL: "http://mcp.internal:8081"}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := mcp.DeleteServer(context.Background(), server.ID, "t1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := store.GetServer(context.Background(), server.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("server still present: %v", err)
	}
}

func TestDeleteMCPServerRetriesAfterKongDeleted(t *testing.T) {
	store := &memMCP{}
	catalog := &memDB{}
	fake := newFakeKong()
	mcp := newTestMCP(t, store, catalog, fake)
	server := &model.MCPServer{TenantID: "t1", Name: "Docs", Slug: "docs", Mode: "proxy", UpstreamURL: "http://mcp.internal:8081"}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatalf("create: %v", err)
	}
	marked := *server
	marked.Status = statusKongDeleted
	if err := store.UpdateServer(context.Background(), &marked); err != nil {
		t.Fatal(err)
	}
	if err := mcp.DeleteServer(context.Background(), server.ID, "t1"); err != nil {
		t.Fatalf("retry delete: %v", err)
	}
}

func TestMCPServerTenantIsolation(t *testing.T) {
	store := &memMCP{}
	catalog := &memDB{}
	mcp := newTestMCP(t, store, catalog, newFakeKong())
	server := &model.MCPServer{TenantID: "t1", Name: "Docs", Slug: "docs", Mode: "proxy", UpstreamURL: "http://mcp.internal:8081"}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := mcp.GetServer(context.Background(), server.ID, "t2"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("cross-tenant get err = %v", err)
	}
	if err := mcp.DeleteServer(context.Background(), server.ID, "t2"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("cross-tenant delete err = %v", err)
	}
	if _, err := mcp.ListServers(context.Background(), "", ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty tenant list err = %v", err)
	}
}

func TestMCPRefuseForeignKongResource(t *testing.T) {
	store := &memMCP{}
	catalog := &memDB{}
	fake := newFakeKong()
	mcp := newTestMCP(t, store, catalog, fake)
	server := &model.MCPServer{TenantID: "t1", Name: "Docs", Slug: "docs", Mode: "proxy", UpstreamURL: "http://mcp.internal:8081"}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatalf("create: %v", err)
	}
	fake.mu.Lock()
	svc := fake.services[server.KongServiceID]
	svc.Tags = []string{"kgp", "tenant:other", "rid:other"}
	fake.services[server.KongServiceID] = svc
	fake.mu.Unlock()
	update := *server
	update.Name = "Docs 2"
	if err := mcp.UpdateServer(context.Background(), &update, "t1"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("foreign kong update err = %v", err)
	}
}
