package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/middleware"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func TestMCPWritesForbiddenForTenantUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mcp, err := service.NewMCPService(nil, nil, nil, nil, "http://backend:8080", "http://localhost:8000", "secret")
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("role", "tenant_user")
		c.Set("tenant_id", "t1")
		c.Set("user_id", "user-1")
		c.Set("active_tenant_id", "t1")
		c.Next()
	})
	router.POST("/mcp/servers", middleware.RequireWriter(), CreateMCPServer(mcp))
	router.POST("/mcp/servers/:id/test", middleware.RequireWriter(), TestMCPServer(mcp, nil))

	req := httptest.NewRequest(http.MethodPost, "/mcp/servers", strings.NewReader(`{"name":"docs","mode":"proxy","upstream_url":"http://mcp.internal"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("create status = %d body %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodPost, "/mcp/servers/s1/test", strings.NewReader(`{"method":"tools/list"}`))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("test status = %d body %s", rec.Code, rec.Body.String())
	}
}

func TestMCPRuntimeRequiresSecret(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/mcp/runtime/:server_id", MCPRuntimePOST(nil, "runtime-secret"))
	req := httptest.NewRequest(http.MethodPost, "/mcp/runtime/s1", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
}

func TestMCPRuntimeGETReturns405(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.SetMCPSSEEnabled(false)
	t.Cleanup(func() { service.SetMCPSSEEnabled(false) })
	router := gin.New()
	router.GET("/mcp/runtime/:server_id", MCPRuntimeGET(nil, "runtime-secret"))
	req := httptest.NewRequest(http.MethodGet, "/mcp/runtime/s1", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestMCPRuntimeDELETEReturns405WhenDisabled(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.SetMCPSSEEnabled(false)
	t.Cleanup(func() { service.SetMCPSSEEnabled(false) })
	router := gin.New()
	router.DELETE("/mcp/runtime/:server_id", MCPRuntimeDELETE(nil, "runtime-secret"))
	req := httptest.NewRequest(http.MethodDelete, "/mcp/runtime/s1", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
}

func TestMCPRuntimeGETRequiresSecretWhenEnabled(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.SetMCPSSEEnabled(true)
	t.Cleanup(func() { service.SetMCPSSEEnabled(false) })
	router := gin.New()
	router.GET("/mcp/runtime/:server_id", MCPRuntimeGET(nil, "runtime-secret"))
	req := httptest.NewRequest(http.MethodGet, "/mcp/runtime/s1", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
}

func TestMCPRuntimeDELETERequiresSecretWhenEnabled(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.SetMCPSSEEnabled(true)
	t.Cleanup(func() { service.SetMCPSSEEnabled(false) })
	router := gin.New()
	router.DELETE("/mcp/runtime/:server_id", MCPRuntimeDELETE(nil, "runtime-secret"))
	req := httptest.NewRequest(http.MethodDelete, "/mcp/runtime/s1", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
}

func TestMCPCapabilitiesEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("role", "tenant_user")
		c.Set("tenant_id", "t1")
		c.Set("user_id", "user-1")
		c.Set("active_tenant_id", "t1")
		c.Next()
	})
	router.GET("/mcp/capabilities", GetMCPCapabilities())
	req := httptest.NewRequest(http.MethodGet, "/mcp/capabilities", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
	var matrix service.MCPCapabilityMatrix
	if err := json.Unmarshal(rec.Body.Bytes(), &matrix); err != nil {
		t.Fatal(err)
	}
	if matrix.SSEEnabled {
		t.Fatal("default capability matrix should keep sse disabled")
	}
	rest := matrix.Modes["rest_adapter"]
	if rest.SSE.Supported {
		t.Fatalf("rest_adapter sse should stay unsupported: %+v", rest)
	}
	if !rest.StreamableHTTP.Supported || !rest.JSONRPCPost.Supported || !rest.Initialize.Supported || !rest.Tools.Supported || !rest.Resources.Supported || !rest.Prompts.Supported {
		t.Fatalf("rest_adapter supported flags = %+v", rest)
	}
	proxy := matrix.Modes["proxy"]
	if proxy.SSE.Status != "depends_on_upstream" || proxy.SSE.Probed {
		t.Fatalf("proxy sse = %+v", proxy.SSE)
	}
}

func TestCreateMCPServerRejectsRestAdapterSSE(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mcp, err := service.NewMCPService(nil, nil, nil, nil, "http://backend:8080", "http://localhost:8000", "secret")
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("role", "tenant_admin")
		c.Set("tenant_id", "t1")
		c.Set("user_id", "user-1")
		c.Set("active_tenant_id", "t1")
		c.Next()
	})
	router.POST("/mcp/servers", CreateMCPServer(mcp))
	req := httptest.NewRequest(http.MethodPost, "/mcp/servers", strings.NewReader(`{"name":"orders","mode":"rest_adapter","transport":"sse"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "sse") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func TestMCPCapabilitiesEndpointWhenSSEEnabled(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.SetMCPSSEEnabled(true)
	t.Cleanup(func() { service.SetMCPSSEEnabled(false) })
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("role", "tenant_user")
		c.Set("tenant_id", "t1")
		c.Set("user_id", "user-1")
		c.Set("active_tenant_id", "t1")
		c.Next()
	})
	router.GET("/mcp/capabilities", GetMCPCapabilities())
	req := httptest.NewRequest(http.MethodGet, "/mcp/capabilities", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
	var matrix service.MCPCapabilityMatrix
	if err := json.Unmarshal(rec.Body.Bytes(), &matrix); err != nil {
		t.Fatal(err)
	}
	if !matrix.SSEEnabled {
		t.Fatal("expected sse_enabled")
	}
	rest := matrix.Modes["rest_adapter"]
	if !rest.SSE.Supported {
		t.Fatalf("rest_adapter sse should be supported when enabled: %+v", rest.SSE)
	}
	found := false
	for _, transport := range rest.AllowedTransports {
		if transport == "sse" {
			found = true
		}
	}
	if !found {
		t.Fatalf("allowed transports = %v", rest.AllowedTransports)
	}
}
