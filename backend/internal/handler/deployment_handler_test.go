package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func TestDeploymentListRequiresTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("role", "tenant_admin")
		c.Set("user_id", "user-1")
		c.Next()
	})
	router.GET("/deployments", ListDeployments(service.NewConfigService(nil, nil)))

	req := httptest.NewRequest(http.MethodGet, "/deployments", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
}
