package service

import (
	"context"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

func TestEnableLoadBalancePushesUpstreamAndRewritesServiceHost(t *testing.T) {
	catalog := &memDB{}
	fake := newFakeKong()
	mcp := newTestMCP(t, &memMCP{}, catalog, fake)
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, mcp.kong)
	gw.SetUpstreams(catalog)

	svc := &model.Service{TenantID: "t1", Name: "api", Host: "backend.internal", Protocol: "http", Port: 8080, Path: "/", Environment: "dev"}
	if err := gw.CreateService(context.Background(), svc); err != nil {
		t.Fatal(err)
	}
	upstream, err := gw.EnableServiceLoadBalance(context.Background(), svc.ID, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if upstream.KongID == "" {
		t.Fatal("expected upstream kong id")
	}
	got, err := catalog.GetByID(context.Background(), svc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.UpstreamID != upstream.ID {
		t.Fatalf("service upstream = %s", got.UpstreamID)
	}
	fake.mu.Lock()
	live := fake.services[got.KongID]
	fake.mu.Unlock()
	wantHost := KongObjectName("t1", "dev", upstream.Name)
	if live.Host != wantHost {
		t.Fatalf("kong host = %s, want %s", live.Host, wantHost)
	}
	targets, err := gw.ListGatewayTargets(context.Background(), upstream.ID, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 1 || targets[0].Target != "backend.internal:8080" || targets[0].KongID == "" {
		t.Fatalf("targets = %+v", targets)
	}
}

func TestProdUpstreamSaveDoesNotCallKong(t *testing.T) {
	catalog := &memDB{}
	fake := newFakeKong()
	mcp := newTestMCP(t, &memMCP{}, catalog, fake)
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, mcp.kong)
	gw.SetUpstreams(catalog)

	item := &model.GatewayUpstream{TenantID: "t1", Name: "orders", Environment: "prod"}
	if err := gw.CreateGatewayUpstream(context.Background(), item); err != nil {
		t.Fatal(err)
	}
	if item.KongID != "" {
		t.Fatalf("prod save wrote kong id %s", item.KongID)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.upstreams) != 0 {
		t.Fatalf("kong upstreams = %+v", fake.upstreams)
	}
}

func TestGatewayUpstreamRejectsOtherTenant(t *testing.T) {
	catalog := &memDB{}
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, nil)
	gw.SetUpstreams(catalog)
	item := &model.GatewayUpstream{TenantID: "t1", Name: "orders", Environment: "prod"}
	if err := gw.CreateGatewayUpstream(context.Background(), item); err != nil {
		t.Fatal(err)
	}
	if _, err := gw.GetGatewayUpstream(context.Background(), item.ID, "t2"); err != ErrForbidden {
		t.Fatalf("err = %v", err)
	}
}

func TestSnapshotIncludesGatewayUpstreams(t *testing.T) {
	catalog := &memDB{}
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, nil)
	gw.SetUpstreams(catalog)
	item := &model.GatewayUpstream{TenantID: "t1", Name: "orders", Environment: "prod"}
	if err := gw.CreateGatewayUpstream(context.Background(), item); err != nil {
		t.Fatal(err)
	}
	snap, err := gw.Snapshot(context.Background(), "t1", "prod")
	if err != nil {
		t.Fatal(err)
	}
	if !model.SnapshotManagesGatewayUpstreams(snap) || len(snap.GatewayUpstreams) != 1 {
		t.Fatalf("snapshot = %+v", snap)
	}
}

func TestActiveHealthCheckPushesKongIntervals(t *testing.T) {
	catalog := &memDB{}
	fake := newFakeKong()
	mcp := newTestMCP(t, &memMCP{}, catalog, fake)
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, mcp.kong)
	gw.SetUpstreams(catalog)

	item := &model.GatewayUpstream{
		TenantID: "t1", Name: "orders", Environment: "dev",
		HealthCheck: model.GatewayHealthCheck{ActiveEnabled: true, ActiveType: "http", ActiveHTTPPath: "/health"},
	}
	if err := gw.CreateGatewayUpstream(context.Background(), item); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	live := fake.upstreams[item.KongID]
	fake.mu.Unlock()
	if live.Healthchecks == nil || live.Healthchecks.Active == nil {
		t.Fatal("expected kong healthchecks")
	}
	if live.Healthchecks.Active.Healthy.Interval <= 0 || live.Healthchecks.Active.HTTPPath != "/health" {
		t.Fatalf("healthchecks = %+v", live.Healthchecks.Active)
	}
}

func TestDisabledTargetPushesZeroWeight(t *testing.T) {
	catalog := &memDB{}
	fake := newFakeKong()
	mcp := newTestMCP(t, &memMCP{}, catalog, fake)
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, mcp.kong)
	gw.SetUpstreams(catalog)

	upstream := &model.GatewayUpstream{TenantID: "t1", Name: "orders", Environment: "dev"}
	if err := gw.CreateGatewayUpstream(context.Background(), upstream); err != nil {
		t.Fatal(err)
	}
	target := &model.GatewayTarget{UpstreamID: upstream.ID, Target: "10.0.0.11:8080", Weight: 70, Status: "disabled"}
	if err := gw.CreateGatewayTarget(context.Background(), target, "t1"); err != nil {
		t.Fatal(err)
	}
	if target.Enabled {
		t.Fatal("disabled target stayed enabled")
	}
	fake.mu.Lock()
	live := fake.targets[target.KongID]
	fake.mu.Unlock()
	if live.Weight != 0 {
		t.Fatalf("kong weight = %d, want 0", live.Weight)
	}
}

func TestUnsupportedAlgorithmRejected(t *testing.T) {
	catalog := &memDB{}
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, nil)
	gw.SetUpstreams(catalog)
	item := &model.GatewayUpstream{TenantID: "t1", Name: "orders", Environment: "prod", Algorithm: "sticky-sessions"}
	if err := gw.CreateGatewayUpstream(context.Background(), item); err == nil {
		t.Fatal("expected sticky-sessions to be rejected")
	}
}

func TestServiceTimeoutsPushToKong(t *testing.T) {
	catalog := &memDB{}
	fake := newFakeKong()
	mcp := newTestMCP(t, &memMCP{}, catalog, fake)
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, mcp.kong)
	gw.SetUpstreams(catalog)

	svc := &model.Service{
		TenantID: "t1", Name: "api", Host: "backend.internal", Protocol: "http", Port: 8080, Path: "/", Environment: "dev",
		ConnectTimeout: 2000, WriteTimeout: 5000, ReadTimeout: 5000, Retries: 2,
	}
	if err := gw.CreateService(context.Background(), svc); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	live := fake.services[svc.KongID]
	fake.mu.Unlock()
	if live.ConnectTimeout != 2000 || live.ReadTimeout != 5000 || live.Retries != 2 {
		t.Fatalf("kong service = %+v", live)
	}
}

func TestObservedHealthUsesKongStatus(t *testing.T) {
	catalog := &memDB{}
	fake := newFakeKong()
	mcp := newTestMCP(t, &memMCP{}, catalog, fake)
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, mcp.kong)
	gw.SetUpstreams(catalog)

	upstream := &model.GatewayUpstream{
		TenantID: "t1", Name: "orders", Environment: "dev",
		HealthCheck: model.GatewayHealthCheck{ActiveEnabled: true},
	}
	if err := gw.CreateGatewayUpstream(context.Background(), upstream); err != nil {
		t.Fatal(err)
	}
	target := &model.GatewayTarget{UpstreamID: upstream.ID, Target: "10.0.0.11:8080", Weight: 70}
	if err := gw.CreateGatewayTarget(context.Background(), target, "t1"); err != nil {
		t.Fatal(err)
	}
	health, err := gw.GetGatewayUpstreamHealth(context.Background(), upstream.ID, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if !health.Observed || len(health.Targets) != 1 || health.Targets[0].HealthStatus != "healthy" {
		t.Fatalf("health = %+v", health)
	}
	if health.Targets[0].ManagementStatus != "enabled" {
		t.Fatalf("management status = %s", health.Targets[0].ManagementStatus)
	}
}

func TestProdHealthCheckSaveDoesNotCallKong(t *testing.T) {
	catalog := &memDB{}
	fake := newFakeKong()
	mcp := newTestMCP(t, &memMCP{}, catalog, fake)
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, mcp.kong)
	gw.SetUpstreams(catalog)

	item := &model.GatewayUpstream{TenantID: "t1", Name: "orders", Environment: "prod"}
	if err := gw.CreateGatewayUpstream(context.Background(), item); err != nil {
		t.Fatal(err)
	}
	if _, err := gw.UpdateGatewayHealthCheck(context.Background(), item.ID, model.GatewayHealthCheck{ActiveEnabled: true}, "t1"); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.upstreams) != 0 {
		t.Fatalf("prod health check wrote kong: %+v", fake.upstreams)
	}
}
