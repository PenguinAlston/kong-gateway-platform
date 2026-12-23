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

func TestMCPConsumerWritesForbiddenForTenantUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := service.NewMCPConsumerService(nil, nil, nil, nil, nil, "hash")
	creds := service.NewCredentialService(nil, nil, nil, "hash")
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("role", "tenant_user")
		c.Set("tenant_id", "t1")
		c.Set("user_id", "user-1")
		c.Set("active_tenant_id", "t1")
		c.Next()
	})
	router.POST("/mcp/consumers", middleware.RequireWriter(), CreateMCPConsumer(svc))
	router.PUT("/mcp/consumers/:id", middleware.RequireWriter(), UpdateMCPConsumer(svc))
	router.DELETE("/mcp/consumers/:id", middleware.RequireWriter(), DeleteMCPConsumer(svc))
	router.POST("/mcp/consumers/:id/credentials", middleware.RequireWriter(), IssueMCPConsumerCredential(svc, creds))
	router.PUT("/mcp/consumers/:id/grants", middleware.RequireWriter(), ReplaceMCPConsumerGrants(svc))
	router.PUT("/mcp/servers/:id/tool-auth", middleware.RequireWriter(), UpdateMCPToolAuth(svc))

	cases := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/mcp/consumers", `{"name":"cursor"}`},
		{http.MethodPut, "/mcp/consumers/c1", `{"name":"cursor"}`},
		{http.MethodDelete, "/mcp/consumers/c1", ""},
		{http.MethodPost, "/mcp/consumers/c1/credentials", `{"name":"cursor-key"}`},
		{http.MethodPut, "/mcp/consumers/c1/grants", `{"server_id":"s1","tool_ids":["t1"]}`},
		{http.MethodPut, "/mcp/servers/s1/tool-auth", `{"mode":"deny"}`},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s status = %d body %s", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
}
