package handler

import (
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
	router.POST("/mcp/servers/:id/test", middleware.RequireWriter(), TestMCPServer(nil))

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
	router := gin.New()
	router.GET("/mcp/runtime/:server_id", MCPRuntimeGET())
	req := httptest.NewRequest(http.MethodGet, "/mcp/runtime/s1", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d", rec.Code)
	}
}
