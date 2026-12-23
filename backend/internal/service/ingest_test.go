package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

type memRoutes struct {
	byKong map[string]model.Route
}

func (m memRoutes) GetByKongID(ctx context.Context, kongID string) (*model.Route, error) {
	route, ok := m.byKong[kongID]
	if !ok {
		return nil, repository.ErrNotFound
	}
	copy := route
	return &copy, nil
}

type memMCPRoutes struct {
	byKong map[string]model.MCPServer
}

func (m memMCPRoutes) GetServerByKongRouteID(ctx context.Context, kongRouteID string) (*model.MCPServer, error) {
	server, ok := m.byKong[kongRouteID]
	if !ok {
		return nil, repository.ErrNotFound
	}
	copy := server
	return &copy, nil
}

type memUsage struct {
	rest []string
	mcp  []string
}

func (m *memUsage) Increment(ctx context.Context, tenantID, routeID string, failed bool, latencyMs int64) error {
	m.rest = append(m.rest, tenantID+":"+routeID)
	return nil
}

func (m *memUsage) IncrementMCP(ctx context.Context, tenantID, serverID string, failed bool, latencyMs int64) error {
	m.mcp = append(m.mcp, tenantID+":"+serverID)
	return nil
}

type memLogs struct {
	items []model.RequestLog
}

func (m *memLogs) Insert(ctx context.Context, entry *model.RequestLog) error {
	m.items = append(m.items, *entry)
	return nil
}

func (m *memLogs) Page(ctx context.Context, filter model.RequestLogFilter) ([]model.RequestLog, int, error) {
	out := make([]model.RequestLog, 0)
	for _, item := range m.items {
		if !filter.AllTenants && item.TenantID != filter.TenantID {
			continue
		}
		if filter.Kind != "" && item.Kind != filter.Kind {
			continue
		}
		if filter.Status != nil && item.Status != *filter.Status {
			continue
		}
		if filter.RequestID != "" && item.RequestID != filter.RequestID {
			continue
		}
		out = append(out, item)
	}
	return out, len(out), nil
}

func (m *memLogs) PurgeExpired(ctx context.Context) (int64, error) { return 0, nil }

func TestIngestAttributesMCPSeparatelyFromREST(t *testing.T) {
	usage := &memUsage{}
	logs := &memLogs{}
	svc := NewIngestService(
		memRoutes{byKong: map[string]model.Route{
			"kong-rest": {ID: "route-1", TenantID: "t1", Name: "orders"},
		}},
		memMCPRoutes{byKong: map[string]model.MCPServer{
			"kong-mcp": {ID: "mcp-1", TenantID: "t1", Name: "Docs"},
		}},
		usage, usage, nil, logs,
	)
	restEvent := KongLogEvent{}
	restEvent.Route.ID = "kong-rest"
	restEvent.Response.Status = 200
	restEvent.Request.Method = "GET"
	restEvent.Request.URI = "/orders"
	if err := svc.Ingest(context.Background(), restEvent); err != nil {
		t.Fatal(err)
	}
	mcpEvent := KongLogEvent{}
	mcpEvent.Route.ID = "kong-mcp"
	mcpEvent.Response.Status = 200
	mcpEvent.Request.Method = "POST"
	mcpEvent.Request.URI = "/mcp/t1/docs"
	mcpEvent.Request.Headers = json.RawMessage(`{"apikey":"live-secret","content-type":"application/json","X-Request-ID":"mcp-trace-1"}`)
	if err := svc.Ingest(context.Background(), mcpEvent); err != nil {
		t.Fatal(err)
	}
	if len(usage.rest) != 1 || usage.rest[0] != "t1:route-1" {
		t.Fatalf("rest usage = %v", usage.rest)
	}
	if len(usage.mcp) != 1 || usage.mcp[0] != "t1:mcp-1" {
		t.Fatalf("mcp usage = %v", usage.mcp)
	}
	if len(logs.items) != 2 || logs.items[0].Kind != "api" || logs.items[1].Kind != "mcp" {
		t.Fatalf("logs = %+v", logs.items)
	}
	if logs.items[1].RequestHeaders["apikey"] != redactedHeaderValue {
		t.Fatalf("mcp headers = %+v", logs.items[1].RequestHeaders)
	}
	if logs.items[1].RequestHeaders["content-type"] != "application/json" {
		t.Fatalf("kept header missing: %+v", logs.items[1].RequestHeaders)
	}
	if logs.items[1].RequestID != "mcp-trace-1" {
		t.Fatalf("mcp request id = %q", logs.items[1].RequestID)
	}
}

func TestIngestIgnoresUnknownAndOtherTenantLookup(t *testing.T) {
	usage := &memUsage{}
	svc := NewIngestService(
		memRoutes{byKong: map[string]model.Route{}},
		memMCPRoutes{byKong: map[string]model.MCPServer{
			"kong-mcp": {ID: "mcp-2", TenantID: "t2", Name: "Other"},
		}},
		usage, usage, nil, &memLogs{},
	)
	event := KongLogEvent{}
	event.Route.ID = "missing"
	if err := svc.Ingest(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	if len(usage.rest) != 0 || len(usage.mcp) != 0 {
		t.Fatalf("unknown route recorded usage rest=%v mcp=%v", usage.rest, usage.mcp)
	}
	event.Route.ID = "kong-mcp"
	if err := svc.Ingest(context.Background(), event); err != nil {
		t.Fatal(err)
	}
	if len(usage.mcp) != 1 || usage.mcp[0] != "t2:mcp-2" {
		t.Fatalf("mcp tenant attribution = %v", usage.mcp)
	}
}

func TestRedactHeadersRemovesSecrets(t *testing.T) {
	got := RedactHeaders(map[string]string{
		"Authorization":        "Bearer abc",
		"apikey":               "k-123",
		"X-MCP-Runtime-Secret": "runtime",
		"Cookie":               "sid=1",
		"X-Request-ID":         "req-1",
		"Content-Type":         "application/json",
	})
	for _, name := range []string{"Authorization", "apikey", "X-MCP-Runtime-Secret", "Cookie"} {
		if got[name] != redactedHeaderValue {
			t.Fatalf("%s = %q", name, got[name])
		}
	}
	if got["X-Request-ID"] != "req-1" || got["Content-Type"] != "application/json" {
		t.Fatalf("safe headers = %+v", got)
	}
}

func TestRequestLogPageStatesRetention(t *testing.T) {
	logs := &memLogs{items: []model.RequestLog{
		{TenantID: "t1", Kind: "api", Status: 200},
		{TenantID: "t2", Kind: "mcp", Status: 500},
	}}
	svc := NewRequestLogService(logs)
	page, err := svc.Page(context.Background(), model.RequestLogFilter{TenantID: "t1", Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if page.RetentionDays != 7 || page.Retention != "7 days" {
		t.Fatalf("retention = %d %s", page.RetentionDays, page.Retention)
	}
	if page.Total != 1 || page.Items[0].TenantID != "t1" {
		t.Fatalf("page = %+v", page)
	}
}

func TestRequestLogPageFiltersRequestID(t *testing.T) {
	logs := &memLogs{items: []model.RequestLog{
		{TenantID: "t1", Kind: "api", Status: 200, RequestID: "trace-a"},
		{TenantID: "t1", Kind: "mcp", Status: 200, RequestID: "trace-b"},
	}}
	svc := NewRequestLogService(logs)
	page, err := svc.Page(context.Background(), model.RequestLogFilter{TenantID: "t1", RequestID: "trace-b", Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || page.Items[0].RequestID != "trace-b" {
		t.Fatalf("page = %+v", page)
	}
	if _, err := svc.Page(context.Background(), model.RequestLogFilter{TenantID: "t1", RequestID: "bad id"}); err == nil {
		t.Fatal("expected invalid request_id to fail")
	}
}
