package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func TestExportUsageForbiddenForTenantUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("role", "tenant_user")
		c.Set("tenant_id", "t1")
		c.Set("user_id", "user-1")
		c.Set("active_tenant_id", "t1")
		c.Next()
	})
	router.GET("/usage/export", ExportUsage(service.NewUsageExportService(nil)))
	req := httptest.NewRequest(http.MethodGet, "/usage/export?from=2026-12-01&to=2026-12-07", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
}

func TestPortalRequiresCallerTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("role", "tenant_user")
		c.Set("user_id", "user-1")
		c.Next()
	})
	router.GET("/portal", ListPortal(service.NewAPICatalogService(nil, nil, nil)))
	req := httptest.NewRequest(http.MethodGet, "/portal", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
}
