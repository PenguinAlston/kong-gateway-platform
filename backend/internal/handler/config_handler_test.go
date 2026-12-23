package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func TestValidateConfigRequiresTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("role", "tenant_admin")
		c.Set("user_id", "user-1")
		c.Next()
	})
	router.POST("/config/validate", ValidateConfig(service.NewConfigService(nil, nil)))

	req := httptest.NewRequest(http.MethodPost, "/config/validate", strings.NewReader(`{"environment":"dev"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
}

func TestDeployConfigRequiresTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("role", "tenant_admin")
		c.Set("user_id", "user-1")
		c.Next()
	})
	router.POST("/config/deploy", DeployConfig(service.NewConfigService(nil, nil)))

	req := httptest.NewRequest(http.MethodPost, "/config/deploy", strings.NewReader(`{"environment":"prod"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
}

func TestRollbackConfigRequiresTarget(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("role", "tenant_admin")
		c.Set("user_id", "user-1")
		c.Set("tenant_id", "t1")
		c.Next()
	})
	router.POST("/config/rollback", RollbackConfig(service.NewConfigService(nil, nil)))

	req := httptest.NewRequest(http.MethodPost, "/config/rollback", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
}

func TestDetectDriftRequiresTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("role", "tenant_admin")
		c.Set("user_id", "user-1")
		c.Next()
	})
	router.GET("/config/drift", DetectDrift(service.NewConfigService(nil, nil)))

	req := httptest.NewRequest(http.MethodGet, "/config/drift?environment=prod", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
}

func TestReconcileConfigRequiresTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("role", "tenant_admin")
		c.Set("user_id", "user-1")
		c.Next()
	})
	router.POST("/config/reconcile", ReconcileConfig(service.NewConfigService(nil, nil)))

	req := httptest.NewRequest(http.MethodPost, "/config/reconcile", strings.NewReader(`{"environment":"prod"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
}

func TestDiffConfigRequiresTenantWithoutRevision(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("role", "tenant_user")
		c.Set("user_id", "user-1")
		c.Next()
	})
	router.POST("/config/diff", DiffConfig(service.NewConfigService(nil, nil)))

	req := httptest.NewRequest(http.MethodPost, "/config/diff", strings.NewReader(`{"environment":"dev"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
}
