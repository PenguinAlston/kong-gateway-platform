package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

func TestLiveSyncPolicy(t *testing.T) {
	if !LiveSync("dev") || !LiveSync("staging") || LiveSync("prod") {
		t.Fatalf("live sync policy = dev:%v staging:%v prod:%v", LiveSync("dev"), LiveSync("staging"), LiveSync("prod"))
	}
	if !FastApply("dev") || FastApply("staging") || FastApply("prod") {
		t.Fatalf("fast apply policy = dev:%v staging:%v prod:%v", FastApply("dev"), FastApply("staging"), FastApply("prod"))
	}
	infos := EnvironmentInfo()
	if len(infos) != 3 || infos[2].LiveSync || !infos[0].FastApply || !infos[2].DeployRequired {
		t.Fatalf("environment info = %+v", infos)
	}
}

func TestProdSaveDoesNotCallKong(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, `{"message":"kong should not be called"}`)
	}))
	defer srv.Close()

	store := &memDB{}
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, kong.NewClient(srv.URL))
	svc := &model.Service{TenantID: "t1", Name: "api", Host: "prod.example", Environment: "prod"}
	if err := gw.CreateService(context.Background(), svc); err != nil {
		t.Fatal(err)
	}
	if svc.KongID != "" {
		t.Fatalf("prod save wrote kong id %s", svc.KongID)
	}
	svc.Host = "prod-2.example"
	if err := gw.UpdateService(context.Background(), svc, "t1"); err != nil {
		t.Fatal(err)
	}
	route := &model.Route{TenantID: "t1", ServiceID: svc.ID, Name: "users", Environment: "prod"}
	if err := gw.CreateRoute(context.Background(), route, []string{"/users"}, []string{"GET"}); err != nil {
		t.Fatal(err)
	}
	plugin := &model.Plugin{TenantID: "t1", Name: "cors", PluginName: "cors", ServiceID: svc.ID, Config: `{}`, Environment: "prod"}
	if err := gw.CreatePlugin(context.Background(), plugin); err != nil {
		t.Fatal(err)
	}
	if err := gw.DeletePlugin(context.Background(), plugin.ID, "t1"); err != nil {
		t.Fatal(err)
	}
	if err := gw.DeleteRoute(context.Background(), route.ID, "t1"); err != nil {
		t.Fatal(err)
	}
	if err := gw.DeleteService(context.Background(), svc.ID, "t1"); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 0 {
		t.Fatalf("prod save called kong %d times", calls.Load())
	}
}

func TestDevFastApplyStillPushesKong(t *testing.T) {
	store := &memDB{}
	fake := newFakeKong()
	mcp := newTestMCP(t, &memMCP{}, store, fake)
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, mcp.kong)
	svc := &model.Service{TenantID: "t1", Name: "api", Host: "dev.example", Environment: "dev"}
	if err := gw.CreateService(context.Background(), svc); err != nil {
		t.Fatal(err)
	}
	if svc.KongID == "" {
		t.Fatal("dev fast-apply did not push kong")
	}
}

func TestProdMCPSaveDoesNotCallKong(t *testing.T) {
	store := &memMCP{}
	catalog := &memDB{}
	fake := newFakeKong()
	mcp := newTestMCP(t, store, catalog, fake)
	server := &model.MCPServer{
		TenantID: "t1", Name: "Docs", Slug: "docs", Mode: "proxy", Env: "prod",
		UpstreamURL: "http://mcp.internal:8081",
	}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatal(err)
	}
	if server.KongServiceID != "" || server.KongRouteID != "" {
		t.Fatalf("prod mcp save pushed kong: %+v", server)
	}
	if len(fake.services) != 0 {
		t.Fatalf("kong services = %+v", fake.services)
	}
	server.Name = "Docs 2"
	if err := mcp.UpdateServer(context.Background(), server, "t1"); err != nil {
		t.Fatal(err)
	}
	if err := mcp.DeleteServer(context.Background(), server.ID, "t1"); err != nil {
		t.Fatal(err)
	}
	if len(fake.services) != 0 {
		t.Fatalf("kong services after delete = %+v", fake.services)
	}
}

func TestProdSnapshotDoesNotPushKong(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"kong-svc"}`)
	}))
	defer srv.Close()
	store := &memDB{}
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, kong.NewClient(srv.URL))
	cfg := NewConfigService(gw, &memConfigs{})
	if err := gw.CreateService(context.Background(), &model.Service{TenantID: "t1", Name: "api", Host: "prod.example", Environment: "prod"}); err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.Publish(context.Background(), "t1", "prod", "user-1", "snapshot"); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 0 {
		t.Fatalf("prod snapshot called kong %d times", calls.Load())
	}
}

func TestDeployProdUpdatesKongAndRecordsRevision(t *testing.T) {
	catalog := &memDB{}
	fake := newFakeKong()
	mcpStore := &memMCP{}
	mcp := newTestMCP(t, mcpStore, catalog, fake)
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, mcp.kong)
	gw.SetMCP(mcp)
	cfg := NewConfigService(gw, &memConfigs{})
	jobs := &memDeployments{}
	cfg.SetDeployments(jobs)
	mcp.SetDeployedCatalog(cfg)

	svc := &model.Service{TenantID: "t1", Name: "api", Host: "prod.example", Environment: "prod"}
	if err := gw.CreateService(context.Background(), svc); err != nil {
		t.Fatal(err)
	}
	server := &model.MCPServer{
		TenantID: "t1", Name: "Docs", Slug: "docs", Mode: "proxy", Env: "prod",
		UpstreamURL: "http://mcp.internal:8081",
	}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatal(err)
	}
	if len(fake.services) != 0 {
		t.Fatalf("save pushed kong: %+v", fake.services)
	}

	result, err := cfg.Deploy(context.Background(), "t1", "prod", "user-1", "first prod deploy")
	if err != nil {
		t.Fatal(err)
	}
	if result.Revision == nil || result.Deployment == nil {
		t.Fatalf("deploy result = %+v", result)
	}
	if result.Deployment.Status != model.DeploymentStatusSucceeded || result.Deployment.Action != model.DeploymentActionPublish {
		t.Fatalf("deployment = %+v", result.Deployment)
	}
	if result.Deployment.RevisionID != result.Revision.ID {
		t.Fatalf("revision not recorded on deployment: %+v", result.Deployment)
	}
	got, err := catalog.GetByID(context.Background(), svc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.KongID == "" {
		t.Fatal("deploy did not write service kong id")
	}
	saved, err := mcpStore.GetServer(context.Background(), server.ID)
	if err != nil {
		t.Fatal(err)
	}
	if saved.KongServiceID == "" {
		t.Fatal("deploy did not write mcp kong id")
	}
	if len(fake.services) < 2 {
		t.Fatalf("kong services = %+v", fake.services)
	}

	snapCheck, err := cfg.Publish(context.Background(), "t1", "prod", "user-1", "snapshot after deploy")
	if err != nil {
		t.Fatal(err)
	}
	jobsAfterSnap, err := jobs.List(context.Background(), "t1", "prod")
	if err != nil {
		t.Fatal(err)
	}
	if len(jobsAfterSnap) != 1 {
		t.Fatalf("snapshot created extra deployments: %+v", jobsAfterSnap)
	}
	if snapCheck.ID == result.Revision.ID {
		t.Fatal("snapshot reused deploy revision")
	}
}

func TestFailedDeployRestoresKongAndKeepsDraft(t *testing.T) {
	catalog := &memDB{}
	fake := newFakeKong()
	mcp := newTestMCP(t, &memMCP{}, catalog, fake)
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, mcp.kong)
	cfg := NewConfigService(gw, &memConfigs{})
	jobs := &memDeployments{}
	cfg.SetDeployments(jobs)

	svc := &model.Service{TenantID: "t1", Name: "api", Host: "a.example", Environment: "prod"}
	if err := gw.CreateService(context.Background(), svc); err != nil {
		t.Fatal(err)
	}
	first, err := cfg.Deploy(context.Background(), "t1", "prod", "user-1", "initial")
	if err != nil {
		t.Fatal(err)
	}
	current, err := catalog.GetByID(context.Background(), svc.ID)
	if err != nil {
		t.Fatal(err)
	}
	kongID := current.KongID
	current.Host = "b.example"
	if err := catalog.Update(context.Background(), current); err != nil {
		t.Fatal(err)
	}
	fake.failWrites = 1
	failed, err := cfg.Deploy(context.Background(), "t1", "prod", "user-1", "broken")
	if err == nil {
		t.Fatal("expected deploy failure")
	}
	if failed.Deployment == nil || failed.Deployment.Status != model.DeploymentStatusFailed || failed.Deployment.FailureReason == "" {
		t.Fatalf("failed deployment = %+v", failed.Deployment)
	}
	draft, err := catalog.GetByID(context.Background(), svc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if draft.Host != "b.example" {
		t.Fatalf("draft host rolled back: %+v", draft)
	}
	live, err := fakeKongHost(fake, kongID)
	if err != nil {
		t.Fatal(err)
	}
	if live != "a.example" {
		t.Fatalf("kong host after failed deploy = %q", live)
	}
	if first.Revision == nil {
		t.Fatal("missing first revision")
	}
}

func fakeKongHost(fake *fakeKong, id string) (string, error) {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	svc, ok := fake.services[id]
	if !ok {
		return "", nil
	}
	return svc.Host, nil
}

func TestDeployRejectsInvalidDesiredState(t *testing.T) {
	catalog := &memDB{}
	fake := newFakeKong()
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, kong.NewClient(httptest.NewServer(fake.handler()).URL))
	cfg := NewConfigService(gw, &memConfigs{})
	cfg.SetDeployments(&memDeployments{})
	if err := catalog.Create(context.Background(), &model.Service{
		ID: "s1", TenantID: "t1", Name: "", Host: "prod.example", Environment: "prod", Status: "active",
	}); err != nil {
		t.Fatal(err)
	}
	result, err := cfg.Deploy(context.Background(), "t1", "prod", "user-1", "invalid")
	if err == nil {
		t.Fatal("expected validation failure")
	}
	if result.Validate.Valid || len(result.Validate.Errors) == 0 {
		t.Fatalf("validate = %+v", result.Validate)
	}
	if len(fake.services) != 0 {
		t.Fatalf("invalid deploy pushed kong: %+v", fake.services)
	}
}

func TestDeployRequiresTenant(t *testing.T) {
	cfg := NewConfigService(nil, nil)
	if _, err := cfg.Deploy(context.Background(), "", "prod", "user-1", ""); err == nil {
		t.Fatal("expected tenant error")
	}
}
