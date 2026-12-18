package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func TestCreateServiceRequiresTenantForTenantUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	gateway := service.NewGatewayService(nil, nil, nil, nil, nil)
	router := gin.New()
	router.POST("/services", func(c *gin.Context) {
		c.Set("role", "tenant_user")
		c.Set("tenant_id", "")
		c.Set("user_id", "user-1")
		c.Next()
	}, CreateService(gateway))

	req := httptest.NewRequest(http.MethodPost, "/services", strings.NewReader(`{"name":"api","host":"example.com"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
}
