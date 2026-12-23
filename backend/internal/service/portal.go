package service

import (
	"context"
	"sort"
	"strings"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

// PortalAPISummary is one catalog entry on the authenticated developer portal.
type PortalAPISummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	Environment string `json:"environment"`
	Version     string `json:"version,omitempty"`
	HasOpenAPI  bool   `json:"has_openapi"`
	DocsSource  string `json:"docs_source"`
}

// PortalEndpoint is one callable path shown to API consumers.
type PortalEndpoint struct {
	Path    string   `json:"path"`
	Methods []string `json:"methods"`
	Source  string   `json:"source"`
}

// PortalCredentialHelp explains how to present a credential. It never includes secrets.
type PortalCredentialHelp struct {
	APIKeyHeader string `json:"api_key_header"`
	APIKeyHint   string `json:"api_key_hint"`
	JWTHeader    string `json:"jwt_header"`
	JWTHint      string `json:"jwt_hint"`
	IssueHint    string `json:"issue_hint"`
}

// PortalAPIDocs is the read-only caller view of one API.
type PortalAPIDocs struct {
	API          model.APICatalog          `json:"api"`
	Version      string                    `json:"version,omitempty"`
	DocsSource   string                    `json:"docs_source"`
	OpenAPI      string                    `json:"openapi,omitempty"`
	SpecType     string                    `json:"spec_type,omitempty"`
	GatewayURL   string                    `json:"gateway_url"`
	Endpoints    []PortalEndpoint          `json:"endpoints"`
	Credential   PortalCredentialHelp      `json:"credential"`
	MappedRoutes []model.APIGatewayMapping `json:"mapped_routes"`
}

func portalCredentialHelp() PortalCredentialHelp {
	return PortalCredentialHelp{
		APIKeyHeader: "apikey",
		APIKeyHint:   "Send the issued API key in the apikey header. The portal never displays the secret.",
		JWTHeader:    "Authorization",
		JWTHint:      "Send a JWT credential as Authorization: Bearer <token>.",
		IssueHint:    "Ask a tenant administrator to issue a credential for your App. Rotate or revoke keys from the credentials page.",
	}
}

// ListPortal returns catalog APIs the authenticated tenant user can read.
func (s *APICatalogService) ListPortal(ctx context.Context, tenantID, env string, allTenants bool) ([]PortalAPISummary, error) {
	var (
		list []model.APICatalog
		err  error
	)
	if allTenants {
		list, err = s.ListAll(ctx, env)
	} else {
		list, err = s.List(ctx, tenantID, env)
	}
	if err != nil {
		return nil, err
	}
	out := make([]PortalAPISummary, 0, len(list))
	for _, item := range list {
		source := "routes"
		if item.HasOpenAPI {
			source = "openapi"
		}
		out = append(out, PortalAPISummary{
			ID: item.ID, Name: item.Name, Slug: item.Slug, Description: item.Description,
			Environment: item.Environment, Version: item.CurrentVersion, HasOpenAPI: item.HasOpenAPI, DocsSource: source,
		})
	}
	return out, nil
}

// GetPortalDocs builds caller docs from definition OpenAPI or the mapped route list.
func (s *APICatalogService) GetPortalDocs(ctx context.Context, catalogID, callerTenant string) (*PortalAPIDocs, error) {
	detail, err := s.Get(ctx, catalogID, callerTenant)
	if err != nil {
		return nil, err
	}
	docs := &PortalAPIDocs{
		API:          detail.APICatalog,
		Version:      detail.CurrentVersion,
		DocsSource:   "routes",
		GatewayURL:   s.proxyURL,
		Endpoints:    []PortalEndpoint{},
		Credential:   portalCredentialHelp(),
		MappedRoutes: detail.Mappings,
	}
	if docs.MappedRoutes == nil {
		docs.MappedRoutes = []model.APIGatewayMapping{}
	}
	definitions, err := s.store.ListDefinitions(ctx, detail.ID)
	if err != nil {
		return nil, err
	}
	if def := pickPortalDefinition(definitions, detail.CurrentVersion); def != nil && strings.TrimSpace(def.OpenAPIDocument) != "" {
		docs.DocsSource = "openapi"
		docs.OpenAPI = def.OpenAPIDocument
		docs.SpecType = def.OpenAPISpecType
		docs.Version = def.Version
		endpoints, err := portalEndpointsFromOpenAPI(def.OpenAPIDocument)
		if err != nil {
			return nil, err
		}
		docs.Endpoints = endpoints
		return docs, nil
	}
	endpoints, err := s.portalEndpointsFromRoutes(ctx, detail.Mappings)
	if err != nil {
		return nil, err
	}
	docs.Endpoints = endpoints
	return docs, nil
}

func pickPortalDefinition(definitions []model.APIDefinition, currentVersion string) *model.APIDefinition {
	var fallback *model.APIDefinition
	for i := range definitions {
		item := definitions[i]
		if strings.TrimSpace(item.OpenAPIDocument) == "" {
			continue
		}
		if currentVersion != "" && item.Version == currentVersion {
			copy := item
			return &copy
		}
		if fallback == nil {
			copy := item
			fallback = &copy
		}
	}
	return fallback
}

func portalEndpointsFromOpenAPI(document string) ([]PortalEndpoint, error) {
	spec, err := parseSpecDocument(document)
	if err != nil {
		return nil, err
	}
	base := spec.basePath()
	paths := make([]string, 0, len(spec.Paths))
	for path := range spec.Paths {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	out := make([]PortalEndpoint, 0, len(paths))
	for _, path := range paths {
		operations := spec.Paths[path]
		methods := make([]string, 0)
		for method := range operations {
			if specMethods[method] {
				methods = append(methods, strings.ToUpper(method))
			}
		}
		if len(methods) == 0 {
			continue
		}
		sort.Strings(methods)
		out = append(out, PortalEndpoint{Path: specPath(base + specPath(path)), Methods: methods, Source: "openapi"})
	}
	return out, nil
}

func (s *APICatalogService) portalEndpointsFromRoutes(ctx context.Context, mappings []model.APIGatewayMapping) ([]PortalEndpoint, error) {
	out := make([]PortalEndpoint, 0)
	seen := map[string]bool{}
	for _, mapping := range mappings {
		if mapping.RouteID == "" || s.routes == nil {
			continue
		}
		route, err := s.routes.GetByID(ctx, mapping.RouteID)
		if err != nil {
			continue
		}
		paths, err := decodeList(route.Paths)
		if err != nil {
			return nil, err
		}
		methods, err := decodeList(route.Methods)
		if err != nil {
			return nil, err
		}
		if len(methods) == 0 {
			methods = []string{"GET"}
		}
		if len(paths) == 0 {
			paths = []string{route.Name}
		}
		for _, path := range paths {
			key := path + "|" + strings.Join(methods, ",")
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, PortalEndpoint{Path: path, Methods: methods, Source: "route"})
		}
	}
	return out, nil
}
