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

func TestAPICatalogWritesForbiddenForTenantUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	catalog := service.NewAPICatalogService(nil, nil, nil)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("role", "tenant_user")
		c.Set("tenant_id", "t1")
		c.Set("user_id", "user-1")
		c.Set("active_tenant_id", "t1")
		c.Next()
	})
	router.POST("/apis", middleware.RequireWriter(), CreateAPICatalog(catalog))
	router.PUT("/apis/:id", middleware.RequireWriter(), UpdateAPICatalog(catalog))
	router.DELETE("/apis/:id", middleware.RequireWriter(), DeleteAPICatalog(catalog))
	router.POST("/apis/:id/mappings", middleware.RequireWriter(), CreateAPIMapping(catalog))
	router.PUT("/apis/:id/definitions/:definition_id/openapi", middleware.RequireWriter(), PutAPIOpenAPI(catalog))

	cases := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/apis", `{"name":"pets"}`},
		{http.MethodPut, "/apis/a1", `{"name":"pets"}`},
		{http.MethodDelete, "/apis/a1", ""},
		{http.MethodPost, "/apis/a1/mappings", `{"service_id":"s1"}`},
		{http.MethodPut, "/apis/a1/definitions/d1/openapi", `{"document":"{}"}`},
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
