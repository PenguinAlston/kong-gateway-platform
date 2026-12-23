package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func TestIngestUsageRejectsMissingToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.POST("/internal/usage", IngestUsage("secret-token", service.NewIngestService(nil, nil, nil, nil, nil, nil)))
	req := httptest.NewRequest(http.MethodPost, "/internal/usage", strings.NewReader(`{"route":{"id":"r1"}}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
}

func TestDecodeKongLogEventsAcceptsObjectAndArray(t *testing.T) {
	objectEvents, err := decodeKongLogEvents([]byte(`{"route":{"id":"kong-1"},"response":{"status":200}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(objectEvents) != 1 || objectEvents[0].Route.ID != "kong-1" {
		t.Fatalf("object events = %+v", objectEvents)
	}
	arrayEvents, err := decodeKongLogEvents([]byte(`[{"route":{"id":"kong-2"}},{"route":{"id":"kong-3"}}]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(arrayEvents) != 2 || arrayEvents[1].Route.ID != "kong-3" {
		t.Fatalf("array events = %+v", arrayEvents)
	}
}

func TestListRequestLogsRejectsInvalidStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("role", "tenant_admin")
		c.Set("tenant_id", "t1")
		c.Set("user_id", "user-1")
		c.Set("active_tenant_id", "t1")
		c.Next()
	})
	router.GET("/request-logs", ListRequestLogs(service.NewRequestLogService(nil)))
	req := httptest.NewRequest(http.MethodGet, "/request-logs?status=nope", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["code"] != "invalid" {
		t.Fatalf("body = %v", body)
	}
}

func TestListRequestLogsRejectsInvalidRequestID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("role", "tenant_admin")
		c.Set("tenant_id", "t1")
		c.Set("user_id", "user-1")
		c.Set("active_tenant_id", "t1")
		c.Next()
	})
	router.GET("/request-logs", ListRequestLogs(service.NewRequestLogService(&rejectingLogs{})))
	req := httptest.NewRequest(http.MethodGet, "/request-logs?request_id=bad%20id", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
}

type rejectingLogs struct{}

func (rejectingLogs) Insert(ctx context.Context, entry *model.RequestLog) error { return nil }
func (rejectingLogs) Page(ctx context.Context, filter model.RequestLogFilter) ([]model.RequestLog, int, error) {
	return nil, 0, nil
}
func (rejectingLogs) PurgeExpired(ctx context.Context) (int64, error) { return 0, nil }
