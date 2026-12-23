package service

import (
	"context"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

func TestRollbackRejectsUndeployedSnapshot(t *testing.T) {
	catalog := &memDB{}
	fake := newFakeKong()
	mcp := newTestMCP(t, &memMCP{}, catalog, fake)
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, mcp.kong)
	cfg := NewConfigService(gw, &memConfigs{})
	cfg.SetDeployments(&memDeployments{})

	created := &model.Service{TenantID: "t1", Name: "api", Host: "a.example", Protocol: "http", Port: 80, Path: "/", Environment: "dev"}
	if err := gw.CreateService(context.Background(), created); err != nil {
		t.Fatal(err)
	}
	published, err := cfg.Publish(context.Background(), "t1", "dev", "user-1", "snapshot only")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.PreviewRollback(context.Background(), "t1", published.ID); err == nil {
		t.Fatal("expected preview of an undeployed snapshot to fail")
	}
	if _, err := cfg.Rollback(context.Background(), "t1", published.ID, "user-1"); err == nil {
		t.Fatal("expected rollback of an undeployed snapshot to fail")
	}
}

func TestPromoteStagingCreatesRevisionAndDeployment(t *testing.T) {
	catalog := &memDB{}
	store := &memMCP{}
	fake := newFakeKong()
	mcp := newTestMCP(t, store, catalog, fake)
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, mcp.kong)
	gw.SetMCP(mcp)
	cfg := NewConfigService(gw, &memConfigs{})
	jobs := &memDeployments{}
	cfg.SetDeployments(jobs)
	mcp.SetDeployedCatalog(cfg)

	created := &model.Service{TenantID: "t1", Name: "api", Host: "dev.internal", Protocol: "http", Port: 80, Path: "/", Environment: "dev"}
	if err := gw.CreateService(context.Background(), created); err != nil {
		t.Fatal(err)
	}
	preview, err := gw.PreviewSync(context.Background(), "t1", "dev", "staging", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Added) == 0 {
		t.Fatalf("preview = %+v", preview)
	}
	result, err := cfg.PromoteEnvironment(context.Background(), "t1", "dev", "staging", "user-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Revision == nil || result.Deployment == nil {
		t.Fatalf("promote result = %+v", result)
	}
	if result.Deployment.Status != model.DeploymentStatusSucceeded || result.Deployment.Environment != "staging" {
		t.Fatalf("deployment = %+v", result.Deployment)
	}
	if result.Deployment.RevisionID != result.Revision.ID {
		t.Fatalf("revision not recorded: %+v", result.Deployment)
	}
	staging, err := catalog.List(context.Background(), "t1", "staging")
	if err != nil {
		t.Fatal(err)
	}
	if len(staging) != 1 || staging[0].Host != "dev.internal" || staging[0].KongID == "" {
		t.Fatalf("staging services = %+v", staging)
	}
}

func TestPromoteProdWritesDesiredStateAndDeploys(t *testing.T) {
	catalog := &memDB{}
	fake := newFakeKong()
	mcp := newTestMCP(t, &memMCP{}, catalog, fake)
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, mcp.kong)
	cfg := NewConfigService(gw, &memConfigs{})
	cfg.SetDeployments(&memDeployments{})

	if err := catalog.Create(context.Background(), &model.Service{
		ID: "s-dev", TenantID: "t1", Name: "api", Protocol: "http", Host: "dev.internal", Port: 8080,
		Path: "/", Status: "active", Environment: "dev", KongID: "kong-dev",
	}); err != nil {
		t.Fatal(err)
	}
	if err := catalog.Create(context.Background(), &model.Service{
		ID: "s-prod", TenantID: "t1", Name: "api", Protocol: "http", Host: "prod.internal", Port: 443,
		Path: "/", Status: "active", Environment: "prod",
	}); err != nil {
		t.Fatal(err)
	}

	kept, err := gw.PreviewSync(context.Background(), "t1", "dev", "prod", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept.UpstreamOverrides) != 1 || kept.UpstreamOverrides[0].Action != "skipped" {
		t.Fatalf("preview upstream = %+v", kept.UpstreamOverrides)
	}

	overrides := []model.UpstreamOverride{{Service: "api", Host: "prod-gw.internal", Port: 8443}}
	result, err := cfg.PromoteEnvironment(context.Background(), "t1", "dev", "prod", "user-1", overrides)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "deployed" || result.Revision == nil || result.Deployment == nil {
		t.Fatalf("promote result = %+v", result)
	}
	if result.Deployment.Status != model.DeploymentStatusSucceeded {
		t.Fatalf("deployment = %+v", result.Deployment)
	}
	if !result.Verify.OK {
		t.Fatalf("verify = %+v", result.Verify)
	}
	prod, err := catalog.GetByID(context.Background(), "s-prod")
	if err != nil {
		t.Fatal(err)
	}
	if prod.Host != "prod-gw.internal" || prod.Port != 8443 || prod.KongID == "" {
		t.Fatalf("prod service = %+v", prod)
	}
}

func TestPromoteProdApprovalLeavesPendingDeployment(t *testing.T) {
	cfg, catalog, fake, jobs, _ := setupProdDeploy(t)
	release := newMemRelease()
	cfg.SetRelease(release)
	if _, err := cfg.UpdatePolicy(context.Background(), "t1", "admin-1", "tenant_admin", true, false); err != nil {
		t.Fatal(err)
	}

	if err := cfg.gateway.CreateService(context.Background(), &model.Service{
		TenantID: "t1", Name: "api", Host: "dev.internal", Protocol: "http", Port: 80, Path: "/", Environment: "dev",
	}); err != nil {
		t.Fatal(err)
	}
	result, err := cfg.PromoteEnvironment(context.Background(), "t1", "dev", "prod", "user-1", []model.UpstreamOverride{
		{Service: "api", Host: "prod.internal", Port: 443},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "pending_deploy" || !result.DeployRequired || !result.ApprovalRequired {
		t.Fatalf("pending promote = %+v", result)
	}
	if result.Revision == nil || result.Deployment == nil || result.Deployment.Status != model.DeploymentStatusPending {
		t.Fatalf("pending deployment = %+v", result)
	}
	prod, err := catalog.List(context.Background(), "t1", "prod")
	if err != nil {
		t.Fatal(err)
	}
	if len(prod) != 1 || prod[0].Host != "prod.internal" || prod[0].KongID != "" {
		t.Fatalf("prod desired state = %+v", prod)
	}
	fake.mu.Lock()
	kongCount := len(fake.services)
	fake.mu.Unlock()
	if kongCount != 1 {
		t.Fatalf("prod promotion pushed kong before deploy: %d", kongCount)
	}

	if _, err := cfg.Deploy(context.Background(), "t1", "prod", "user-1", "too soon"); err == nil {
		t.Fatal("expected prod deploy to require approval")
	}
	approval, err := cfg.RequestApproval(context.Background(), "t1", "prod", "user-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.Approve(context.Background(), "t1", approval.ID, "user-2"); err != nil {
		t.Fatal(err)
	}
	deployed, err := cfg.Deploy(context.Background(), "t1", "prod", "user-2", "approved promote")
	if err != nil {
		t.Fatal(err)
	}
	if deployed.Deployment == nil || deployed.Deployment.ID != result.Deployment.ID {
		t.Fatalf("deploy should resume pending promotion job: %+v", deployed.Deployment)
	}
	if deployed.Deployment.Status != model.DeploymentStatusSucceeded {
		t.Fatalf("resumed deployment = %+v", deployed.Deployment)
	}
	list, err := jobs.List(context.Background(), "t1", "prod")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("expected one prod deployment, got %+v", list)
	}
}
