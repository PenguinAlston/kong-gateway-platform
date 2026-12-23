package service

import (
	"context"
	"strings"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

func TestPortalDocsFromOpenAPIAndRoutes(t *testing.T) {
	svc, _, _, routes := catalogFixture()
	svc.SetProxyURL("https://gateway.example")
	ctx := context.Background()
	created, err := svc.Create(ctx, &model.APICatalog{TenantID: "t1", Name: "Pet Store", Environment: "dev", Description: "pets"}, &model.APIDefinition{
		Version: "v1", OpenAPIDocument: sampleCatalogOpenAPI,
	})
	if err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListPortal(ctx, "t1", "dev", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].DocsSource != "openapi" {
		t.Fatalf("portal list = %+v", list)
	}
	docs, err := svc.GetPortalDocs(ctx, created.ID, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if docs.DocsSource != "openapi" || !strings.Contains(docs.OpenAPI, "/pets") {
		t.Fatalf("openapi docs = %+v", docs)
	}
	if docs.GatewayURL != "https://gateway.example" {
		t.Fatalf("gateway url = %s", docs.GatewayURL)
	}
	if docs.Credential.APIKeyHeader != "apikey" || strings.Contains(strings.ToLower(docs.Credential.APIKeyHint), "secret-value") {
		t.Fatalf("credential help = %+v", docs.Credential)
	}
	if len(docs.Endpoints) != 1 || docs.Endpoints[0].Path != "/pets" {
		t.Fatalf("endpoints = %+v", docs.Endpoints)
	}

	plain, err := svc.Create(ctx, &model.APICatalog{TenantID: "t1", Name: "Orders", Environment: "dev"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	routes.items[0].Paths = `["/orders"]`
	routes.items[0].Methods = `["GET","POST"]`
	if _, err := svc.CreateMapping(ctx, plain.ID, "t1", &model.APIGatewayMapping{ServiceID: "s1", RouteID: "r1"}); err != nil {
		t.Fatal(err)
	}
	routeDocs, err := svc.GetPortalDocs(ctx, plain.ID, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if routeDocs.DocsSource != "routes" || len(routeDocs.Endpoints) != 1 || routeDocs.Endpoints[0].Path != "/orders" {
		t.Fatalf("route docs = %+v", routeDocs)
	}
	if _, err := svc.GetPortalDocs(ctx, created.ID, "t2"); err == nil {
		t.Fatal("expected tenant isolation error")
	}
}
