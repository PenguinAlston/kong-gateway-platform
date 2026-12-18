package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

func TestPreviewPublishAndRollbackDiff(t *testing.T) {
	store := &memDB{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"kong-svc"}`)
	}))
	defer srv.Close()
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, kong.NewClient(srv.URL))
	configs := &memConfigs{}
	cfg := NewConfigService(gw, configs)
	created := &model.Service{TenantID: "t1", Name: "api", Host: "a.example", Protocol: "http", Port: 80, Path: "/"}
	if err := gw.CreateService(context.Background(), created); err != nil {
		t.Fatal(err)
	}
	published, err := cfg.Publish(context.Background(), "t1", "dev", "user-1", "initial")
	if err != nil {
		t.Fatal(err)
	}
	current, err := store.GetByID(context.Background(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	current.Host = "b.example"
	if err := store.Update(context.Background(), current); err != nil {
		t.Fatal(err)
	}
	diff, err := cfg.PreviewPublish(context.Background(), "t1", "dev")
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.Updated) != 1 || diff.Updated[0].Kind != "service" {
		t.Fatalf("publish preview = %+v", diff.Updated)
	}
	foundHost := false
	for _, field := range diff.Updated[0].Fields {
		if field.Field == "host" && field.Before == "a.example" && field.After == "b.example" {
			foundHost = true
		}
	}
	if !foundHost {
		t.Fatalf("host diff missing: %+v", diff.Updated[0].Fields)
	}
	rollback, err := cfg.PreviewRollback(context.Background(), "t1", published.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rollback.Updated) != 1 {
		t.Fatalf("rollback preview = %+v", rollback.Updated)
	}
}

func TestSyncKeepsProdUpstreamUnlessOverridden(t *testing.T) {
	store := &memDB{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"kong-obj"}`)
	}))
	defer srv.Close()
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, kong.NewClient(srv.URL))
	ctx := context.Background()
	if err := store.Create(ctx, &model.Service{
		ID: "s-dev", TenantID: "t1", Name: "api", Protocol: "http", Host: "dev.internal", Port: 8080,
		Path: "/", Status: "active", Environment: "dev", KongID: "kong-dev",
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Create(ctx, &model.Service{
		ID: "s-prod", TenantID: "t1", Name: "api", Protocol: "http", Host: "prod.internal", Port: 443,
		Path: "/", Status: "active", Environment: "prod", KongID: "kong-prod",
	}); err != nil {
		t.Fatal(err)
	}
	paths, err := encodeList([]string{"/users"})
	if err != nil {
		t.Fatal(err)
	}
	methods, err := encodeList([]string{"GET"})
	if err != nil {
		t.Fatal(err)
	}
	if err := (routeAdapter{store}).Create(ctx, &model.Route{
		ID: "r-dev", TenantID: "t1", ServiceID: "s-dev", Name: "users", Paths: paths, Methods: methods,
		Environment: "dev", StripPath: true, Status: "active", KongID: "kong-route",
	}); err != nil {
		t.Fatal(err)
	}
	if err := (pluginAdapter{store}).Create(ctx, &model.Plugin{
		ID: "p-dev", TenantID: "t1", Name: "cors", PluginName: "cors", ServiceID: "s-dev",
		Config: `{"origins":["*"]}`, Enabled: true, Source: "user", Environment: "dev", Status: "active",
	}); err != nil {
		t.Fatal(err)
	}

	kept, err := gw.PreviewSync(ctx, "t1", "dev", "prod", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept.Updated) != 0 {
		t.Fatalf("host should stay on prod, updated = %+v", kept.Updated)
	}
	if len(kept.Added) < 2 {
		t.Fatalf("expected route and plugin adds, got %+v", kept.Added)
	}
	if len(kept.UpstreamOverrides) != 1 || kept.UpstreamOverrides[0].Action != "skipped" {
		t.Fatalf("upstream = %+v", kept.UpstreamOverrides)
	}

	overrides := []model.UpstreamOverride{{Service: "api", Host: "prod-gw.internal", Port: 8443}}
	diff, err := gw.SyncEnvironment(ctx, "t1", "dev", "prod", overrides)
	if err != nil {
		t.Fatal(err)
	}
	if len(diff.UpstreamOverrides) != 1 || diff.UpstreamOverrides[0].Action != "updated" {
		t.Fatalf("override = %+v", diff.UpstreamOverrides)
	}
	prod, err := store.GetByID(ctx, "s-prod")
	if err != nil {
		t.Fatal(err)
	}
	if prod.Host != "prod-gw.internal" || prod.Port != 8443 {
		t.Fatalf("prod upstream = %s:%d", prod.Host, prod.Port)
	}
	routes, err := gw.ListRoutes(ctx, "t1", "prod")
	if err != nil {
		t.Fatal(err)
	}
	if len(routes) != 1 || routes[0].Name != "users" {
		t.Fatalf("routes = %+v", routes)
	}
	plugins, err := gw.ListPlugins(ctx, "t1", "prod")
	if err != nil {
		t.Fatal(err)
	}
	if len(plugins) != 1 || plugins[0].PluginName != "cors" || plugins[0].Environment != "prod" {
		t.Fatalf("plugins = %+v", plugins)
	}
}

func TestDeckDryRunReportsConflictsWithoutMutating(t *testing.T) {
	store := &memDB{}
	if err := store.Create(context.Background(), &model.Service{
		ID: "s1", TenantID: "t1", Name: "api", Protocol: "http", Host: "old.example", Port: 80,
		Path: "/", Status: "active", Environment: "dev",
	}); err != nil {
		t.Fatal(err)
	}
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, nil)
	cfg := NewConfigService(gw, &memConfigs{})
	document := `
_format_version: "3.0"
services:
- name: api
  protocol: http
  host: new.example
  port: 80
  routes:
  - name: users
    paths: ["/users"]
    methods: ["GET"]
    strip_path: true
    plugins:
    - name: cors
      config:
        origins: ["*"]
    - name: rate-limiting
      config:
        second: 5
- name: api
  host: other.example
  port: 80
`
	plan, err := cfg.PreviewImport(context.Background(), "t1", "dev", document)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Valid {
		t.Fatal("expected conflicts")
	}
	if len(plan.Conflicts) == 0 || len(plan.Updates) == 0 || len(plan.Creates) == 0 {
		t.Fatalf("plan = %+v", plan)
	}
	managed := false
	for _, item := range append(append([]model.ResourceChange{}, plan.Creates...), plan.Updates...) {
		if item.Name == "rate-limiting" || (len(item.Name) >= 13 && item.Name[:13] == "rate-limiting") {
			managed = true
		}
	}
	if managed {
		t.Fatal("managed rate-limiting plugin should be skipped")
	}
	if err := cfg.ImportYAML(context.Background(), "t1", "dev", document); !errors.Is(err, ErrConflict) {
		t.Fatalf("import err = %v", err)
	}
	list, err := store.List(context.Background(), "t1", "dev")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Host != "old.example" {
		t.Fatalf("store mutated: %+v", list)
	}
}

func TestServiceImpactCountsChildren(t *testing.T) {
	store := &memDB{}
	ctx := context.Background()
	if err := store.Create(ctx, &model.Service{ID: "s1", TenantID: "t1", Name: "api", Host: "example.com", Protocol: "http", Port: 80, Path: "/", Environment: "dev", Status: "active"}); err != nil {
		t.Fatal(err)
	}
	if err := (routeAdapter{store}).Create(ctx, &model.Route{ID: "r1", TenantID: "t1", ServiceID: "s1", Name: "users", Paths: `["/users"]`, Environment: "dev", Status: "active"}); err != nil {
		t.Fatal(err)
	}
	plugins := pluginAdapter{store}
	if err := plugins.Create(ctx, &model.Plugin{ID: "p1", TenantID: "t1", Name: "cors", PluginName: "cors", ServiceID: "s1", Environment: "dev", Status: "active"}); err != nil {
		t.Fatal(err)
	}
	if err := plugins.Create(ctx, &model.Plugin{ID: "p2", TenantID: "t1", Name: "acl", PluginName: "acl", RouteID: "r1", Environment: "dev", Status: "active"}); err != nil {
		t.Fatal(err)
	}
	gw := NewGatewayService(store, routeAdapter{store}, plugins, store, nil)
	impact, err := gw.ServiceImpact(ctx, "s1", "t1")
	if err != nil {
		t.Fatal(err)
	}
	if impact.RouteCount != 1 || impact.PluginCount != 2 || impact.ServiceName != "api" {
		t.Fatalf("impact = %+v", impact)
	}
	if _, err := gw.ServiceImpact(ctx, "s1", "other"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("err = %v", err)
	}
}
