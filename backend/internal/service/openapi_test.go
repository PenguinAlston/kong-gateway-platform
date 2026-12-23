package service

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

const sampleOpenAPI = `{
  "openapi": "3.0.3",
  "info": {"title": "Pet Store", "version": "1.0.0"},
  "servers": [{"url": "https://petstore.example.com/v2"}],
  "paths": {
    "/pets": {
      "get": {"responses": {"200": {"description": "ok"}}},
      "post": {"responses": {"201": {"description": "created"}}},
      "parameters": [{"name": "limit", "in": "query"}]
    },
    "/pets/{petId}": {
      "get": {"parameters": [{"name": "petId", "in": "path", "required": true}]},
      "delete": {"responses": {"204": {"description": "gone"}}}
    },
    "/": {"get": {"responses": {}}},
    "/legacy": {"$ref": "#/components/pathItems/Legacy"},
    "/noop": {"parameters": []}
  }
}`

const sampleSwagger = `
swagger: "2.0"
info:
  title: File store
  version: "2.1"
host: files.example.com
basePath: /api/v1
paths:
  /files/{fileId}:
    get:
      responses: {}
    put:
      responses: {}
  /files:
    post:
      responses: {}
`

// countingRoutes is a route store whose Count reflects what it holds.
type countingRoutes struct{ routeAdapter }

func (c countingRoutes) Count(ctx context.Context, tenantID string) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	count := 0
	for _, rt := range c.routes {
		if rt.TenantID == tenantID {
			count++
		}
	}
	return count, nil
}

func TestParseSpecDocument(t *testing.T) {
	doc, err := parseSpecDocument(sampleOpenAPI)
	if err != nil {
		t.Fatal(err)
	}
	if doc.specType() != "openapi" || doc.Info.Title != "Pet Store" || doc.Info.Version != "1.0.0" {
		t.Fatalf("doc = %s %s %s", doc.specType(), doc.Info.Title, doc.Info.Version)
	}
	if doc.basePath() != "/v2" || doc.upstreamHint() != "https://petstore.example.com/v2" {
		t.Fatalf("base = %q hint = %q", doc.basePath(), doc.upstreamHint())
	}

	doc, err = parseSpecDocument(sampleSwagger)
	if err != nil {
		t.Fatal(err)
	}
	if doc.specType() != "swagger" || doc.basePath() != "/api/v1" || doc.upstreamHint() != "files.example.com" {
		t.Fatalf("doc = %s base = %q hint = %q", doc.specType(), doc.basePath(), doc.upstreamHint())
	}

	// Some generators emit the version as a bare number.
	doc, err = parseSpecDocument("swagger: 2.0\ninfo:\n  title: T\npaths:\n  /a:\n    get: {}\n")
	if err != nil {
		t.Fatal(err)
	}
	if doc.specType() != "swagger" {
		t.Fatalf("numeric swagger version parsed as %s", doc.specType())
	}

	for name, raw := range map[string]string{
		"empty":        "   ",
		"not a spec":   "{\"openapi\":\"3.0.3\"}",
		"no paths":     "{\"swagger\":\"2.0\",\"paths\":{}}",
		"plain text":   "not a spec",
		"broken yaml":  "openapi: [3.0.3\n",
		"broken json":  "{\"openapi\": ",
		"not mappings": "{\"openapi\": \"3.0.3\", \"paths\": [\"/a\"]}",
	} {
		if _, err := parseSpecDocument(raw); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
	if _, err := parseSpecDocument("{\"openapi\":\"2.0\",\"paths\":{\"/a\":{}}}"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown spec version accepted: %v", err)
	}
}

func TestSpecPathToKong(t *testing.T) {
	cases := []struct {
		path  string
		root  bool
		want  string
		regex bool
	}{
		{path: "/users", want: "/users"},
		{path: "/users/", want: "/users"},
		{path: "/users/{id}", want: "~/users/[^/]+$", regex: true},
		{path: "/v1/orders/{orderId}/items/{itemId}.json", want: "~/v1/orders/[^/]+/items/[^/]+\\.json$", regex: true},
		{path: "/files/{name}.zip", want: "~/files/[^/]+\\.zip$", regex: true},
		{path: "/a.b/c+d", want: "/a\\.b/c\\+d"},
		{path: "/", root: true, want: "~/?$", regex: true},
		{path: "/v2/", root: true, want: "~/v2/?$", regex: true},
	}
	for _, tc := range cases {
		got, regex := specPathToKong(tc.path, tc.root)
		if got != tc.want || regex != tc.regex {
			t.Errorf("specPathToKong(%q, %v) = %q, %v; want %q, %v", tc.path, tc.root, got, regex, tc.want, tc.regex)
		}
	}
}

func TestSpecServerPath(t *testing.T) {
	cases := map[string]string{
		"https://api.example.com/v2":   "/v2",
		"//api.example.com/v2":         "/v2",
		"api.example.com/v2":           "/v2",
		"/internal":                    "/internal",
		"https://api.example.com":      "",
		"https://{env}.example.com/v1": "",
		"":                             "",
	}
	for raw, want := range cases {
		if got := serverPath(raw); got != want {
			t.Errorf("serverPath(%q) = %q; want %q", raw, got, want)
		}
	}
}

func TestBuildSpecRoutes(t *testing.T) {
	doc, err := parseSpecDocument(sampleOpenAPI)
	if err != nil {
		t.Fatal(err)
	}
	routes, warnings := buildSpecRoutes(doc, "PetStore")
	want := []specRoute{
		{Name: "petstore-v2", Methods: []string{"GET"}, SourcePath: "/", Path: "~/v2/?$", Regex: true},
		{Name: "petstore-v2-pets", Methods: []string{"GET", "POST"}, SourcePath: "/pets", Path: "/v2/pets"},
		{Name: "petstore-v2-pets-petid", Methods: []string{"DELETE", "GET"}, SourcePath: "/pets/{petId}", Path: "~/v2/pets/[^/]+$", Regex: true},
	}
	if len(routes) != len(want) {
		t.Fatalf("routes = %+v", routes)
	}
	for i := range want {
		if !reflect.DeepEqual(routes[i], want[i]) {
			t.Errorf("route %d = %+v; want %+v", i, routes[i], want[i])
		}
	}
	wantWarnings := []model.OpenAPIWarning{{Code: "path_ref", Path: "/legacy"}, {Code: "no_operations", Path: "/noop"}}
	if len(warnings) != len(wantWarnings) {
		t.Fatalf("warnings = %+v", warnings)
	}
	for i := range wantWarnings {
		if warnings[i] != wantWarnings[i] {
			t.Errorf("warning %d = %+v; want %+v", i, warnings[i], wantWarnings[i])
		}
	}

	doc, err = parseSpecDocument(sampleSwagger)
	if err != nil {
		t.Fatal(err)
	}
	routes, warnings = buildSpecRoutes(doc, "files")
	if len(warnings) != 0 || len(routes) != 2 {
		t.Fatalf("swagger routes = %+v warnings = %+v", routes, warnings)
	}
	if routes[0].Path != "/api/v1/files" || routes[0].Methods[0] != "POST" || routes[0].Regex {
		t.Errorf("swagger /files = %+v", routes[0])
	}
	if routes[1].Path != "~/api/v1/files/[^/]+$" || len(routes[1].Methods) != 2 || !routes[1].Regex {
		t.Errorf("swagger /files/{fileId} = %+v", routes[1])
	}
}

func TestSpecRouteNames(t *testing.T) {
	cases := map[string]string{
		"api//users/{id}":                 "api-users-id",
		"API/V1.Users/{userId}":           "api-v1-users-userid",
		"中文/":                             "root",
		"svc/" + strings.Repeat("a/", 40): "svc-" + strings.Repeat("a-", 29) + "a",
	}
	for path, want := range cases {
		if got := specRouteName(path); got != want {
			t.Errorf("specRouteName(%q) = %q; want %q", path, got, want)
		}
		if got := specRouteName(path); len(got) > specRouteNameMax {
			t.Errorf("specRouteName(%q) = %q is longer than %d", path, got, specRouteNameMax)
		}
	}

	doc, err := parseSpecDocument(`{"openapi":"3.0.0","paths":{"/A":{"get":{}},"/a":{"get":{}},"/b_1":{"get":{}},"/b-1":{"get":{}}}}`)
	if err != nil {
		t.Fatal(err)
	}
	routes, _ := buildSpecRoutes(doc, "svc")
	names := make([]string, 0, len(routes))
	for _, route := range routes {
		names = append(names, route.Name)
	}
	if strings.Join(names, ",") != "svc-a,svc-a-2,svc-b-1,svc-b_1" {
		t.Fatalf("names = %v", names)
	}
}

func TestPreviewOpenAPIImportStatuses(t *testing.T) {
	store := seededStore(t, "t1", "s1", "petstore", "dev")
	routes := routeAdapter{store}
	for _, rt := range []model.Route{
		{TenantID: "t1", ServiceID: "s1", Name: "petstore-v2-pets", Paths: `["/v2/pets"]`, Methods: `["POST","GET"]`, Environment: "dev", StripPath: false},
		{TenantID: "t1", ServiceID: "s1", Name: "petstore-v2-pets-petid", Paths: `["/v2/pet/{petId}"]`, Methods: `["GET"]`, Environment: "dev", StripPath: true},
	} {
		if err := routes.Create(context.Background(), &rt); err != nil {
			t.Fatal(err)
		}
	}
	gw := NewGatewayService(store, routes, pluginAdapter{store}, store, nil)
	cfg := NewConfigService(gw, &memConfigs{})

	plan, err := cfg.PreviewOpenAPIImport(context.Background(), "t1", "s1", "dev", sampleOpenAPI)
	if err != nil {
		t.Fatal(err)
	}
	if plan.ServiceName != "petstore" || plan.Environment != "dev" || plan.SpecType != "openapi" {
		t.Fatalf("plan = %+v", plan)
	}
	if plan.Creates != 1 || plan.Updates != 1 || plan.Unchanged != 1 {
		t.Fatalf("counts = %d %d %d", plan.Creates, plan.Updates, plan.Unchanged)
	}
	statuses := map[string]string{}
	for _, row := range plan.Routes {
		statuses[row.Name] = row.Status
	}
	if statuses["petstore-v2"] != specStatusCreate || statuses["petstore-v2-pets"] != specStatusUnchanged || statuses["petstore-v2-pets-petid"] != specStatusUpdate {
		t.Fatalf("statuses = %v", statuses)
	}

	if _, err := cfg.PreviewOpenAPIImport(context.Background(), "", "s1", "dev", sampleOpenAPI); !errors.Is(err, ErrInvalid) {
		t.Fatalf("missing tenant err = %v", err)
	}
	if _, err := cfg.PreviewOpenAPIImport(context.Background(), "t1", "", "dev", sampleOpenAPI); !errors.Is(err, ErrInvalid) {
		t.Fatalf("missing service err = %v", err)
	}
	if _, err := cfg.PreviewOpenAPIImport(context.Background(), "t1", "s1", "prod", sampleOpenAPI); !errors.Is(err, ErrInvalid) {
		t.Fatalf("environment mismatch err = %v", err)
	}
	if _, err := cfg.PreviewOpenAPIImport(context.Background(), "t1", "s1", "dev", "{\"openapi\":\"3.0.0\",\"paths\":{\"/x\":{\"get\":{}}}}"); err != nil {
		t.Fatalf("unknown document rejected: %v", err)
	}

	if err := store.Create(context.Background(), &model.Service{ID: "s2", TenantID: "t2", Name: "other", Host: "example.com", Protocol: "http", Port: 80, Path: "/", Environment: "dev"}); err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.PreviewOpenAPIImport(context.Background(), "t1", "s2", "dev", sampleOpenAPI); !errors.Is(err, ErrForbidden) {
		t.Fatalf("foreign service err = %v", err)
	}
}

func TestImportOpenAPICreatesSelectedRoutes(t *testing.T) {
	store := seededStore(t, "t1", "s1", "petstore", "dev")
	routes := countingRoutes{routeAdapter{store}}
	fake := newKongStub(t)
	gw := NewGatewayService(store, routes, pluginAdapter{store}, store, fake.gateway())
	gw.SetTenantReader(quotaTenants{quota: 50})
	auditLog := &memAudit{}
	gw.SetAuditor(NewAuditService(auditLog))
	cfg := NewConfigService(gw, &memConfigs{})
	cfg.SetAuditor(NewAuditService(auditLog))
	ctx := context.Background()

	result, err := cfg.ImportOpenAPI(ctx, "t1", "s1", "dev", sampleOpenAPI, []string{"petstore-v2", "petstore-v2-pets"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Creates != 2 || result.Updates != 0 || result.Skipped != 1 {
		t.Fatalf("result = %+v", result)
	}
	created, err := routes.List(ctx, "t1", "dev")
	if err != nil {
		t.Fatal(err)
	}
	if len(created) != 2 {
		t.Fatalf("stored routes = %+v", created)
	}
	for _, rt := range created {
		if rt.KongID == "" || rt.StripPath || rt.Status != "active" {
			t.Errorf("route = %+v", rt)
		}
	}
	writes := fake.writes("/services/kong-svc-s1/routes")
	if len(writes) != 2 {
		t.Fatalf("kong route writes = %+v", writes)
	}
	for _, call := range writes {
		if call.Body["strip_path"] != false {
			t.Errorf("strip_path sent to kong = %v", call.Body["strip_path"])
		}
	}
	if len(auditLog.items) == 0 || auditLog.items[len(auditLog.items)-1].Action != "route.import_openapi" {
		t.Fatalf("audit = %+v", auditLog.items)
	}

	// Re-importing the same document is a no-op and selecting nothing to change is an error.
	plan, err := cfg.PreviewOpenAPIImport(ctx, "t1", "s1", "dev", sampleOpenAPI)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Unchanged != 2 || plan.Creates != 1 {
		t.Fatalf("second preview = %+v", plan.Routes)
	}
	if _, err := cfg.ImportOpenAPI(ctx, "t1", "s1", "dev", sampleOpenAPI, []string{"petstore-v2", "petstore-v2-pets"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("nothing selected err = %v", err)
	}
	if len(fake.writes("/services/kong-svc-s1/routes")) != 2 {
		t.Fatalf("a rejected import still wrote to kong: %+v", fake.writes("/services/"))
	}

	// An empty selection imports every route that still changes.
	result, err = cfg.ImportOpenAPI(ctx, "t1", "s1", "dev", sampleOpenAPI, nil)
	if err != nil || result.Creates != 1 {
		t.Fatalf("import remaining = %+v, %v", result, err)
	}
	if got := len(fake.writes("/services/kong-svc-s1/routes")); got != 3 {
		t.Fatalf("kong route writes = %d", got)
	}
}

func TestImportOpenAPIUpdatesChangedRoute(t *testing.T) {
	store := seededStore(t, "t1", "s1", "petstore", "dev")
	routes := countingRoutes{routeAdapter{store}}
	existing := model.Route{TenantID: "t1", ServiceID: "s1", Name: "petstore-v2-pets", Paths: `["/v2/pets"]`, Methods: `["GET"]`, Environment: "dev", Status: "active", KongID: "kong-old"}
	if err := routes.Create(context.Background(), &existing); err != nil {
		t.Fatal(err)
	}
	fake := newKongStub(t)
	// The Kong route was created by an older release that left no ownership tags.
	fake.objects["kong-old"] = nil
	gw := NewGatewayService(store, routes, pluginAdapter{store}, store, fake.gateway())
	cfg := NewConfigService(gw, &memConfigs{})

	result, err := cfg.ImportOpenAPI(context.Background(), "t1", "s1", "dev", sampleOpenAPI, []string{"petstore-v2-pets"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Updates != 1 || result.Creates != 0 {
		t.Fatalf("result = %+v", result)
	}
	stored, err := routes.GetByID(context.Background(), existing.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.KongID != "kong-old" {
		t.Fatalf("update created a new kong route: %+v", stored)
	}
	var patched []kongCall
	for _, call := range fake.calls {
		if call.Method == "PATCH" && call.Path == "/routes/kong-old" {
			patched = append(patched, call)
		}
	}
	if len(patched) != 1 {
		t.Fatalf("kong updates = %+v", patched)
	}
}

func TestImportOpenAPIRejectsOverQuota(t *testing.T) {
	store := seededStore(t, "t1", "s1", "petstore", "dev")
	routes := countingRoutes{routeAdapter{store}}
	fake := newKongStub(t)
	gw := NewGatewayService(store, routes, pluginAdapter{store}, store, fake.gateway())
	gw.SetTenantReader(quotaTenants{quota: 2})
	cfg := NewConfigService(gw, &memConfigs{})
	ctx := context.Background()

	plan, err := cfg.PreviewOpenAPIImport(ctx, "t1", "s1", "dev", sampleOpenAPI)
	if err != nil {
		t.Fatal(err)
	}
	if !plan.QuotaExceeded || plan.QuotaLimit != 2 || plan.QuotaUsed != 0 || plan.Creates != 3 {
		t.Fatalf("plan quota = exceeded %v limit %d used %d creates %d", plan.QuotaExceeded, plan.QuotaLimit, plan.QuotaUsed, plan.Creates)
	}
	if _, err := cfg.ImportOpenAPI(ctx, "t1", "s1", "dev", sampleOpenAPI, nil); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "route quota exceeded") {
		t.Fatalf("over quota err = %v", err)
	}
	if len(fake.writes("")) != 0 {
		t.Fatalf("over quota import touched kong: %+v", fake.writes(""))
	}
	if stored, _ := routes.List(ctx, "t1", "dev"); len(stored) != 0 {
		t.Fatalf("over quota import stored routes: %+v", stored)
	}

	// A selection that fits the remaining quota goes through.
	if _, err := cfg.ImportOpenAPI(ctx, "t1", "s1", "dev", sampleOpenAPI, []string{"petstore-v2", "petstore-v2-pets"}); err != nil {
		t.Fatalf("selection within quota: %v", err)
	}
	if _, err := cfg.ImportOpenAPI(ctx, "t1", "s1", "dev", sampleOpenAPI, []string{"petstore-v2-pets-petid"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("selection over remaining quota err = %v", err)
	}
}

func TestPathMatchesRegexRoutes(t *testing.T) {
	cases := []struct {
		route, request string
		want           bool
	}{
		{route: "/users", request: "/users", want: true},
		{route: "/users", request: "/users/1", want: true},
		{route: "/users", request: "/user", want: false},
		{route: "~/users/[^/]+$", request: "/users/1", want: true},
		{route: "~/users/[^/]+$", request: "/users/1/orders", want: false},
		{route: "~/users/[^/]+$", request: "/users", want: false},
		{route: "~/?$", request: "/", want: true},
		{route: "~/?$", request: "//", want: false},
		{route: "~/?$", request: "/x", want: false},
		{route: "~/v2/?$", request: "/v2", want: true},
		{route: "~/v2/?$", request: "/v2/pets", want: false},
		{route: "~/orders/[0-9]+$", request: "/orders/42", want: true},
		{route: "~/orders/[0-9]+$", request: "/orders/x", want: false},
		{route: "~/*", request: "/anything", want: true},
		{route: "~/(bad", request: "/x", want: false},
		{route: "", request: "/", want: false},
	}
	for _, tc := range cases {
		if got := pathMatches(tc.route, tc.request); got != tc.want {
			t.Errorf("pathMatches(%q, %q) = %v; want %v", tc.route, tc.request, got, tc.want)
		}
	}
}

func TestDebugMatchPrefersRegexRouteLikeKong(t *testing.T) {
	debug, err := NewDebugService("http://127.0.0.1:8000", fakeRoutes{items: []model.Route{
		{ID: "r1", TenantID: "t1", ServiceID: "s1", Name: "users", Paths: `["/users"]`, Methods: `["GET","POST"]`, Environment: "dev"},
		{ID: "r2", TenantID: "t1", ServiceID: "s1", Name: "users-id", Paths: `["~/users/[^/]+$"]`, Methods: `["GET","PUT","DELETE"]`, Environment: "dev"},
		{ID: "r3", TenantID: "t1", ServiceID: "s1", Name: "users-id-orders", Paths: `["~/users/[^/]+/orders$"]`, Methods: `["GET"]`, Environment: "dev"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		method, path, want string
	}{
		{method: "GET", path: "/users/1", want: "r2"},
		{method: "GET", path: "/users/1/orders", want: "r3"},
		{method: "PUT", path: "/users/1", want: "r2"},
		{method: "POST", path: "/users/1", want: "r1"},
		{method: "GET", path: "/users", want: "r1"},
		{method: "GET", path: "/users/1/notes", want: "r1"},
		{method: "PATCH", path: "/users/1", want: ""},
		{method: "GET", path: "/orders", want: ""},
	}
	for _, tc := range cases {
		matched, err := debug.match(context.Background(), "t1", "dev", tc.method, tc.path)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if matched != nil {
			got = matched.ID
		}
		if got != tc.want {
			t.Errorf("%s %s matched %q; want %q", tc.method, tc.path, got, tc.want)
		}
	}
}
