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
	mu        sync.Mutex
	servers   []model.MCPServer
	upstreams []model.MCPUpstream
	tools     []model.MCPTool
	resources []model.MCPResource
	prompts   []model.MCPPrompt
	bindings  []model.MCPServerUpstream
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
	resources := m.resources[:0]
	for _, item := range m.resources {
		if item.ServerID != id {
			resources = append(resources, item)
		}
	}
	m.resources = resources
	prompts := m.prompts[:0]
	for _, item := range m.prompts {
		if item.ServerID != id {
			prompts = append(prompts, item)
		}
	}
	m.prompts = prompts
	bindings := m.bindings[:0]
	for _, item := range m.bindings {
		if item.ServerID != id {
			bindings = append(bindings, item)
		}
	}
	m.bindings = bindings
	return nil
}
func (m *memMCP) CreateUpstream(ctx context.Context, u *model.MCPUpstream) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if u.ID == "" {
		u.ID = "up-" + u.Name
	}
	m.upstreams = append(m.upstreams, *u)
	return nil
}
func (m *memMCP) UpdateUpstream(ctx context.Context, u *model.MCPUpstream) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.upstreams {
		if m.upstreams[i].ID == u.ID {
			m.upstreams[i] = *u
			return nil
		}
	}
	return repository.ErrNotFound
}
func (m *memMCP) DeleteUpstream(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := m.upstreams[:0]
	found := false
	for _, upstream := range m.upstreams {
		if upstream.ID == id {
			found = true
			continue
		}
		next = append(next, upstream)
	}
	if !found {
		return repository.ErrNotFound
	}
	m.upstreams = next
	return nil
}
func (m *memMCP) GetUpstream(ctx context.Context, id string) (*model.MCPUpstream, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, upstream := range m.upstreams {
		if upstream.ID == id {
			copy := upstream
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}
func (m *memMCP) ListUpstreams(ctx context.Context, tenantID, env string) ([]model.MCPUpstream, error) {
	if tenantID == "" {
		return nil, repository.ErrTenantRequired
	}
	return m.listUpstreams(tenantID, env, false)
}
func (m *memMCP) ListAllUpstreams(ctx context.Context, env string) ([]model.MCPUpstream, error) {
	return m.listUpstreams("", env, true)
}
func (m *memMCP) listUpstreams(tenantID, env string, all bool) ([]model.MCPUpstream, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.MCPUpstream, 0)
	for _, upstream := range m.upstreams {
		if (all || upstream.TenantID == tenantID) && (env == "" || upstream.Env == env) {
			out = append(out, upstream)
		}
	}
	return out, nil
}
func (m *memMCP) CountServersByUpstream(ctx context.Context, upstreamID string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	seen := map[string]bool{}
	for _, server := range m.servers {
		if server.UpstreamID == upstreamID {
			seen[server.ID] = true
		}
	}
	for _, binding := range m.bindings {
		if binding.UpstreamID == upstreamID {
			seen[binding.ServerID] = true
		}
	}
	return len(seen), nil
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
func (m *memMCP) ListToolsByTenantEnv(ctx context.Context, tenantID, env string) ([]model.MCPTool, error) {
	if tenantID == "" {
		return nil, repository.ErrTenantRequired
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	serverEnv := map[string]string{}
	for _, server := range m.servers {
		serverEnv[server.ID] = server.Env
	}
	out := make([]model.MCPTool, 0)
	for _, tool := range m.tools {
		if tool.TenantID != tenantID {
			continue
		}
		if env != "" && serverEnv[tool.ServerID] != env {
			continue
		}
		out = append(out, tool)
	}
	return out, nil
}
func (m *memMCP) ReplaceEnvironment(ctx context.Context, tenantID, env string, upstreams []model.MCPUpstream, servers []model.MCPServer, tools []model.MCPTool, resources []model.MCPResource, prompts []model.MCPPrompt, bindings []model.MCPServerUpstream) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	dropServers := map[string]bool{}
	keptServers := make([]model.MCPServer, 0, len(m.servers))
	for _, server := range m.servers {
		if server.TenantID == tenantID && server.Env == env {
			dropServers[server.ID] = true
			continue
		}
		keptServers = append(keptServers, server)
	}
	keptTools := make([]model.MCPTool, 0, len(m.tools))
	for _, tool := range m.tools {
		if dropServers[tool.ServerID] {
			continue
		}
		keptTools = append(keptTools, tool)
	}
	keptUpstreams := make([]model.MCPUpstream, 0, len(m.upstreams))
	for _, upstream := range m.upstreams {
		if upstream.TenantID == tenantID && upstream.Env == env {
			continue
		}
		keptUpstreams = append(keptUpstreams, upstream)
	}
	keptResources := make([]model.MCPResource, 0, len(m.resources))
	for _, item := range m.resources {
		if dropServers[item.ServerID] {
			continue
		}
		keptResources = append(keptResources, item)
	}
	keptPrompts := make([]model.MCPPrompt, 0, len(m.prompts))
	for _, item := range m.prompts {
		if dropServers[item.ServerID] {
			continue
		}
		keptPrompts = append(keptPrompts, item)
	}
	keptBindings := make([]model.MCPServerUpstream, 0, len(m.bindings))
	for _, item := range m.bindings {
		if dropServers[item.ServerID] {
			continue
		}
		keptBindings = append(keptBindings, item)
	}
	m.servers = append(keptServers, servers...)
	m.upstreams = append(keptUpstreams, upstreams...)
	m.tools = append(keptTools, tools...)
	m.resources = append(keptResources, resources...)
	m.prompts = append(keptPrompts, prompts...)
	m.bindings = append(keptBindings, bindings...)
	return nil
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
	mu         sync.Mutex
	fail       bool
	failWrites int
	tamperHost string
	services   map[string]kong.Service
	routes     map[string]kong.Route
	plugins    map[string]kong.Plugin
	upstreams  map[string]kong.Upstream
	targets    map[string]kong.Target
	seq        int
}

func newFakeKong() *fakeKong {
	return &fakeKong{
		services:  map[string]kong.Service{},
		routes:    map[string]kong.Route{},
		plugins:   map[string]kong.Plugin{},
		upstreams: map[string]kong.Upstream{},
		targets:   map[string]kong.Target{},
	}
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
		if (f.fail || f.failWrites > 0) && r.Method != http.MethodGet {
			if f.failWrites > 0 {
				f.failWrites--
			}
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, `{"message":"down"}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/services":
			list := make([]kong.Service, 0, len(f.services))
			for _, item := range f.services {
				if f.tamperHost != "" {
					item.Host = f.tamperHost
				}
				list = append(list, item)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": list})
		case r.Method == http.MethodGet && r.URL.Path == "/routes":
			list := make([]kong.Route, 0, len(f.routes))
			for _, item := range f.routes {
				list = append(list, item)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": list})
		case r.Method == http.MethodGet && r.URL.Path == "/upstreams":
			list := make([]kong.Upstream, 0, len(f.upstreams))
			for _, item := range f.upstreams {
				list = append(list, item)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": list})
		case r.Method == http.MethodPost && r.URL.Path == "/upstreams":
			var body kong.Upstream
			_ = json.NewDecoder(r.Body).Decode(&body)
			body.ID = f.next("up")
			f.upstreams[body.ID] = body
			_ = json.NewEncoder(w).Encode(body)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/upstreams/") && strings.HasSuffix(r.URL.Path, "/health"):
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/upstreams/"), "/health")
			list := make([]kong.UpstreamHealth, 0)
			upstream, ok := f.upstreams[id]
			health := "HEALTHCHECKS_OFF"
			if ok && upstream.Healthchecks != nil && upstream.Healthchecks.Active != nil && (upstream.Healthchecks.Active.Healthy.Interval > 0 || upstream.Healthchecks.Active.Unhealthy.Interval > 0) {
				health = "HEALTHY"
			}
			for _, item := range f.targets {
				if item.Upstream != nil && item.Upstream.ID == id {
					list = append(list, kong.UpstreamHealth{ID: item.ID, Target: item.Target, Weight: item.Weight, Health: health, Upstream: item.Upstream})
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": list})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/upstreams/") && strings.HasSuffix(r.URL.Path, "/targets"):
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/upstreams/"), "/targets")
			list := make([]kong.Target, 0)
			for _, item := range f.targets {
				if item.Upstream != nil && item.Upstream.ID == id {
					list = append(list, item)
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": list})
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/targets") && strings.HasPrefix(r.URL.Path, "/upstreams/"):
			parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/upstreams/"), "/")
			var body kong.Target
			_ = json.NewDecoder(r.Body).Decode(&body)
			body.ID = f.next("tg")
			body.Upstream = &kong.Ref{ID: parts[0]}
			f.targets[body.ID] = body
			_ = json.NewEncoder(w).Encode(body)
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/targets/") && strings.HasPrefix(r.URL.Path, "/upstreams/"):
			parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/upstreams/"), "/")
			item, ok := f.targets[parts[2]]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(item)
		case r.Method == http.MethodDelete && strings.Contains(r.URL.Path, "/targets/") && strings.HasPrefix(r.URL.Path, "/upstreams/"):
			parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/upstreams/"), "/")
			delete(f.targets, parts[2])
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/upstreams/"):
			id := strings.TrimPrefix(r.URL.Path, "/upstreams/")
			item, ok := f.upstreams[id]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(item)
		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/upstreams/"):
			id := strings.TrimPrefix(r.URL.Path, "/upstreams/")
			if _, ok := f.upstreams[id]; !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			var body kong.Upstream
			_ = json.NewDecoder(r.Body).Decode(&body)
			body.ID = id
			f.upstreams[id] = body
			_ = json.NewEncoder(w).Encode(body)
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/upstreams/"):
			delete(f.upstreams, strings.TrimPrefix(r.URL.Path, "/upstreams/"))
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/plugins":
			list := make([]kong.Plugin, 0, len(f.plugins))
			for _, item := range f.plugins {
				list = append(list, item)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": list})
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
			if f.tamperHost != "" {
				svc.Host = f.tamperHost
			}
			_ = json.NewEncoder(w).Encode(svc)
		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/services/"):
			id := strings.TrimPrefix(r.URL.Path, "/services/")
			if _, ok := f.services[id]; !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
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
			if _, ok := f.routes[id]; !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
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
			if _, ok := f.plugins[id]; !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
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
	upstreams, err := store.ListUpstreams(context.Background(), "t1", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(upstreams) != 0 {
		t.Fatalf("upstreams left after rollback: %+v", upstreams)
	}
}

func TestCreateMCPServerAttachesHTTPLogWhenIngestConfigured(t *testing.T) {
	store := &memMCP{}
	catalog := &memDB{}
	fake := newFakeKong()
	mcp := newTestMCP(t, store, catalog, fake)
	mcp.SetUsageIngest("http://backend:8080/api/v1/internal/usage", "usage-token")
	server := &model.MCPServer{
		TenantID: "t1", Name: "Docs", Slug: "docs", Mode: "proxy", UpstreamURL: "http://mcp.internal:8081",
		AuthType: "none",
	}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatalf("create: %v", err)
	}
	if server.KongLogPluginID == "" {
		t.Fatalf("missing http-log plugin: %+v", server)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	plugin, ok := fake.plugins[server.KongLogPluginID]
	if !ok || plugin.Name != "http-log" {
		t.Fatalf("http-log plugin = %+v ok=%v", plugin, ok)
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
	if server.KongLogPluginID != "" {
		t.Fatalf("http-log should stay off until usage ingest is configured: %+v", server)
	}
	if server.GatewayPath != "/mcp/t1/docs" {
		t.Fatalf("gateway path = %s", server.GatewayPath)
	}
	if server.UpstreamID == "" || server.Upstream == nil || server.Upstream.URL != "http://mcp.internal:8081" {
		t.Fatalf("upstream not attached: %+v", server)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	svc := fake.services[server.KongServiceID]
	if svc.Host != "mcp.internal" || svc.Port != 8081 {
		t.Fatalf("kong upstream = %s:%d", svc.Host, svc.Port)
	}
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
	if _, err := store.GetUpstream(context.Background(), server.UpstreamID); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("upstream still present: %v", err)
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

func TestCreateMCPServerKeepsBackwardCompatibleUpstreamURL(t *testing.T) {
	store := &memMCP{}
	mcp := newTestMCP(t, store, &memDB{}, newFakeKong())
	server := &model.MCPServer{TenantID: "t1", Name: "Docs", Slug: "docs", Mode: "proxy", UpstreamURL: "http://mcp.internal:8081/mcp"}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatalf("create: %v", err)
	}
	got, err := mcp.GetServer(context.Background(), server.ID, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if got.UpstreamURL != "http://mcp.internal:8081/mcp" {
		t.Fatalf("upstream_url = %s", got.UpstreamURL)
	}
	if got.UpstreamID == "" || got.Upstream == nil {
		t.Fatalf("missing upstream object: %+v", got)
	}
	if got.Upstream.URL != got.UpstreamURL || got.Upstream.TenantID != "t1" {
		t.Fatalf("upstream object = %+v", got.Upstream)
	}
	listed, err := mcp.ListUpstreams(context.Background(), "t1", "dev")
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].ID != got.UpstreamID {
		t.Fatalf("listed upstreams = %+v", listed)
	}

	got.UpstreamURL = "http://mcp.internal:9090/mcp"
	if err := mcp.UpdateServer(context.Background(), got, "t1"); err != nil {
		t.Fatalf("update: %v", err)
	}
	updated, err := mcp.GetUpstream(context.Background(), got.UpstreamID, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if updated.URL != "http://mcp.internal:9090/mcp" {
		t.Fatalf("updated upstream url = %s", updated.URL)
	}
}
