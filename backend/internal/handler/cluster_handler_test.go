package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/middleware"
)

func TestClusterRoutesForbiddenForTenantRoles(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("role", c.GetHeader("X-Role"))
		c.Set("tenant_id", "t1")
		c.Set("user_id", "user-1")
		c.Set("active_tenant_id", "t1")
		c.Next()
	})
	router.GET("/clusters", middleware.RequireRole("platform_admin"), ListClusters(nil))
	router.PUT("/clusters/:id", middleware.RequireRole("platform_admin"), UpdateCluster(nil))
	router.GET("/clusters/:id/health", middleware.RequireRole("platform_admin"), GetClusterHealth(nil))

	for _, role := range []string{"tenant_user", "tenant_admin"} {
		req := httptest.NewRequest(http.MethodGet, "/clusters", nil)
		req.Header.Set("X-Role", role)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s list status = %d body %s", role, rec.Code, rec.Body.String())
		}

		req = httptest.NewRequest(http.MethodPut, "/clusters/c1", strings.NewReader(`{"admin_url":"http://kong:8001"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Role", role)
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s update status = %d body %s", role, rec.Code, rec.Body.String())
		}

		req = httptest.NewRequest(http.MethodGet, "/clusters/c1/health", nil)
		req.Header.Set("X-Role", role)
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s health status = %d body %s", role, rec.Code, rec.Body.String())
		}
	}
}
