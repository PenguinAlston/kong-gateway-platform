package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

func TestMCPRuntimeResourcesAndPrompts(t *testing.T) {
	store := &memMCP{}
	mcp := newTestMCP(t, store, &memDB{}, newFakeKong())
	server := &model.MCPServer{TenantID: "t1", Env: "dev", Name: "Docs MCP", Slug: "docs", Mode: "rest_adapter"}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatalf("create server: %v", err)
	}
	resource := &model.MCPResource{
		ServerID: server.ID, Name: "readme", URI: "mcp://resource/readme", MIMEType: "text/plain",
		Content: "hello catalog", Enabled: true,
	}
	if err := mcp.CreateResource(context.Background(), resource, "t1"); err != nil {
		t.Fatalf("create resource: %v", err)
	}
	prompt := &model.MCPPrompt{
		ServerID: server.ID, Name: "summarize", Description: "Summarize an order",
		Arguments: []model.MCPPromptArgument{{Name: "order_id", Required: true}},
		Template:  "Summarize order {{order_id}}", Enabled: true,
	}
	if err := mcp.CreatePrompt(context.Background(), prompt, "t1"); err != nil {
		t.Fatalf("create prompt: %v", err)
	}

	runtime, err := NewMCPRuntime(mcp, "http://127.0.0.1:9")
	if err != nil {
		t.Fatal(err)
	}

	status, payload := runtime.Handle(context.Background(), server.ID, []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`), MCPCallCredentials{})
	if status != http.StatusOK {
		t.Fatalf("initialize status = %d", status)
	}
	caps := payload.(jsonRPCResponse).Result.(map[string]any)["capabilities"].(map[string]any)
	if _, ok := caps["resources"]; !ok {
		t.Fatalf("missing resources capability: %v", caps)
	}
	if _, ok := caps["prompts"]; !ok {
		t.Fatalf("missing prompts capability: %v", caps)
	}

	status, payload = runtime.Handle(context.Background(), server.ID, []byte(`{"jsonrpc":"2.0","id":2,"method":"resources/list"}`), MCPCallCredentials{})
	listed := payload.(jsonRPCResponse).Result.(map[string]any)["resources"].([]map[string]any)
	if status != http.StatusOK || len(listed) != 1 || listed[0]["uri"] != "mcp://resource/readme" {
		t.Fatalf("resources/list = %+v", payload)
	}

	status, payload = runtime.Handle(context.Background(), server.ID, []byte(`{"jsonrpc":"2.0","id":3,"method":"resources/read","params":{"uri":"mcp://resource/readme"}}`), MCPCallCredentials{})
	contents := payload.(jsonRPCResponse).Result.(map[string]any)["contents"].([]map[string]any)
	if status != http.StatusOK || contents[0]["text"] != "hello catalog" {
		t.Fatalf("resources/read = %+v", payload)
	}

	status, payload = runtime.Handle(context.Background(), server.ID, []byte(`{"jsonrpc":"2.0","id":4,"method":"prompts/get","params":{"name":"summarize","arguments":{"order_id":"ord-9"}}}`), MCPCallCredentials{})
	messages := payload.(jsonRPCResponse).Result.(map[string]any)["messages"].([]map[string]any)
	text := messages[0]["content"].(map[string]any)["text"]
	if status != http.StatusOK || text != "Summarize order ord-9" {
		t.Fatalf("prompts/get = %+v", payload)
	}
}

func TestMCPAggregationPrefixesAndRoutesCalls(t *testing.T) {
	orders := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("apikey") != "" || r.Header.Get("Authorization") != "" {
			t.Errorf("client credentials leaked to orders upstream")
		}
		var req jsonRPCRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "tools/list":
			_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"get_order","description":"Get order","inputSchema":{"type":"object"}}]}}`)
		case "tools/call":
			_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"orders-ok"}],"isError":false}}`)
		default:
			_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{}}`)
		}
	}))
	defer orders.Close()
	billing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req jsonRPCRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "tools/list":
			_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"get_order","description":"Get invoice","inputSchema":{"type":"object"}}]}}`)
		case "tools/call":
			var params mcpCallParams
			_ = json.Unmarshal(req.Params, &params)
			if params.Name != "get_order" {
				t.Errorf("billing call name = %s", params.Name)
			}
			_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"billing-ok"}],"isError":false}}`)
		default:
			_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{}}`)
		}
	}))
	defer billing.Close()

	store := &memMCP{}
	mcp := newTestMCP(t, store, &memDB{}, newFakeKong())
	server := &model.MCPServer{
		TenantID: "t1", Env: "dev", Name: "Agg", Slug: "agg", Mode: "proxy", UpstreamURL: orders.URL,
	}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatalf("create server: %v", err)
	}
	if _, err := mcp.AttachUpstream(context.Background(), server.ID, "t1", model.MCPAttachUpstreamRequest{
		Namespace: "billing", Name: "Billing", URL: billing.URL,
	}); err != nil {
		t.Fatalf("attach upstream: %v", err)
	}

	runtime, err := NewMCPRuntime(mcp, "http://127.0.0.1:9")
	if err != nil {
		t.Fatal(err)
	}
	status, payload := runtime.Handle(context.Background(), server.ID, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`), MCPCallCredentials{APIKey: "client-key"})
	if status != http.StatusOK {
		t.Fatalf("list status = %d payload=%+v", status, payload)
	}
	tools := payload.(jsonRPCResponse).Result.(map[string]any)["tools"].([]map[string]any)
	names := map[string]bool{}
	for _, tool := range tools {
		names[tool["name"].(string)] = true
	}
	if !names["agg.get_order"] || !names["billing.get_order"] {
		t.Fatalf("namespaced tools = %v", names)
	}

	status, payload = runtime.Handle(context.Background(), server.ID, []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"billing.get_order","arguments":{}}}`), MCPCallCredentials{APIKey: "client-key"})
	if status != http.StatusOK {
		t.Fatalf("call status = %d", status)
	}
	raw, err := json.Marshal(payload.(jsonRPCResponse).Result)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "billing-ok") {
		t.Fatalf("call result = %s", raw)
	}
}

func TestMCPAggregationRejectsUnprefixedConflictAfterAttach(t *testing.T) {
	store := &memMCP{}
	catalog := &memDB{}
	mcp := newTestMCP(t, store, catalog, newFakeKong())
	server := &model.MCPServer{TenantID: "t1", Env: "dev", Name: "Orders", Slug: "orders", Mode: "rest_adapter"}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatal(err)
	}
	tool := &model.MCPTool{ServerID: server.ID, Name: "get_order", HTTPMethod: "GET", PathTemplate: "/orders", Enabled: true}
	if err := mcp.CreateTool(context.Background(), tool, "t1"); err != nil {
		t.Fatal(err)
	}
	if _, err := mcp.AttachUpstream(context.Background(), server.ID, "t1", model.MCPAttachUpstreamRequest{Namespace: "billing", Name: "Billing"}); err != nil {
		t.Fatalf("attach: %v", err)
	}
	listed, err := mcp.ListTools(context.Background(), server.ID, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].Name != "orders.get_order" {
		t.Fatalf("prefixed tool = %+v", listed)
	}
	dup := &model.MCPTool{ServerID: server.ID, Name: "get_order", SourceName: "get_order", UpstreamID: server.UpstreamID, HTTPMethod: "GET", PathTemplate: "/orders/2", Enabled: true}
	if err := mcp.CreateTool(context.Background(), dup, "t1"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("duplicate namespaced tool err = %v", err)
	}
}

func TestCreateResourceRejectsProxyServer(t *testing.T) {
	store := &memMCP{}
	mcp := newTestMCP(t, store, &memDB{}, newFakeKong())
	server := &model.MCPServer{TenantID: "t1", Env: "dev", Name: "Proxy", Slug: "proxy", Mode: "proxy", UpstreamURL: "http://mcp.internal:8081"}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatal(err)
	}
	err := mcp.CreateResource(context.Background(), &model.MCPResource{ServerID: server.ID, Name: "x", Content: "y"}, "t1")
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("proxy resource err = %v", err)
	}
}
