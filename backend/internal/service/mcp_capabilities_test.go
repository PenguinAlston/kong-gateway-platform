package service

import (
	"context"
	"errors"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

func TestMCPCapabilitiesRestAdapterAndProxy(t *testing.T) {
	SetMCPSSEEnabled(false)
	t.Cleanup(func() { SetMCPSSEEnabled(false) })
	matrix := MCPCapabilities()
	if matrix.SSEEnabled {
		t.Fatal("default matrix should report sse_enabled=false")
	}
	rest, ok := matrix.Modes[mcpModeRestAdapter]
	if !ok {
		t.Fatal("missing rest_adapter capabilities")
	}
	if rest.StreamableHTTP.Status != mcpCapabilitySupported || !rest.JSONRPCPost.Supported || !rest.Initialize.Supported || !rest.Tools.Supported {
		t.Fatalf("rest_adapter supported flags = %+v", rest)
	}
	if rest.SSE.Supported || rest.SSE.Status != mcpCapabilityUnsupported {
		t.Fatalf("rest_adapter sse = %+v", rest.SSE)
	}
	if !rest.Resources.Supported || !rest.Prompts.Supported {
		t.Fatalf("rest_adapter resources/prompts should be supported: %+v", rest)
	}
	if len(rest.AllowedTransports) != 1 || rest.AllowedTransports[0] != mcpTransportStreamableHTTP {
		t.Fatalf("rest_adapter allowed transports = %v", rest.AllowedTransports)
	}

	proxy, ok := matrix.Modes[mcpModeProxy]
	if !ok {
		t.Fatal("missing proxy capabilities")
	}
	for _, cap := range []MCPCapability{proxy.StreamableHTTP, proxy.SSE, proxy.JSONRPCPost, proxy.Initialize, proxy.Tools, proxy.Resources, proxy.Prompts} {
		if cap.Status != mcpCapabilityDependsOnUpstream || cap.Supported || cap.Probed {
			t.Fatalf("proxy capability should depend on upstream and stay unprobed: %+v", cap)
		}
	}
	if len(proxy.AllowedTransports) != 2 {
		t.Fatalf("proxy allowed transports = %v", proxy.AllowedTransports)
	}
}

func TestValidateMCPTransportRejectAndAllow(t *testing.T) {
	if err := ValidateMCPTransport(mcpModeRestAdapter, mcpTransportStreamableHTTP); err != nil {
		t.Fatalf("rest_adapter streamable_http: %v", err)
	}
	if err := ValidateMCPTransport(mcpModeRestAdapter, ""); err != nil {
		t.Fatalf("empty transport defaults to streamable_http: %v", err)
	}
	err := ValidateMCPTransport(mcpModeRestAdapter, mcpTransportSSE)
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("rest_adapter sse err = %v", err)
	}
	if err := ValidateMCPTransport(mcpModeProxy, mcpTransportStreamableHTTP); err != nil {
		t.Fatalf("proxy streamable_http: %v", err)
	}
	if err := ValidateMCPTransport(mcpModeProxy, mcpTransportSSE); err != nil {
		t.Fatalf("proxy sse should be allowed as an upstream hint: %v", err)
	}
	if err := ValidateMCPTransport(mcpModeProxy, "websocket"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown transport err = %v", err)
	}
}

func TestCreateMCPServerRejectsRestAdapterSSE(t *testing.T) {
	store := &memMCP{}
	mcp := newTestMCP(t, store, &memDB{}, newFakeKong())
	err := mcp.CreateServer(context.Background(), &model.MCPServer{
		TenantID: "t1", Name: "Orders", Slug: "orders", Mode: "rest_adapter", Transport: "sse",
	})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("create rest_adapter sse err = %v", err)
	}
	list, listErr := store.ListServers(context.Background(), "t1", "")
	if listErr != nil {
		t.Fatal(listErr)
	}
	if len(list) != 0 {
		t.Fatalf("rejected server was stored: %+v", list)
	}
}

func TestCreateMCPServerAllowsSupportedTransports(t *testing.T) {
	store := &memMCP{}
	mcp := newTestMCP(t, store, &memDB{}, newFakeKong())
	rest := &model.MCPServer{TenantID: "t1", Name: "Orders", Slug: "orders", Mode: "rest_adapter"}
	if err := mcp.CreateServer(context.Background(), rest); err != nil {
		t.Fatalf("rest_adapter default transport: %v", err)
	}
	if rest.Transport != mcpTransportStreamableHTTP {
		t.Fatalf("default transport = %s", rest.Transport)
	}

	proxySSE := &model.MCPServer{
		TenantID: "t1", Name: "Proxy SSE", Slug: "proxy-sse", Mode: "proxy",
		Transport: "sse", UpstreamURL: "http://mcp.internal:8081",
	}
	if err := mcp.CreateServer(context.Background(), proxySSE); err != nil {
		t.Fatalf("proxy sse: %v", err)
	}

	update := *rest
	update.Transport = "sse"
	if err := mcp.UpdateServer(context.Background(), &update, "t1"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("update rest_adapter sse err = %v", err)
	}
}

func TestMCPCapabilitiesWhenSSEEnabled(t *testing.T) {
	SetMCPSSEEnabled(true)
	t.Cleanup(func() { SetMCPSSEEnabled(false) })
	matrix := MCPCapabilities()
	if !matrix.SSEEnabled {
		t.Fatal("expected sse_enabled")
	}
	rest := matrix.Modes[mcpModeRestAdapter]
	if !rest.SSE.Supported || rest.SSE.Status != mcpCapabilitySupported {
		t.Fatalf("rest_adapter sse = %+v", rest.SSE)
	}
	if len(rest.AllowedTransports) != 2 {
		t.Fatalf("rest_adapter allowed transports = %v", rest.AllowedTransports)
	}
	if err := ValidateMCPTransport(mcpModeRestAdapter, mcpTransportSSE); err != nil {
		t.Fatalf("enabled rest_adapter sse: %v", err)
	}
}

func TestCreateMCPServerAllowsRestAdapterSSEWhenEnabled(t *testing.T) {
	SetMCPSSEEnabled(true)
	t.Cleanup(func() { SetMCPSSEEnabled(false) })
	store := &memMCP{}
	mcp := newTestMCP(t, store, &memDB{}, newFakeKong())
	server := &model.MCPServer{TenantID: "t1", Name: "Orders", Slug: "orders", Mode: "rest_adapter", Transport: "sse"}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatalf("create rest_adapter sse: %v", err)
	}
	if server.Transport != mcpTransportSSE {
		t.Fatalf("transport = %s", server.Transport)
	}
}

func TestMCPKongRouteAllowsGETPOSTDELETE(t *testing.T) {
	store := &memMCP{}
	fake := newFakeKong()
	mcp := newTestMCP(t, store, &memDB{}, fake)
	server := &model.MCPServer{TenantID: "t1", Name: "Orders", Slug: "orders", Mode: "rest_adapter"}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatalf("create: %v", err)
	}
	if server.KongRouteID == "" {
		t.Fatal("missing kong route")
	}
	route, ok := fake.routes[server.KongRouteID]
	if !ok {
		t.Fatal("kong route not stored")
	}
	got := map[string]bool{}
	for _, method := range route.Methods {
		got[method] = true
	}
	for _, method := range []string{"GET", "POST", "DELETE"} {
		if !got[method] {
			t.Fatalf("route methods = %v", route.Methods)
		}
	}
}
