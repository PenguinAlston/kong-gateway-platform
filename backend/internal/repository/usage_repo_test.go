package repository

import (
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

func TestRollupServices(t *testing.T) {
	rows := []model.UsageBreakdown{
		{ServiceID: "s1", ServiceName: "api", RouteID: "r1", RouteName: "users", RequestCount: 10, ErrorCount: 1, AvgLatencyMs: 100},
		{ServiceID: "s1", ServiceName: "api", RouteID: "r2", RouteName: "orders", RequestCount: 30, ErrorCount: 3, AvgLatencyMs: 50},
		{ServiceID: "s2", ServiceName: "billing", RouteID: "r3", RouteName: "invoices", RequestCount: 5, ErrorCount: 0, AvgLatencyMs: 20},
	}
	services := RollupServices(rows)
	if len(services) != 2 {
		t.Fatalf("services = %+v", services)
	}
	if services[0].ServiceName != "api" || services[0].RequestCount != 40 || services[0].ErrorCount != 4 {
		t.Fatalf("api = %+v", services[0])
	}
	if services[0].AvgLatencyMs != 62 {
		t.Fatalf("latency = %d", services[0].AvgLatencyMs)
	}
}
