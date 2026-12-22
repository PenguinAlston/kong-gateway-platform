package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

const (
	// specRegexPrefix marks a Kong route path as a regular expression. Kong only
	// accepts a regex that starts right after the prefix with a slash.
	specRegexPrefix  = "~/"
	specRouteNameMax = 64

	specStatusCreate    = "create"
	specStatusUpdate    = "update"
	specStatusUnchanged = "unchanged"
)

var specMethods = map[string]bool{
	"get": true, "put": true, "post": true, "delete": true,
	"options": true, "head": true, "patch": true, "trace": true,
}

// specDocument is the part of a Swagger 2.0 or OpenAPI 3 document the import reads.
type specDocument struct {
	Swagger any `json:"swagger"`
	OpenAPI any `json:"openapi"`
	Info    struct {
		Title   string `json:"title"`
		Version string `json:"version"`
	} `json:"info"`
	Host     string `json:"host"`
	BasePath string `json:"basePath"`
	Servers  []struct {
		URL string `json:"url"`
	} `json:"servers"`
	Paths map[string]map[string]json.RawMessage `json:"paths"`
}

// specRoute is one document path prepared for one service.
type specRoute struct {
	Name       string
	Methods    []string
	SourcePath string
	Path       string
	Regex      bool
}

// PreviewOpenAPIImport maps a Swagger / OpenAPI document onto the routes of one
// service without writing anything.
func (s *ConfigService) PreviewOpenAPIImport(ctx context.Context, tenantID, serviceID, env, document string) (model.OpenAPIImportPlan, error) {
	plan := model.OpenAPIImportPlan{Routes: []model.OpenAPIRoutePlan{}, Warnings: []model.OpenAPIWarning{}}
	svc, doc, routes, warnings, err := s.openAPISource(ctx, tenantID, serviceID, env, document)
	if err != nil {
		return plan, err
	}
	plan.Title = doc.Info.Title
	plan.Version = doc.Info.Version
	plan.SpecType = doc.specType()
	plan.BasePath = doc.basePath()
	plan.UpstreamHint = doc.upstreamHint()
	plan.ServiceID = svc.ID
	plan.ServiceName = svc.Name
	plan.Environment = svc.Environment

	existing, err := s.gateway.ListRoutes(ctx, tenantID, svc.Environment)
	if err != nil {
		return plan, err
	}
	byName := make(map[string]model.Route, len(existing))
	pathOwners := map[string]string{}
	for _, rt := range existing {
		byName[rt.Name] = rt
		paths, err := decodeList(rt.Paths)
		if err != nil {
			return plan, err
		}
		for _, path := range paths {
			pathOwners[path] = rt.Name
		}
	}
	for _, candidate := range routes {
		row := model.OpenAPIRoutePlan{
			Name: candidate.Name, Methods: candidate.Methods, SourcePath: candidate.SourcePath,
			Paths: []string{candidate.Path}, Regex: candidate.Regex, Status: specStatusCreate,
		}
		if current, ok := byName[candidate.Name]; ok {
			row.ExistingID = current.ID
			row.Status = specStatusUpdate
			same, err := sameRouteShape(&current, svc.ID, row.Paths, row.Methods)
			if err != nil {
				return plan, err
			}
			if same {
				row.Status = specStatusUnchanged
			} else if owner, err := s.gateway.services.GetByID(ctx, current.ServiceID); err == nil {
				row.ExistingService = owner.Name
			}
		}
		if owner := pathOwners[candidate.Path]; owner != "" && owner != candidate.Name {
			warnings = append(warnings, model.OpenAPIWarning{Code: "path_overlap", Path: candidate.Path, Route: owner})
		}
		switch row.Status {
		case specStatusCreate:
			plan.Creates++
		case specStatusUpdate:
			plan.Updates++
		default:
			plan.Unchanged++
		}
		plan.Routes = append(plan.Routes, row)
	}
	plan.Warnings = warnings

	limit, used, err := s.gateway.RouteQuota(ctx, tenantID)
	if err != nil {
		return plan, err
	}
	plan.QuotaLimit, plan.QuotaUsed = limit, used
	plan.QuotaExceeded = limit > 0 && used+plan.Creates > limit
	return plan, nil
}

// ImportOpenAPI creates or updates the selected routes of a document on one
// service. An empty selection imports every route that would change. The route
// quota is checked before the first write so an oversized document is never
// left half applied.
func (s *ConfigService) ImportOpenAPI(ctx context.Context, tenantID, serviceID, env, document string, selected []string) (model.OpenAPIImportResult, error) {
	result := model.OpenAPIImportResult{Routes: []string{}}
	plan, err := s.PreviewOpenAPIImport(ctx, tenantID, serviceID, env, document)
	if err != nil {
		return result, err
	}
	picked := make(map[string]bool, len(selected))
	for _, name := range selected {
		picked[name] = true
	}
	apply := deckApply{}
	creates := 0
	for i := range plan.Routes {
		row := plan.Routes[i]
		if row.Status == specStatusUnchanged || (len(picked) > 0 && !picked[row.Name]) {
			continue
		}
		if row.Status == specStatusCreate {
			creates++
		}
		apply.routes = append(apply.routes, deckRouteOp{
			action: row.Status, serviceName: plan.ServiceName, paths: row.Paths, methods: row.Methods,
			route: model.Route{ID: row.ExistingID, Name: row.Name, StripPath: false},
		})
	}
	if len(apply.routes) == 0 {
		return result, fmt.Errorf("%w: no routes selected", ErrInvalid)
	}
	if plan.QuotaLimit > 0 && plan.QuotaUsed+creates > plan.QuotaLimit {
		return result, fmt.Errorf("%w: route quota exceeded (%d used, %d allowed, %d to create)", ErrInvalid, plan.QuotaUsed, plan.QuotaLimit, creates)
	}
	if err := s.applyDeck(ctx, tenantID, plan.Environment, apply); err != nil {
		return result, err
	}
	for _, op := range apply.routes {
		result.Routes = append(result.Routes, op.route.Name)
		if op.action == specStatusCreate {
			result.Creates++
		} else {
			result.Updates++
		}
	}
	result.Skipped = len(plan.Routes) - len(apply.routes)
	if err := recordChange(ctx, s.auditor, "route.import_openapi", "service", plan.ServiceID, tenantID, nil, map[string]any{
		"title": plan.Title, "version": plan.Version, "service": plan.ServiceName,
		"creates": result.Creates, "updates": result.Updates, "routes": result.Routes,
	}); err != nil {
		return result, err
	}
	return result, nil
}

// openAPISource resolves the target service and maps the document onto it.
func (s *ConfigService) openAPISource(ctx context.Context, tenantID, serviceID, env, document string) (*model.Service, *specDocument, []specRoute, []model.OpenAPIWarning, error) {
	if tenantID == "" {
		return nil, nil, nil, nil, fmt.Errorf("%w: tenant_id is required", ErrInvalid)
	}
	if serviceID == "" {
		return nil, nil, nil, nil, fmt.Errorf("%w: service_id is required", ErrInvalid)
	}
	svc, err := s.gateway.GetService(ctx, serviceID, tenantID)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if svc.TenantID != tenantID {
		return nil, nil, nil, nil, ErrForbidden
	}
	if strings.TrimSpace(env) != "" {
		env, err = NormalizeEnv(env)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		if env != svc.Environment {
			return nil, nil, nil, nil, fmt.Errorf("%w: service %s belongs to the %s environment", ErrInvalid, svc.Name, svc.Environment)
		}
	}
	doc, err := parseSpecDocument(document)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	routes, warnings := buildSpecRoutes(doc, svc.Name)
	if len(routes) == 0 {
		return nil, nil, nil, nil, fmt.Errorf("%w: document has no importable paths", ErrInvalid)
	}
	return svc, doc, routes, warnings, nil
}

// sameRouteShape reports whether an existing route already carries what the
// import would write, so re-importing an unchanged document is a no-op.
func sameRouteShape(current *model.Route, serviceID string, paths, methods []string) (bool, error) {
	if current.ServiceID != serviceID || current.StripPath {
		return false, nil
	}
	currentPaths, err := decodeList(current.Paths)
	if err != nil {
		return false, err
	}
	if len(currentPaths) != len(paths) {
		return false, nil
	}
	for i := range paths {
		if currentPaths[i] != paths[i] {
			return false, nil
		}
	}
	currentMethods, err := decodeList(current.Methods)
	if err != nil {
		return false, err
	}
	if len(currentMethods) != len(methods) {
		return false, nil
	}
	for _, method := range methods {
		if !containsFold(currentMethods, method) {
			return false, nil
		}
	}
	return true, nil
}

// parseSpecDocument accepts JSON or YAML and keeps only the fields the import
// reads, so unrelated schema errors in the document cannot break an import.
func parseSpecDocument(raw string) (*specDocument, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return nil, fmt.Errorf("%w: document is empty", ErrInvalid)
	}
	var generic any
	if json.Valid([]byte(text)) {
		if err := json.Unmarshal([]byte(text), &generic); err != nil {
			return nil, fmt.Errorf("%w: invalid json: %v", ErrInvalid, err)
		}
	} else if err := yaml.Unmarshal([]byte(text), &generic); err != nil {
		return nil, fmt.Errorf("%w: invalid yaml: %v", ErrInvalid, err)
	}
	normalized, err := json.Marshal(generic)
	if err != nil {
		return nil, fmt.Errorf("%w: document is not a mapping: %v", ErrInvalid, err)
	}
	var doc specDocument
	if err := json.Unmarshal(normalized, &doc); err != nil {
		return nil, fmt.Errorf("%w: unsupported document structure: %v", ErrInvalid, err)
	}
	if doc.specType() == "" {
		return nil, fmt.Errorf("%w: document is not a swagger 2.0 or openapi 3 definition", ErrInvalid)
	}
	if len(doc.Paths) == 0 {
		return nil, fmt.Errorf("%w: document has no paths", ErrInvalid)
	}
	return &doc, nil
}

func (d *specDocument) specType() string {
	switch {
	case strings.HasPrefix(specVersion(d.Swagger), "2."):
		return "swagger"
	case strings.HasPrefix(specVersion(d.OpenAPI), "3."):
		return "openapi"
	}
	return ""
}

// specVersion reads a version field that sloppy generators emit as a bare
// number: a whole number stands for the ".0" release of that major version.
func specVersion(field any) string {
	switch value := field.(type) {
	case string:
		return value
	case float64:
		if value == math.Trunc(value) {
			return strconv.FormatInt(int64(value), 10) + ".0"
		}
		return strconv.FormatFloat(value, 'f', -1, 64)
	}
	return ""
}

// basePath returns the prefix every operation of the document is served under.
func (d *specDocument) basePath() string {
	if d.specType() == "swagger" {
		return strings.TrimRight(specPath(d.BasePath), "/")
	}
	if len(d.Servers) == 0 {
		return ""
	}
	return strings.TrimRight(serverPath(d.Servers[0].URL), "/")
}

// upstreamHint names the host the document describes. It is only shown in the
// preview; routes are imported onto the service the caller selected.
func (d *specDocument) upstreamHint() string {
	if d.specType() == "swagger" {
		return d.Host
	}
	if len(d.Servers) == 0 {
		return ""
	}
	return d.Servers[0].URL
}

// serverPath keeps only the path of an OpenAPI server url, which may be a bare
// "/v2", a full url, or the scheme-less "//host/v2" form.
func serverPath(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || (strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//")) {
		return raw
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if parsed.Host == "" {
		if relative, relErr := url.Parse("//" + raw); relErr == nil {
			parsed = relative
		}
	}
	return parsed.Path
}

// specPath normalises a document path: no query or fragment, always a leading slash.
func specPath(path string) string {
	path = strings.TrimSpace(path)
	if index := strings.IndexAny(path, "?#"); index >= 0 {
		path = path[:index]
	}
	if path == "" {
		return "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return path
}

// specPathToKong maps one document path onto a Kong route path. Literal paths
// stay plain prefix routes. A path with {param} placeholders, and the root path
// of a document, becomes an anchored regex so it cannot swallow the paths below it.
func specPathToKong(path string, root bool) (string, bool) {
	if root {
		return kongRegex(regexp.QuoteMeta(strings.TrimRight(path, "/")) + "/?$"), true
	}
	path = strings.TrimRight(path, "/")
	segments := strings.Split(path, "/")
	pattern := make([]string, 0, len(segments))
	regex := false
	for _, segment := range segments {
		literal, hasParam := specSegment(segment)
		regex = regex || hasParam
		pattern = append(pattern, literal)
	}
	if !regex {
		return strings.Join(pattern, "/"), false
	}
	return kongRegex(strings.Join(pattern, "/") + "$"), true
}

// kongRegex writes a path regex the way Kong accepts it: the "~/" prefix of the
// route path already supplies the leading slash of the pattern.
func kongRegex(pattern string) string {
	return specRegexPrefix + strings.TrimPrefix(pattern, "/")
}

// specSegment quotes one path segment and replaces every {param} in it with a
// wildcard that matches exactly one segment.
func specSegment(segment string) (string, bool) {
	if !strings.Contains(segment, "{") {
		return regexp.QuoteMeta(segment), false
	}
	var b strings.Builder
	regex := false
	for len(segment) > 0 {
		start := strings.Index(segment, "{")
		if start < 0 {
			b.WriteString(regexp.QuoteMeta(segment))
			break
		}
		end := strings.Index(segment[start:], "}")
		if end < 0 {
			b.WriteString(regexp.QuoteMeta(segment))
			break
		}
		b.WriteString(regexp.QuoteMeta(segment[:start]))
		b.WriteString("[^/]+")
		regex = true
		segment = segment[start+end+1:]
	}
	return b.String(), regex
}

// buildSpecRoutes turns the paths of a document into routes: one route per
// path, with every operation of that path merged into it.
func buildSpecRoutes(doc *specDocument, serviceName string) ([]specRoute, []model.OpenAPIWarning) {
	base := doc.basePath()
	paths := make([]string, 0, len(doc.Paths))
	for path := range doc.Paths {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	routes := make([]specRoute, 0, len(paths))
	warnings := make([]model.OpenAPIWarning, 0)
	taken := map[string]bool{}
	for _, path := range paths {
		source := specPath(path)
		operations := doc.Paths[path]
		if _, isRef := operations["$ref"]; isRef {
			warnings = append(warnings, model.OpenAPIWarning{Code: "path_ref", Path: source})
			continue
		}
		var methods []string
		for method := range operations {
			if specMethods[method] {
				methods = append(methods, strings.ToUpper(method))
			}
		}
		if len(methods) == 0 {
			warnings = append(warnings, model.OpenAPIWarning{Code: "no_operations", Path: source})
			continue
		}
		sort.Strings(methods)
		full := specPath(base + source)
		kongPath, regex := specPathToKong(full, source == "/")
		routes = append(routes, specRoute{
			Name:       uniqueSpecName(specRouteName(serviceName+"/"+full), taken),
			Methods:    methods,
			SourcePath: source,
			Path:       kongPath,
			Regex:      regex,
		})
	}
	return routes, warnings
}

// specRouteName derives a stable, lowercase route name from a path. It carries
// the service name, so the same document path can be imported onto several
// services of a tenant without the routes colliding by name.
func specRouteName(path string) string {
	var b strings.Builder
	for _, r := range path {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r + 'a' - 'A')
		default:
			b.WriteByte('-')
		}
	}
	name := strings.Trim(b.String(), "-")
	for strings.Contains(name, "--") {
		name = strings.ReplaceAll(name, "--", "-")
	}
	if name == "" {
		return "root"
	}
	if len(name) > specRouteNameMax {
		name = strings.TrimRight(name[:specRouteNameMax], "-")
	}
	return name
}

// uniqueSpecName tells two paths that collapse to the same name apart.
func uniqueSpecName(name string, taken map[string]bool) string {
	if !taken[name] {
		taken[name] = true
		return name
	}
	for suffix := 2; ; suffix++ {
		tail := "-" + strconv.Itoa(suffix)
		candidate := name
		if len(candidate)+len(tail) > specRouteNameMax {
			candidate = strings.TrimRight(candidate[:specRouteNameMax-len(tail)], "-")
		}
		candidate += tail
		if !taken[candidate] {
			taken[candidate] = true
			return candidate
		}
	}
}
