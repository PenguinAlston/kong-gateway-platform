package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type stubPluginConsumers struct {
	tenant string
	kongID string
}

func (s stubPluginConsumers) PluginConsumerTenant(ctx context.Context, appID string) (string, error) {
	return s.tenant, nil
}

func (s stubPluginConsumers) ResolvePluginConsumer(ctx context.Context, appID, tenantID string) (string, error) {
	if tenantID != s.tenant {
		return "", ErrForbidden
	}
	return s.kongID, nil
}

func TestGlobalPluginRequiresPlatformAdminAndPushesWithoutTargets(t *testing.T) {
	store := &memDB{}
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(raw))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"kong-plugin"}`)
	}))
	defer srv.Close()
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, kong.NewClient(srv.URL))
	plugin := &model.Plugin{TenantID: "t1", Name: "global-cors", PluginName: "cors", Config: "{}", Enabled: true, Environment: "dev"}
	if err := gw.CreatePlugin(context.Background(), plugin); err != ErrForbidden {
		t.Fatalf("tenant create global err = %v", err)
	}
	ctx := WithActor(context.Background(), Actor{Role: "platform_admin", TenantID: "t1"})
	if err := gw.CreatePlugin(ctx, plugin); err != nil {
		t.Fatal(err)
	}
	if plugin.KongID != "kong-plugin" {
		t.Fatalf("kong id = %s", plugin.KongID)
	}
	if len(bodies) == 0 {
		t.Fatal("expected kong push")
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(bodies[len(bodies)-1]), &payload); err != nil {
		t.Fatal(err)
	}
	if _, ok := payload["service"]; ok {
		t.Fatalf("global plugin should omit service: %s", bodies[len(bodies)-1])
	}
	if _, ok := payload["route"]; ok {
		t.Fatalf("global plugin should omit route: %s", bodies[len(bodies)-1])
	}
	if _, ok := payload["consumer"]; ok {
		t.Fatalf("global plugin should omit consumer: %s", bodies[len(bodies)-1])
	}
}

func TestConsumerPluginPushesKongConsumerScope(t *testing.T) {
	store := &memDB{}
	var pluginBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if strings.Contains(r.URL.Path, "/plugins") && r.Method == http.MethodPost {
			pluginBody = string(raw)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"kong-plugin"}`)
	}))
	defer srv.Close()
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, kong.NewClient(srv.URL))
	gw.SetApps(stubPluginConsumers{tenant: "t1", kongID: "kong-consumer-1"})
	plugin := &model.Plugin{
		TenantID: "t1", Name: "app-limit", PluginName: "rate-limiting", ConsumerID: "app-1",
		Config: `{"second":5}`, Enabled: true, Environment: "dev",
	}
	if err := gw.CreatePlugin(context.Background(), plugin); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pluginBody, `"consumer":{"id":"kong-consumer-1"}`) {
		t.Fatalf("plugin body = %s", pluginBody)
	}
}

func TestEffectivePoliciesIncludeGlobalAndConsumer(t *testing.T) {
	store := &memDB{}
	ctx := context.Background()
	if err := store.Create(ctx, &model.Service{ID: "s1", TenantID: "t1", Name: "orders", Environment: "dev"}); err != nil {
		t.Fatal(err)
	}
	if err := (routeAdapter{store}).Create(ctx, &model.Route{
		ID: "r1", TenantID: "t1", ServiceID: "s1", Name: "orders-route", Paths: `["/orders"]`, Environment: "dev",
	}); err != nil {
		t.Fatal(err)
	}
	plugins := pluginAdapter{store}
	for _, plugin := range []model.Plugin{
		{ID: "p-global", TenantID: "t1", Name: "global-cors", PluginName: "cors", Config: `{}`, Enabled: true, Environment: "dev"},
		{ID: "p-app", TenantID: "t1", Name: "app-limit", PluginName: "rate-limiting", ConsumerID: "app-1", Config: `{"second":2}`, Enabled: true, Environment: "dev"},
		{ID: "p-svc", TenantID: "t1", Name: "svc-limit", PluginName: "rate-limiting", ServiceID: "s1", Config: `{"second":5}`, Enabled: true, Environment: "dev"},
	} {
		item := plugin
		if err := plugins.Create(ctx, &item); err != nil {
			t.Fatal(err)
		}
	}
	gw := NewGatewayService(store, routeAdapter{store}, plugins, store, nil)
	view, err := gw.EffectiveServicePolicies(ctx, "s1", "t1")
	if err != nil {
		t.Fatal(err)
	}
	svc := view.Services[0]
	if len(svc.GlobalPlugins) != 1 || svc.GlobalPlugins[0].Scope != policyScopeGlobal {
		t.Fatalf("global plugins = %+v", svc.GlobalPlugins)
	}
	if len(svc.ConsumerPlugins) != 1 || svc.ConsumerPlugins[0].Scope != policyScopeConsumer {
		t.Fatalf("consumer plugins = %+v", svc.ConsumerPlugins)
	}
	foundGlobal := false
	for _, plugin := range svc.Routes[0].Enabled {
		if plugin.ID == "p-global" {
			foundGlobal = true
		}
	}
	if !foundGlobal {
		t.Fatalf("enabled = %+v", svc.Routes[0].Enabled)
	}
}
