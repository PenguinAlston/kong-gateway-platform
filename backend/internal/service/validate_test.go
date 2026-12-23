package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

func TestValidateSnapshotReportsRefConflictAndPluginErrors(t *testing.T) {
	snap := model.Snapshot{
		Environment:   "dev",
		ResourceKinds: append([]string(nil), model.LegacySnapshotResourceKinds...),
		Services: []model.Service{
			{ID: "s1", Name: "api", Host: "a.example", Port: 80, Environment: "dev"},
		},
		Routes: []model.Route{
			{ID: "r1", Name: "users", ServiceID: "missing", Paths: `["/users"]`, Methods: `["GET"]`, Environment: "dev"},
			{ID: "r2", Name: "users-copy", ServiceID: "s1", Paths: `["/users"]`, Methods: `["GET"]`, Environment: "dev"},
			{ID: "r3", Name: "orders", ServiceID: "s1", Paths: `["/users"]`, Methods: `["POST"]`, Environment: "dev"},
		},
		Plugins: []model.Plugin{
			{ID: "p1", Name: "orphan", PluginName: "cors", Config: `{}`, Environment: "dev"},
			{ID: "p2", Name: "bad-target", PluginName: "cors", ServiceID: "s1", RouteID: "missing-route", Config: `{}`, Environment: "dev"},
		},
	}
	result := ValidateSnapshot(snap)
	if result.Valid {
		t.Fatal("expected validation errors")
	}
	if !hasFieldError(result, "route", "users", "service_id") {
		t.Fatalf("missing route ref error: %+v", result.Errors)
	}
	if !hasFieldError(result, "route", "users-copy", "paths") {
		t.Fatalf("missing route conflict: %+v", result.Errors)
	}
	if hasFieldError(result, "route", "orders", "paths") {
		t.Fatalf("POST should not conflict with GET: %+v", result.Errors)
	}
	if hasFieldError(result, "plugin", "orphan", "target") {
		t.Fatalf("global plugin should be a valid target: %+v", result.Errors)
	}
	if !hasFieldError(result, "plugin", "bad-target", "route_id") {
		t.Fatalf("missing plugin route ref: %+v", result.Errors)
	}
}

func TestValidateSnapshotRejectsUnsupportedMCPCapabilities(t *testing.T) {
	snap := model.Snapshot{
		Environment:   "dev",
		ResourceKinds: append([]string(nil), model.SnapshotResourceKinds...),
		MCPUpstreams: []model.MCPUpstream{
			{ID: "up-1", Name: "docs", Mode: "rest_adapter", Env: "dev"},
		},
		MCPServers: []model.MCPServer{
			{ID: "mcp-docs", Name: "Docs", Slug: "docs", Mode: "rest_adapter", Transport: "sse", UpstreamID: "up-1", GatewayPath: "/mcp/docs", Env: "dev"},
			{ID: "mcp-proxy", Name: "Proxy", Slug: "proxy", Mode: "proxy", Transport: "sse", UpstreamID: "missing-up", GatewayPath: "/mcp/proxy", Env: "dev"},
		},
		MCPTools: []model.MCPTool{
			{ID: "tool-1", Name: "lookup", ServerID: "mcp-docs", ServiceID: "missing-svc"},
		},
	}
	result := ValidateSnapshot(snap)
	if result.Valid {
		t.Fatal("expected MCP validation errors")
	}
	if !hasFieldError(result, "mcp_server", "docs", "transport") {
		t.Fatalf("rest_adapter sse should fail: %+v", result.Errors)
	}
	if hasFieldError(result, "mcp_server", "proxy", "transport") {
		t.Fatalf("proxy sse is a client hint, not unsupported: %+v", result.Errors)
	}
	if !hasFieldError(result, "mcp_server", "proxy", "upstream_id") {
		t.Fatalf("missing upstream ref: %+v", result.Errors)
	}
	if !hasFieldError(result, "mcp_tool", "lookup", "service_id") {
		t.Fatalf("missing tool service ref: %+v", result.Errors)
	}
}

func TestValidateAndDiffAgainstRevision(t *testing.T) {
	catalog := &memDB{}
	store := &memMCP{}
	fake := newFakeKong()
	mcp := newTestMCP(t, store, catalog, fake)
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, mcp.kong)
	gw.SetMCP(mcp)
	configs := &memConfigs{}
	cfg := NewConfigService(gw, configs)
	cfg.SetDeployments(&memDeployments{})
	mcp.SetDeployedCatalog(cfg)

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
	published, err := cfg.Publish(context.Background(), "t1", "dev", "user-1", "initial")
	if err != nil {
		t.Fatal(err)
	}
	deployed, err := cfg.Deploy(context.Background(), "t1", "dev", "user-1", "deploy")
	if err != nil {
		t.Fatal(err)
	}

	live, err := cfg.Validate(context.Background(), "t1", "t1", "dev", "")
	if err != nil {
		t.Fatal(err)
	}
	if !live.Valid {
		t.Fatalf("live catalog should validate: %+v", live.Errors)
	}

	stored, err := configs.Get(context.Background(), published.ID)
	if err != nil {
		t.Fatal(err)
	}
	var snap model.Snapshot
	if err := json.Unmarshal([]byte(stored.ConfigSnapshot), &snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.MCPServers) != 1 {
		t.Fatalf("snapshot mcp = %+v", snap.MCPServers)
	}
	snap.MCPServers[0].Transport = "sse"
	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	stored.ConfigSnapshot = string(raw)
	configs.versions[0].ConfigSnapshot = string(raw)

	revision, err := cfg.Validate(context.Background(), "t1", "t1", "dev", published.ID)
	if err != nil {
		t.Fatal(err)
	}
	if revision.Valid || revision.VersionID != published.ID {
		t.Fatalf("revision validate = %+v", revision)
	}
	if !hasFieldError(revision, "mcp_server", "docs", "transport") {
		t.Fatalf("revision sse error missing: %+v", revision.Errors)
	}
	if _, err := cfg.Validate(context.Background(), "t2", "t2", "dev", published.ID); err == nil {
		t.Fatal("expected tenant-scoped validate to reject another tenant")
	}

	server.Description = "changed"
	if err := mcp.UpdateServer(context.Background(), server, "t1"); err != nil {
		t.Fatal(err)
	}
	diff, err := cfg.Diff(context.Background(), "t1", "t1", "dev", deployed.Revision.ID)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := cfg.PreviewRollbackDeployment(context.Background(), "t1", deployed.Deployment.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.Updated) != len(preview.Updated) {
		t.Fatalf("diff should reuse rollback preview: diff=%+v preview=%+v", diff.Updated, preview.Updated)
	}
	found := false
	for _, item := range diff.Updated {
		if item.Kind == "mcp_server" && item.Name == "docs" {
			found = true
		}
	}
	if !found {
		t.Fatalf("diff missing mcp update: %+v", diff)
	}

	publishDiff, err := cfg.Diff(context.Background(), "t1", "t1", "dev", "")
	if err != nil {
		t.Fatal(err)
	}
	currentPreview, err := cfg.PreviewPublish(context.Background(), "t1", "dev")
	if err != nil {
		t.Fatal(err)
	}
	if len(publishDiff.Updated) != len(currentPreview.Updated) {
		t.Fatalf("live diff should reuse publish preview")
	}
}

func hasFieldError(result model.ValidateResult, kind, name, field string) bool {
	for _, item := range result.Errors {
		if item.Kind == kind && item.Name == name && item.Field == field {
			return true
		}
	}
	return false
}
