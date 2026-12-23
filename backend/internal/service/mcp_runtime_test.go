package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

func TestMCPRuntimeInitializeListAndCall(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/orders/ord-1" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.URL.Query().Get("verbose") != "1" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		if r.Header.Get("apikey") != "k-test" {
			t.Errorf("apikey = %s", r.Header.Get("apikey"))
		}
		if r.Header.Get("X-Request-ID") != "mcp-trace-9" {
			t.Errorf("request id = %s", r.Header.Get("X-Request-ID"))
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"id":"ord-1"}`)
	}))
	defer proxy.Close()

	store := &memMCP{}
	catalog := &memDB{}
	if err := catalog.Create(context.Background(), &model.Service{ID: "svc-1", TenantID: "t1", Name: "orders", Host: "orders", Environment: "dev"}); err != nil {
		t.Fatal(err)
	}
	if err := (routeAdapter{catalog}).Create(context.Background(), &model.Route{
		ID: "rt-1", TenantID: "t1", ServiceID: "svc-1", Name: "orders", Paths: `["/api/v1/orders"]`, Methods: `["GET"]`, Environment: "dev",
	}); err != nil {
		t.Fatal(err)
	}
	mcp := newTestMCP(t, store, catalog, newFakeKong())
	server := &model.MCPServer{TenantID: "t1", Env: "dev", Name: "Orders MCP", Slug: "orders", Mode: "rest_adapter"}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatalf("create server: %v", err)
	}
	tool := &model.MCPTool{
		ServerID: server.ID, Name: "get_order", Description: "Get an order", HTTPMethod: "GET",
		PathTemplate: "/api/v1/orders/{order_id}", RouteID: "rt-1", ServiceID: "svc-1", Enabled: true,
		InputSchema: []byte(`{"type":"object","properties":{"order_id":{"type":"string"},"verbose":{"type":"string"}}}`),
	}
	if err := mcp.CreateTool(context.Background(), tool, "t1"); err != nil {
		t.Fatalf("create tool: %v", err)
	}
	runtime, err := NewMCPRuntime(mcp, proxy.URL)
	if err != nil {
		t.Fatal(err)
	}

	status, payload := runtime.Handle(context.Background(), server.ID, []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`), MCPCallCredentials{})
	if status != http.StatusOK {
		t.Fatalf("initialize status = %d", status)
	}
	init := payload.(jsonRPCResponse)
	result := init.Result.(map[string]any)
	if result["protocolVersion"] != "2024-11-05" {
		t.Fatalf("protocol = %v", result["protocolVersion"])
	}
	caps, _ := result["capabilities"].(map[string]any)
	if _, ok := caps["tools"]; !ok {
		t.Fatalf("initialize capabilities = %v", result["capabilities"])
	}
	if _, ok := caps["resources"]; ok {
		t.Fatalf("initialize should not advertise resources: %v", caps)
	}
	if _, ok := caps["prompts"]; ok {
		t.Fatalf("initialize should not advertise prompts: %v", caps)
	}

	status, payload = runtime.Handle(context.Background(), server.ID, []byte(`{"jsonrpc":"2.0","id":11,"method":"resources/list"}`), MCPCallCredentials{})
	if status != http.StatusOK || payload.(jsonRPCResponse).Error == nil || payload.(jsonRPCResponse).Error.Code != -32601 {
		t.Fatalf("resources/list = %+v", payload)
	}
	status, payload = runtime.Handle(context.Background(), server.ID, []byte(`{"jsonrpc":"2.0","id":12,"method":"prompts/list"}`), MCPCallCredentials{})
	if status != http.StatusOK || payload.(jsonRPCResponse).Error == nil || payload.(jsonRPCResponse).Error.Code != -32601 {
		t.Fatalf("prompts/list = %+v", payload)
	}

	status, payload = runtime.Handle(context.Background(), server.ID, []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`), MCPCallCredentials{})
	if status != http.StatusAccepted || payload != nil {
		t.Fatalf("initialized status=%d payload=%v", status, payload)
	}

	status, payload = runtime.Handle(context.Background(), server.ID, []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`), MCPCallCredentials{})
	listed := payload.(jsonRPCResponse).Result.(map[string]any)["tools"].([]map[string]any)
	if status != http.StatusOK || len(listed) != 1 || listed[0]["name"] != "get_order" {
		t.Fatalf("tools/list = %+v", payload)
	}

	call := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_order","arguments":{"order_id":"ord-1","verbose":"1"}}}`
	status, payload = runtime.Handle(WithRequestID(context.Background(), "mcp-trace-9"), server.ID, []byte(call), MCPCallCredentials{APIKey: "k-test"})
	if status != http.StatusOK {
		t.Fatalf("call status = %d", status)
	}
	called := payload.(jsonRPCResponse).Result.(mcpToolCallResult)
	if called.IsError || !strings.Contains(called.Content[0].Text, `{"id":"ord-1"}`) {
		t.Fatalf("call result = %+v", called)
	}
}

func TestMCPRuntimeRejectsUnboundPathAndSSRF(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("proxy should not be called for rejected paths: %s", r.URL.Path)
	}))
	defer proxy.Close()
	store := &memMCP{}
	catalog := &memDB{}
	if err := catalog.Create(context.Background(), &model.Service{ID: "svc-1", TenantID: "t1", Name: "orders", Host: "orders", Environment: "dev"}); err != nil {
		t.Fatal(err)
	}
	if err := (routeAdapter{catalog}).Create(context.Background(), &model.Route{
		ID: "rt-1", TenantID: "t1", ServiceID: "svc-1", Name: "orders", Paths: `["/api/v1/orders"]`, Environment: "dev",
	}); err != nil {
		t.Fatal(err)
	}
	mcp := newTestMCP(t, store, catalog, newFakeKong())
	server := &model.MCPServer{TenantID: "t1", Env: "dev", Name: "Orders MCP", Slug: "orders", Mode: "rest_adapter"}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatal(err)
	}
	if err := mcp.CreateTool(context.Background(), &model.MCPTool{
		ServerID: server.ID, Name: "steal", HTTPMethod: "GET", PathTemplate: "/admin/secret", Enabled: true,
	}, "t1"); err != nil {
		t.Fatal(err)
	}
	runtime, err := NewMCPRuntime(mcp, proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, payload := runtime.Handle(context.Background(), server.ID, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"steal","arguments":{}}}`), MCPCallCredentials{})
	called := payload.(jsonRPCResponse).Result.(mcpToolCallResult)
	if !called.IsError {
		t.Fatalf("expected ssrf/path rejection, got %+v", called)
	}

	if _, err := mapToolRequest(&model.MCPTool{HTTPMethod: "GET", PathTemplate: "/api/v1/orders/{id}"}, map[string]any{"id": "../etc"}); err == nil {
		t.Fatal("expected path traversal rejection")
	}
}

func TestMCPRuntimeCallMapsJSONBody(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s", r.Method)
		}
		raw, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(raw), `"sku":"abc"`) {
			t.Errorf("body = %s", raw)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer proxy.Close()
	store := &memMCP{}
	catalog := &memDB{}
	_ = catalog.Create(context.Background(), &model.Service{ID: "svc-1", TenantID: "t1", Name: "orders", Host: "orders", Environment: "dev"})
	_ = (routeAdapter{catalog}).Create(context.Background(), &model.Route{
		ID: "rt-1", TenantID: "t1", ServiceID: "svc-1", Name: "orders", Paths: `["/api/v1/orders"]`, Environment: "dev",
	})
	mcp := newTestMCP(t, store, catalog, newFakeKong())
	server := &model.MCPServer{TenantID: "t1", Env: "dev", Name: "Orders MCP", Slug: "orders", Mode: "rest_adapter"}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatal(err)
	}
	if err := mcp.CreateTool(context.Background(), &model.MCPTool{
		ServerID: server.ID, Name: "create_order", HTTPMethod: "POST", PathTemplate: "/api/v1/orders", RouteID: "rt-1", Enabled: true,
	}, "t1"); err != nil {
		t.Fatal(err)
	}
	runtime, err := NewMCPRuntime(mcp, proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, payload := runtime.Handle(context.Background(), server.ID, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"create_order","arguments":{"sku":"abc"}}}`), MCPCallCredentials{})
	called := payload.(jsonRPCResponse).Result.(mcpToolCallResult)
	if called.IsError {
		t.Fatalf("call failed: %+v", called)
	}
}

func TestMapToolRequestHonorsExplicitMapping(t *testing.T) {
	tool := &model.MCPTool{
		HTTPMethod: "POST", PathTemplate: "/api/v1/orders/{order_id}",
		ParamMapping: []byte(`{"q":{"in":"query","name":"q"},"trace":{"in":"header","name":"X-Trace"},"note":{"in":"body","name":"note"}}`),
	}
	mapped, err := mapToolRequest(tool, map[string]any{"order_id": "9", "q": "x", "trace": "abc", "note": "hi"})
	if err != nil {
		t.Fatal(err)
	}
	if mapped.Path != "/api/v1/orders/9" || mapped.Query.Get("q") != "x" || mapped.Headers["X-Trace"] != "abc" || mapped.Body["note"] != "hi" {
		t.Fatalf("mapped = %+v", mapped)
	}
}

func TestMCPTestRequiresWriterTenant(t *testing.T) {
	store := &memMCP{}
	catalog := &memDB{}
	mcp := newTestMCP(t, store, catalog, newFakeKong())
	server := &model.MCPServer{TenantID: "t1", Env: "dev", Name: "Orders MCP", Slug: "orders", Mode: "rest_adapter"}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatal(err)
	}
	runtime, err := NewMCPRuntime(mcp, "http://127.0.0.1:8000")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runtime.Test(context.Background(), server.ID, "t2", model.MCPTestRequest{Method: "tools/list"}, MCPCallCredentials{}); err == nil {
		t.Fatal("expected cross-tenant test to fail")
	}
	if _, err := runtime.Test(context.Background(), server.ID, "t1", model.MCPTestRequest{Method: "tools/list", Environment: "prod"}, MCPCallCredentials{}); err == nil {
		t.Fatal("expected unmatched environment test to fail")
	}
	raw, _ := json.Marshal(map[string]any{"ok": true})
	if len(raw) == 0 {
		t.Fatal("marshal")
	}
}
