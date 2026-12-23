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
