package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type memUsageExport struct {
	rest []model.UsageExportRow
	mcp  []model.UsageExportRow
}

func (m memUsageExport) ExportREST(ctx context.Context, tenantID string, allTenants bool, from, to time.Time) ([]model.UsageExportRow, error) {
	return m.rest, nil
}

func (m memUsageExport) ExportMCP(ctx context.Context, tenantID string, allTenants bool, from, to time.Time) ([]model.UsageExportRow, error) {
	return m.mcp, nil
}

func TestUsageExportCSVIncludesMCPAndOmitsSecrets(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	svc := NewUsageExportService(memUsageExport{
		rest: []model.UsageExportRow{{
			Kind: "rest", TenantID: "t1", Date: "2026-12-02", ResourceID: "r1", ResourceName: "orders",
			RequestCount: 10, ErrorCount: 1, TotalLatencyMs: 200,
		}},
		mcp: []model.UsageExportRow{{
			Kind: "mcp", TenantID: "t1", Date: "2026-12-02", ResourceID: "m1", ResourceName: "docs",
			RequestCount: 4, ErrorCount: 0, TotalLatencyMs: 80,
		}},
	})
	doc, err := svc.ExportCSV(context.Background(), "t1", false, from, to)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(doc.Content, "kind,tenant_id,date,resource_id,resource_name,request_count,error_count,total_latency_ms,avg_latency_ms") {
		t.Fatalf("header missing: %s", doc.Content)
	}
	if !strings.Contains(doc.Content, "rest,t1,2026-12-02,r1,orders,10,1,200,20") {
		t.Fatalf("rest row missing: %s", doc.Content)
	}
	if !strings.Contains(doc.Content, "mcp,t1,2026-12-02,m1,docs,4,0,80,20") {
		t.Fatalf("mcp row missing: %s", doc.Content)
	}
	lower := strings.ToLower(doc.Content)
	for _, secret := range []string{"apikey", "authorization", "password", "secret"} {
		if strings.Contains(lower, secret) {
			t.Fatalf("csv leaked %s: %s", secret, doc.Content)
		}
	}
}

func TestUsageExportRejectsInvertedRange(t *testing.T) {
	svc := NewUsageExportService(memUsageExport{})
	_, err := svc.ExportCSV(context.Background(), "t1", false,
		time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
	)
	if err == nil {
		t.Fatal("expected inverted range error")
	}
}
