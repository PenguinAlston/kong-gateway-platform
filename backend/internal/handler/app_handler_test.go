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

func TestAppAndSubscriptionWritesForbiddenForTenantUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	apps := service.NewAppService(nil, nil, nil)
	subs := service.NewSubscriptionService(nil, nil, nil, nil, nil, nil, nil)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("role", "tenant_user")
		c.Set("tenant_id", "t1")
		c.Set("user_id", "user-1")
		c.Set("active_tenant_id", "t1")
		c.Next()
	})
	router.POST("/apps", middleware.RequireWriter(), CreateApp(apps))
	router.PUT("/apps/:id", middleware.RequireWriter(), UpdateApp(apps))
	router.DELETE("/apps/:id", middleware.RequireWriter(), DeleteApp(apps))
	router.POST("/subscriptions", middleware.RequireWriter(), CreateSubscription(subs))
	router.DELETE("/subscriptions/:id", middleware.RequireWriter(), DeleteSubscription(subs))

	cases := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/apps", `{"name":"mobile"}`},
		{http.MethodPut, "/apps/a1", `{"name":"mobile"}`},
		{http.MethodDelete, "/apps/a1", ""},
		{http.MethodPost, "/subscriptions", `{"app_id":"a1","catalog_id":"api-1"}`},
		{http.MethodDelete, "/subscriptions/s1", ""},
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
