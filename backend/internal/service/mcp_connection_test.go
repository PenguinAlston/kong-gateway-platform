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

func TestProxyConnectionHitsStoredUpstream(t *testing.T) {
	var gotMethod, gotPath, gotBody string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-03-26"}}`)
	}))
	defer upstream.Close()

	store := &memMCP{}
	mcp := newTestMCP(t, store, &memDB{}, newFakeKong())
	server := &model.MCPServer{
		TenantID: "t1", Env: "dev", Name: "Docs", Slug: "docs", Mode: "proxy",
		UpstreamURL: upstream.URL + "/mcp",
	}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatalf("create: %v", err)
	}

	result, err := mcp.TestProxyConnection(context.Background(), server.ID, "t1", "dev")
	if err != nil {
		t.Fatalf("test: %v", err)
	}
	if result.Error != "" {
		t.Fatalf("unexpected error: %s", result.Error)
	}
	if result.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", result.StatusCode)
	}
	if result.LatencyMs < 0 {
		t.Fatalf("latency = %d", result.LatencyMs)
	}
	if gotMethod != http.MethodPost || gotPath != "/mcp" {
		t.Fatalf("upstream saw %s %s", gotMethod, gotPath)
	}
	if !strings.Contains(gotBody, `"method":"initialize"`) {
		t.Fatalf("body = %s", gotBody)
	}
	if !strings.Contains(result.URL, "/mcp") {
		t.Fatalf("result url = %s", result.URL)
	}
}

func TestProxyConnectionRejectsMetadataAndRedirects(t *testing.T) {
	store := &memMCP{}
	mcp := newTestMCP(t, store, &memDB{}, newFakeKong())
	blocked := &model.MCPServer{
		TenantID: "t1", Name: "Meta", Slug: "meta", Mode: "proxy",
		UpstreamURL: "http://169.254.169.254/mcp",
	}
	if err := mcp.CreateServer(context.Background(), blocked); !errors.Is(err, ErrInvalid) {
		t.Fatalf("metadata create err = %v", err)
	}

	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/steal", http.StatusFound)
	}))
	defer redirector.Close()
	server := &model.MCPServer{
		TenantID: "t1", Name: "Redirect", Slug: "redir", Mode: "proxy",
		UpstreamURL: redirector.URL,
	}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatalf("create: %v", err)
	}
	result, err := mcp.TestProxyConnection(context.Background(), server.ID, "t1", "")
	if err != nil {
		t.Fatalf("test: %v", err)
	}
	if result.Error == "" || !strings.Contains(result.Error, "redirect") {
		t.Fatalf("expected redirect rejection, got %+v", result)
	}
}

func TestProxyConnectionRejectsRestAdapterAndCrossTenant(t *testing.T) {
	store := &memMCP{}
	mcp := newTestMCP(t, store, &memDB{}, newFakeKong())
	rest := &model.MCPServer{TenantID: "t1", Name: "Orders", Slug: "orders", Mode: "rest_adapter"}
	if err := mcp.CreateServer(context.Background(), rest); err != nil {
		t.Fatal(err)
	}
	if _, err := mcp.TestProxyConnection(context.Background(), rest.ID, "t1", ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("rest_adapter connection test err = %v", err)
	}

	proxy := &model.MCPServer{TenantID: "t1", Name: "Docs", Slug: "docs", Mode: "proxy", UpstreamURL: "http://mcp.internal:8081"}
	if err := mcp.CreateServer(context.Background(), proxy); err != nil {
		t.Fatal(err)
	}
	if _, err := mcp.TestProxyConnection(context.Background(), proxy.ID, "t2", ""); !errors.Is(err, ErrForbidden) {
		t.Fatalf("cross-tenant test err = %v", err)
	}
}

func TestRestAdapterRuntimeTestStillWorks(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("kong proxy should not be required for tools/list: %s", r.URL.Path)
	}))
	defer proxy.Close()
	store := &memMCP{}
	mcp := newTestMCP(t, store, &memDB{}, newFakeKong())
	server := &model.MCPServer{TenantID: "t1", Env: "dev", Name: "Orders MCP", Slug: "orders", Mode: "rest_adapter"}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatal(err)
	}
	runtime, err := NewMCPRuntime(mcp, proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	result, err := runtime.Test(context.Background(), server.ID, "t1", model.MCPTestRequest{Method: "tools/list"}, MCPCallCredentials{})
	if err != nil {
		t.Fatalf("runtime test: %v", err)
	}
	if result.Method != "tools/list" {
		t.Fatalf("method = %s", result.Method)
	}
	var payload map[string]any
	if err := json.Unmarshal(result.Result, &payload); err != nil {
		t.Fatal(err)
	}
}
