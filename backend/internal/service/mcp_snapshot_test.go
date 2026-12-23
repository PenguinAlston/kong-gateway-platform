package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

func TestSnapshotIncludesMCPAndPreviewShowsMCPChanges(t *testing.T) {
	catalog := &memDB{}
	store := &memMCP{}
	fake := newFakeKong()
	mcp := newTestMCP(t, store, catalog, fake)
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, mcp.kong)
	gw.SetMCP(mcp)
	cfg := NewConfigService(gw, &memConfigs{})

	created := &model.Service{TenantID: "t1", Name: "api", Host: "a.example", Protocol: "http", Port: 80, Path: "/", Environment: "dev"}
	if err := gw.CreateService(context.Background(), created); err != nil {
		t.Fatal(err)
	}
	server := &model.MCPServer{
		TenantID: "t1", Env: "dev", Name: "Docs", Slug: "docs", Mode: "rest_adapter", AuthType: "none",
	}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatal(err)
	}
	tool := &model.MCPTool{ServerID: server.ID, Name: "lookup", HTTPMethod: "GET", PathTemplate: "/items", ServiceID: created.ID}
	if err := mcp.CreateTool(context.Background(), tool, "t1"); err != nil {
		t.Fatal(err)
	}

	first, err := cfg.Publish(context.Background(), "t1", "dev", "user-1", "with mcp")
	if err != nil {
		t.Fatal(err)
	}
	if len(first.ResourceKinds) != len(model.SnapshotResourceKinds) {
		t.Fatalf("resource_kinds = %v", first.ResourceKinds)
	}
	var snap model.Snapshot
	if err := json.Unmarshal([]byte(first.ConfigSnapshot), &snap); err != nil {
		t.Fatal(err)
	}
	if !model.SnapshotManagesMCP(snap) || len(snap.MCPServers) != 1 || len(snap.MCPTools) != 1 || len(snap.MCPUpstreams) != 1 {
		t.Fatalf("snapshot mcp = %+v", snap)
	}

	server.Description = "changed"
	if err := mcp.UpdateServer(context.Background(), server, "t1"); err != nil {
		t.Fatal(err)
	}
	diff, err := cfg.PreviewPublish(context.Background(), "t1", "dev")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range diff.Updated {
		if item.Kind == "mcp_server" && item.Name == "docs" {
			found = true
		}
	}
	if !found {
		t.Fatalf("preview missing mcp update: %+v", diff)
	}
}

func TestRollbackRestoresMCPAndRetagsKong(t *testing.T) {
	catalog := &memDB{}
	store := &memMCP{}
	fake := newFakeKong()
	mcp := newTestMCP(t, store, catalog, fake)
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, mcp.kong)
	gw.SetMCP(mcp)
	cfg := NewConfigService(gw, &memConfigs{})
	cfg.SetDeployments(&memDeployments{})
	mcp.SetDeployedCatalog(cfg)

	server := &model.MCPServer{
		TenantID: "t1", Env: "dev", Name: "Docs", Slug: "docs", Mode: "proxy",
		UpstreamURL: "http://mcp.internal:8081", AuthType: "none",
	}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatal(err)
	}
	deployed, err := cfg.Deploy(context.Background(), "t1", "dev", "user-1", "initial")
	if err != nil {
		t.Fatal(err)
	}
	server.Name = "Docs v2"
	server.UpstreamURL = "http://mcp.internal:8081"
	if err := mcp.UpdateServer(context.Background(), server, "t1"); err != nil {
		t.Fatal(err)
	}
	extra := &model.MCPServer{
		TenantID: "t1", Env: "dev", Name: "Extra", Slug: "extra", Mode: "proxy",
		UpstreamURL: "http://mcp.internal:8082", AuthType: "none",
	}
	if err := mcp.CreateServer(context.Background(), extra); err != nil {
		t.Fatal(err)
	}

	preview, err := cfg.PreviewRollbackDeployment(context.Background(), "t1", deployed.Deployment.ID)
	if err != nil {
		t.Fatal(err)
	}
	deleted := false
	updated := false
	for _, item := range preview.Deleted {
		if item.Kind == "mcp_server" && item.Name == "extra" {
			deleted = true
		}
	}
	for _, item := range preview.Updated {
		if item.Kind == "mcp_server" && item.Name == "docs" {
			updated = true
		}
	}
	if !deleted || !updated {
		t.Fatalf("rollback preview = %+v", preview)
	}

	if _, err := cfg.RollbackDeployment(context.Background(), "t1", deployed.Deployment.ID, "user-1"); err != nil {
		t.Fatal(err)
	}
	servers, err := store.ListServers(context.Background(), "t1", "dev")
	if err != nil {
		t.Fatal(err)
	}
	if len(servers) != 1 || servers[0].Slug != "docs" || servers[0].Name != "Docs" {
		t.Fatalf("servers after rollback = %+v", servers)
	}
	if servers[0].KongServiceID == "" || servers[0].KongRouteID == "" {
		t.Fatalf("kong ids missing after rollback: %+v", servers[0])
	}
	fake.mu.Lock()
	_, serviceOK := fake.services[servers[0].KongServiceID]
	_, extraGone := fake.services[extra.KongServiceID]
	fake.mu.Unlock()
	if !serviceOK {
		t.Fatal("expected kong mcp service to be retagged/pushed")
	}
	if extraGone {
		t.Fatal("expected extra mcp kong service to be deleted")
	}
}

func TestRollbackOldSnapshotLeavesMCPUnmanaged(t *testing.T) {
	catalog := &memDB{}
	store := &memMCP{}
	fake := newFakeKong()
	mcp := newTestMCP(t, store, catalog, fake)
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, mcp.kong)
	gw.SetMCP(mcp)
	configs := &memConfigs{}
	cfg := NewConfigService(gw, configs)
	jobs := &memDeployments{}
	cfg.SetDeployments(jobs)

	created := &model.Service{TenantID: "t1", Name: "api", Host: "a.example", Protocol: "http", Port: 80, Path: "/", Environment: "dev"}
	if err := gw.CreateService(context.Background(), created); err != nil {
		t.Fatal(err)
	}
	server := &model.MCPServer{
		TenantID: "t1", Env: "dev", Name: "Docs", Slug: "docs", Mode: "rest_adapter", AuthType: "none",
	}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatal(err)
	}
	tool := &model.MCPTool{ServerID: server.ID, Name: "lookup", HTTPMethod: "GET", PathTemplate: "/items", ServiceID: created.ID}
	if err := mcp.CreateTool(context.Background(), tool, "t1"); err != nil {
		t.Fatal(err)
	}

	legacy := model.Snapshot{
		Environment:   "dev",
		ResourceKinds: append([]string(nil), model.LegacySnapshotResourceKinds...),
		Services: []model.Service{{
			ID: created.ID, TenantID: "t1", Name: "api", Host: "a.example", Protocol: "http", Port: 80, Path: "/",
			Status: "active", KongID: created.KongID, Environment: "dev",
		}},
		Routes:  []model.Route{},
		Plugins: []model.Plugin{},
	}
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	old := &model.ConfigVersion{
		TenantID: "t1", ClusterID: "cluster-1", Environment: "dev", VersionNumber: 1,
		Status: "published", ConfigSnapshot: string(raw), ResourceKinds: legacy.ResourceKinds, ChangeSummary: "legacy",
	}
	if err := configs.Create(context.Background(), old); err != nil {
		t.Fatal(err)
	}
	legacyJob := &model.Deployment{
		TenantID: "t1", ClusterID: "cluster-1", Environment: "dev", RevisionID: old.ID,
		Action: model.DeploymentActionPublish, Status: model.DeploymentStatusSucceeded,
	}
	if err := jobs.Create(context.Background(), legacyJob); err != nil {
		t.Fatal(err)
	}

	current, err := catalog.GetByID(context.Background(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	current.Host = "b.example"
	if err := catalog.Update(context.Background(), current); err != nil {
		t.Fatal(err)
	}
	server.Description = "keep-me"
	if err := mcp.UpdateServer(context.Background(), server, "t1"); err != nil {
		t.Fatal(err)
	}

	preview, err := cfg.PreviewRollbackDeployment(context.Background(), "t1", legacyJob.ID)
	if err != nil {
		t.Fatal(err)
	}
	foundSkip := false
	for _, item := range preview.Skipped {
		if item.Kind == "mcp_server" && item.Reason != "" {
			foundSkip = true
		}
	}
	if !foundSkip {
		t.Fatalf("expected unmanaged mcp skip, preview = %+v", preview)
	}
	for _, item := range preview.Deleted {
		if item.Kind == "mcp_server" || item.Kind == "mcp_tool" || item.Kind == "mcp_upstream" {
			t.Fatalf("legacy rollback preview deleted mcp: %+v", item)
		}
	}

	if _, err := cfg.RollbackDeployment(context.Background(), "t1", legacyJob.ID, "user-1"); err != nil {
		t.Fatal(err)
	}
	restored, err := catalog.GetByID(context.Background(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Host != "a.example" {
		t.Fatalf("host = %s", restored.Host)
	}
	kept, err := store.GetServer(context.Background(), server.ID)
	if err != nil {
		t.Fatal(err)
	}
	if kept.Description != "keep-me" {
		t.Fatalf("mcp server mutated: %+v", kept)
	}
	keptTool, err := store.GetTool(context.Background(), tool.ID)
	if err != nil {
		t.Fatal(err)
	}
	if keptTool.ServiceID != created.ID {
		t.Fatalf("tool service link = %q", keptTool.ServiceID)
	}
}

func TestSyncEnvironmentCopiesMCP(t *testing.T) {
	catalog := &memDB{}
	store := &memMCP{}
	fake := newFakeKong()
	mcp := newTestMCP(t, store, catalog, fake)
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, mcp.kong)
	gw.SetMCP(mcp)

	created := &model.Service{TenantID: "t1", Name: "api", Host: "dev.internal", Protocol: "http", Port: 80, Path: "/", Environment: "dev"}
	if err := gw.CreateService(context.Background(), created); err != nil {
		t.Fatal(err)
	}
	server := &model.MCPServer{
		TenantID: "t1", Env: "dev", Name: "Docs", Slug: "docs", Mode: "rest_adapter", AuthType: "none",
	}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatal(err)
	}
	tool := &model.MCPTool{ServerID: server.ID, Name: "lookup", HTTPMethod: "GET", PathTemplate: "/items", ServiceID: created.ID}
	if err := mcp.CreateTool(context.Background(), tool, "t1"); err != nil {
		t.Fatal(err)
	}

	preview, err := gw.PreviewSync(context.Background(), "t1", "dev", "staging", nil)
	if err != nil {
		t.Fatal(err)
	}
	foundServer, foundTool := false, false
	for _, item := range preview.Added {
		if item.Kind == "mcp_server" && item.Name == "docs" {
			foundServer = true
		}
		if item.Kind == "mcp_tool" && item.Name == "docs/lookup" {
			foundTool = true
		}
	}
	if !foundServer || !foundTool {
		t.Fatalf("sync preview = %+v", preview)
	}
	if _, err := gw.SyncEnvironment(context.Background(), "t1", "dev", "staging", nil); err != nil {
		t.Fatal(err)
	}
	servers, err := store.ListServers(context.Background(), "t1", "staging")
	if err != nil {
		t.Fatal(err)
	}
	if len(servers) != 1 || servers[0].Slug != "docs" {
		t.Fatalf("staging servers = %+v", servers)
	}
	tools, err := store.ListToolsByTenantEnv(context.Background(), "t1", "staging")
	if err != nil {
		t.Fatal(err)
	}
	if len(tools) != 1 || tools[0].Name != "lookup" {
		t.Fatalf("staging tools = %+v", tools)
	}
}

func TestMCPSnapshotRemainsTenantScoped(t *testing.T) {
	catalog := &memDB{}
	store := &memMCP{}
	fake := newFakeKong()
	mcp := newTestMCP(t, store, catalog, fake)
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, mcp.kong)
	gw.SetMCP(mcp)
	cfg := NewConfigService(gw, &memConfigs{})

	if err := mcp.CreateServer(context.Background(), &model.MCPServer{
		TenantID: "t1", Env: "dev", Name: "Docs", Slug: "docs", Mode: "proxy",
		UpstreamURL: "http://mcp.internal:8081", AuthType: "none",
	}); err != nil {
		t.Fatal(err)
	}
	if err := mcp.CreateServer(context.Background(), &model.MCPServer{
		TenantID: "t2", Env: "dev", Name: "Other", Slug: "other", Mode: "proxy",
		UpstreamURL: "http://mcp.internal:8082", AuthType: "none",
	}); err != nil {
		t.Fatal(err)
	}
	version, err := cfg.Publish(context.Background(), "t1", "dev", "user-1", "t1")
	if err != nil {
		t.Fatal(err)
	}
	var snap model.Snapshot
	if err := json.Unmarshal([]byte(version.ConfigSnapshot), &snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.MCPServers) != 1 || snap.MCPServers[0].TenantID != "t1" {
		t.Fatalf("snapshot leaked tenants: %+v", snap.MCPServers)
	}
	if _, err := cfg.Get(context.Background(), version.ID, "t2"); err == nil {
		t.Fatal("expected tenant-scoped get to reject another tenant")
	}
}
