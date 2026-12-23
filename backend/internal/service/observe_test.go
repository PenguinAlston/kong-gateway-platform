package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

func TestDiffAuditAndExport(t *testing.T) {
	changes := DiffAudit([]byte(`{"host":"a","port":80}`), []byte(`{"host":"b","port":80}`))
	if len(changes) != 1 || changes[0].Field != "host" || changes[0].After != "b" {
		t.Fatalf("changes = %+v", changes)
	}
	store := &memAudit{}
	store.items = []model.AuditLog{{
		ID: "a1", TenantID: "t1", Username: "ada", Action: "service.update", ResourceType: "service", ResourceID: "s1",
		Before: json.RawMessage(`{"host":"a"}`), After: json.RawMessage(`{"host":"b"}`), CreatedAt: time.Now().UTC(),
	}}
	audit := NewAuditService(store)
	page, err := audit.Page(context.Background(), model.AuditFilter{TenantID: "t1", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items[0].Changes) != 1 {
		t.Fatalf("page = %+v", page)
	}
	doc, err := audit.Export(context.Background(), model.AuditFilter{TenantID: "t1"}, "csv")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(doc.Content, "service.update") || !strings.Contains(doc.Content, "host") {
		t.Fatalf("csv = %s", doc.Content)
	}
	doc, err = audit.Export(context.Background(), model.AuditFilter{}, "json")
	if err != nil || !strings.Contains(doc.Content, "service.update") {
		t.Fatalf("json export err=%v body=%s", err, doc.Content)
	}
}

func TestMutationAuditHooks(t *testing.T) {
	store := &memDB{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"kong-obj"}`)
	}))
	defer srv.Close()
	gw := NewGatewayService(store, routeAdapter{store}, pluginAdapter{store}, store, kong.NewClient(srv.URL))
	auditStore := &memAudit{}
	gw.SetAuditor(NewAuditService(auditStore))
	ctx := WithActor(context.Background(), Actor{UserID: "u1", Username: "ada", TenantID: "t1"})
	if err := store.Create(ctx, &model.Service{
		ID: "s1", TenantID: "t1", Name: "api", Protocol: "http", Host: "example.com", Port: 80,
		Path: "/", Status: "active", Environment: "dev", KongID: "kong-svc",
	}); err != nil {
		t.Fatal(err)
	}
	if err := (routeAdapter{store}).Create(ctx, &model.Route{
		ID: "r1", TenantID: "t1", ServiceID: "s1", Name: "users", Paths: `["/v1"]`, Methods: `["GET"]`,
		Environment: "dev", StripPath: true, Status: "active", KongID: "kong-route",
	}); err != nil {
		t.Fatal(err)
	}
	if err := gw.UpdateRoute(ctx, &model.Route{ID: "r1", Paths: `["/v2"]`}, "t1", nil); err != nil {
		t.Fatal(err)
	}
	if err := gw.SetRouteRateLimit(ctx, "r1", "t1", 5, 0); err != nil {
		t.Fatal(err)
	}
	if err := (pluginAdapter{store}).Create(ctx, &model.Plugin{
		ID: "p-user", TenantID: "t1", Name: "cors", PluginName: "cors", ServiceID: "s1",
		Config: "{}", Enabled: true, Source: "user", Environment: "dev", Status: "active", KongID: "kong-plugin",
	}); err != nil {
		t.Fatal(err)
	}
	if err := gw.DeletePlugin(ctx, "p-user", "t1"); err != nil {
		t.Fatal(err)
	}
	actions := map[string]bool{}
	for _, item := range auditStore.items {
		actions[item.Action] = true
		if item.Username != "ada" {
			t.Fatalf("actor = %+v", item)
		}
	}
	for _, action := range []string{"route.update", "route.rate_limit", "plugin.create", "plugin.delete"} {
		if !actions[action] {
			t.Fatalf("missing %s in %+v", action, actions)
		}
	}
}

type staticUsage struct{}

func (staticUsage) Today(ctx context.Context, tenantID string) (int64, int64, int64, error) {
	return 10, 5, 0, nil
}

type memEvents struct {
	items []model.AlertEvent
}

func (m *memEvents) InsertEvent(ctx context.Context, event *model.AlertEvent) error {
	if event.ID == "" {
		event.ID = "e1"
	}
	if event.FiredAt.IsZero() {
		event.FiredAt = time.Now().UTC()
	}
	m.items = append(m.items, *event)
	return nil
}
func (m *memEvents) ListEvents(ctx context.Context, tenantID string, limit, offset int) ([]model.AlertEvent, int, error) {
	return m.items, len(m.items), nil
}
func (m *memEvents) ListAllEvents(ctx context.Context, limit, offset int) ([]model.AlertEvent, int, error) {
	return m.items, len(m.items), nil
}
func (m *memEvents) RecentAllEvents(ctx context.Context, since time.Time, limit int) ([]model.AlertEvent, int, error) {
	return m.RecentEvents(ctx, "", since, limit)
}
func (m *memEvents) RecentEvents(ctx context.Context, tenantID string, since time.Time, limit int) ([]model.AlertEvent, int, error) {
	out := make([]model.AlertEvent, 0)
	for _, item := range m.items {
		if item.FiredAt.Before(since) {
			continue
		}
		if tenantID != "" && item.TenantID != tenantID {
			continue
		}
		out = append(out, item)
	}
	return out, len(out), nil
}
func (m *memEvents) FiredSince(ctx context.Context, ruleID string, since time.Time) (bool, error) {
	for _, item := range m.items {
		if item.RuleID == ruleID && !item.FiredAt.Before(since) {
			return true, nil
		}
	}
	return false, nil
}

func TestAlertHistoryIsPersistentAndIdempotent(t *testing.T) {
	webhook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer webhook.Close()
	events := &memEvents{}
	alerts := NewAlertService(nil, staticUsage{})
	alerts.SetEventStore(events)
	rule := &model.AlertRule{
		ID: "rule-1", TenantID: "t1", Name: "errors", Metric: "error_rate", Threshold: 10,
		WindowMinutes: 30, WebhookURL: webhook.URL, Enabled: true,
	}
	fired, err := alerts.Evaluate(context.Background(), rule)
	if err != nil || !fired {
		t.Fatalf("fired=%v err=%v", fired, err)
	}
	fired, err = alerts.Evaluate(context.Background(), rule)
	if err != nil || fired {
		t.Fatalf("second fired=%v err=%v", fired, err)
	}
	if len(events.items) != 1 || events.items[0].Metric != "error_rate" || events.items[0].Status != "firing" {
		t.Fatalf("events = %+v", events.items)
	}
	summary, err := alerts.Summary(context.Background(), "t1")
	if err != nil {
		t.Fatal(err)
	}
	if summary.ActiveCount != 1 || len(summary.Items) != 1 {
		t.Fatalf("summary = %+v", summary)
	}
}

type fakeRoutes struct {
	items []model.Route
}

func (f fakeRoutes) List(ctx context.Context, tenantID, env string) ([]model.Route, error) {
	out := make([]model.Route, 0, len(f.items))
	for _, item := range f.items {
		if tenantID != "" && item.TenantID != tenantID {
			continue
		}
		if env != "" && item.Environment != env {
			continue
		}
		out = append(out, item)
	}
	return out, nil
}

func TestDebugProxyStaysOnKongAndMatchesRoute(t *testing.T) {
	evilHits := 0
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		evilHits++
		w.WriteHeader(http.StatusNoContent)
	}))
	defer evil.Close()
	proxyHits := 0
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits++
		if r.URL.Path == "/users/bounce" {
			http.Redirect(w, r, evil.URL+"/pwn", http.StatusFound)
			return
		}
		if got := r.Header.Get("apikey"); got != "secret" {
			t.Errorf("apikey = %q", got)
		}
		if r.URL.Path == "/users/1" {
			if got := r.Header.Get("X-Request-ID"); got != "abc" {
				t.Errorf("request id = %q", got)
			}
		}
		if got := r.Header.Get("Host"); strings.Contains(got, "evil.example") {
			t.Errorf("host header escaped: %s", got)
		}
		w.Header().Set("X-Debug", "yes")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer proxy.Close()
	debug, err := NewDebugService(proxy.URL, fakeRoutes{items: []model.Route{{
		ID: "r1", TenantID: "t1", ServiceID: "s1", Name: "users", Paths: `["/users"]`, Methods: `["GET"]`, Environment: "dev",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := debug.Send(ctx, "t1", DebugRequest{Method: "GET", Path: "http://evil.example/secret"}); err == nil {
		t.Fatal("absolute url was accepted")
	}
	if _, err := debug.Send(ctx, "t1", DebugRequest{Method: "GET", Path: "//evil.example/secret"}); err == nil {
		t.Fatal("protocol-relative path was accepted")
	}
	if _, err := debug.Send(ctx, "t1", DebugRequest{Method: "GET", Path: "/other"}); err == nil {
		t.Fatal("unmatched path was accepted")
	}
	if proxyHits != 0 {
		t.Fatalf("unmatched path contacted proxy %d times", proxyHits)
	}
	if _, err := debug.Send(ctx, "t1", DebugRequest{Method: "GET", Path: "/users/bounce"}); err == nil {
		t.Fatal("redirect off proxy was accepted")
	}
	if evilHits != 0 {
		t.Fatalf("evil host was contacted %d times", evilHits)
	}
	result, err := debug.Send(ctx, "t1", DebugRequest{
		Method: "GET", Path: "/users/1", APIKey: "secret",
		Headers: map[string]string{"Host": "evil.example", "X-Request-ID": "abc"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.StatusCode != http.StatusCreated || result.BodyPreview != `{"ok":true}` || result.LatencyMs < 0 {
		t.Fatalf("result = %+v", result)
	}
	if result.MatchedRoute == nil || result.MatchedRoute.Name != "users" {
		t.Fatalf("matched = %+v", result.MatchedRoute)
	}
	if result.Headers["X-Debug"][0] != "yes" {
		t.Fatalf("headers = %+v", result.Headers)
	}
	if result.RequestID != "abc" {
		t.Fatalf("request id = %q", result.RequestID)
	}
	if proxyHits < 2 {
		t.Fatalf("proxy hits = %d", proxyHits)
	}
}

func TestDebugProxyRejectsCrossTenantPathBeforeSend(t *testing.T) {
	proxyHits := 0
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits++
		w.WriteHeader(http.StatusOK)
	}))
	defer proxy.Close()
	debug, err := NewDebugService(proxy.URL, fakeRoutes{items: []model.Route{{
		ID: "r1", TenantID: "t1", ServiceID: "s1", Name: "users", Paths: `["/users"]`, Methods: `["GET"]`, Environment: "dev",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := debug.Send(context.Background(), "t2", DebugRequest{Method: "GET", Path: "/users/1"}); err == nil {
		t.Fatal("cross-tenant path was accepted")
	}
	if proxyHits != 0 {
		t.Fatalf("proxy hits = %d, want 0", proxyHits)
	}
}

func TestDebugProxyRejectsUnmatchedEnvironmentBeforeSend(t *testing.T) {
	proxyHits := 0
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits++
		w.WriteHeader(http.StatusOK)
	}))
	defer proxy.Close()
	debug, err := NewDebugService(proxy.URL, fakeRoutes{items: []model.Route{{
		ID: "r1", TenantID: "t1", ServiceID: "s1", Name: "users", Paths: `["/users"]`, Methods: `["GET"]`, Environment: "dev",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := debug.Send(context.Background(), "t1", DebugRequest{Method: "GET", Path: "/users/1", Environment: "prod"}); err == nil {
		t.Fatal("unmatched environment was accepted")
	}
	if proxyHits != 0 {
		t.Fatalf("proxy hits = %d, want 0", proxyHits)
	}
}
