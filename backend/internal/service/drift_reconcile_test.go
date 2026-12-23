package service

import (
	"context"
	"errors"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

func TestDetectDriftReportsMismatchAndForeignObjects(t *testing.T) {
	cfg, catalog, fake, _, mcp := setupProdDeploy(t)
	svc := &model.Service{TenantID: "t1", Name: "api", Host: "prod.example", Environment: "prod"}
	if err := cfg.gateway.CreateService(context.Background(), svc); err != nil {
		t.Fatal(err)
	}
	server := &model.MCPServer{
		TenantID: "t1", Name: "Docs", Slug: "docs", Mode: "proxy", Env: "prod",
		UpstreamURL: "http://mcp.internal:8081", AuthType: "none",
	}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.Deploy(context.Background(), "t1", "prod", "user-1", "baseline"); err != nil {
		t.Fatal(err)
	}
	got, err := catalog.GetByID(context.Background(), svc.ID)
	if err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	live := fake.services[got.KongID]
	live.Host = "tampered.example"
	fake.services[got.KongID] = live
	fake.services["foreign-1"] = kong.Service{ID: "foreign-1", Name: "manual", Host: "foreign.example"}
	fake.services["other-tenant"] = kong.Service{
		ID: "other-tenant", Name: "t2-api", Host: "t2.example",
		Tags: []string{"kgp", "tenant:t2", "env:prod", "rid:svc-t2"},
	}
	fake.mu.Unlock()

	report, err := cfg.DetectDrift(context.Background(), "t1", "prod")
	if err != nil {
		t.Fatal(err)
	}
	if report.InSync {
		t.Fatal("expected drift after kong host change")
	}
	if report.RevisionID == "" || report.ClusterID == "" {
		t.Fatalf("report missing revision or cluster: %+v", report)
	}
	if len(report.Mismatched) == 0 {
		t.Fatalf("expected host mismatch, report=%+v", report)
	}
	if len(report.Foreign) != 1 || report.Foreign[0].KongID != "foreign-1" {
		t.Fatalf("foreign = %+v", report.Foreign)
	}
	for _, item := range report.Extra {
		if item.KongID == "other-tenant" {
			t.Fatal("tenant scope leaked another tenant object")
		}
	}
	fake.mu.Lock()
	_, stillThere := fake.services["foreign-1"]
	fake.mu.Unlock()
	if !stillThere {
		t.Fatal("drift report deleted a foreign object")
	}
}

func TestDetectDriftRequiresTenant(t *testing.T) {
	cfg, _, _, _, _ := setupProdDeploy(t)
	if _, err := cfg.DetectDrift(context.Background(), "", "prod"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v", err)
	}
}

func TestReconcileRestoresLastSuccessfulRevision(t *testing.T) {
	cfg, catalog, fake, jobs, mcp := setupProdDeploy(t)
	audit := &memAuditor{}
	cfg.SetAuditor(audit)
	svc := &model.Service{TenantID: "t1", Name: "api", Host: "prod.example", Environment: "prod"}
	if err := cfg.gateway.CreateService(context.Background(), svc); err != nil {
		t.Fatal(err)
	}
	server := &model.MCPServer{
		TenantID: "t1", Name: "Docs", Slug: "docs", Mode: "proxy", Env: "prod",
		UpstreamURL: "http://mcp.internal:8081", AuthType: "none",
	}
	if err := mcp.CreateServer(context.Background(), server); err != nil {
		t.Fatal(err)
	}
	deployed, err := cfg.Deploy(context.Background(), "t1", "prod", "user-1", "baseline")
	if err != nil {
		t.Fatal(err)
	}
	got, err := catalog.GetByID(context.Background(), svc.ID)
	if err != nil {
		t.Fatal(err)
	}
	got.Host = "draft.example"
	if err := catalog.Update(context.Background(), got); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	live := fake.services[got.KongID]
	live.Host = "tampered.example"
	fake.services[got.KongID] = live
	fake.services["foreign-1"] = kong.Service{ID: "foreign-1", Name: "manual", Host: "foreign.example"}
	fake.services["owned-extra"] = kong.Service{
		ID: "owned-extra", Name: "extra", Host: "extra.example",
		Tags: []string{"kgp", "tenant:t1", "env:prod", "rid:extra-1"},
	}
	fake.mu.Unlock()

	result, err := cfg.ReconcileCluster(context.Background(), "t1", "prod", "user-1")
	if err != nil {
		t.Fatal(err)
	}
	if result.Deployment == nil || result.Deployment.Action != model.DeploymentActionReconcile || result.Deployment.Status != model.DeploymentStatusSucceeded {
		t.Fatalf("reconcile deployment = %+v", result.Deployment)
	}
	if result.Revision == nil || result.Revision.ID != deployed.Revision.ID {
		t.Fatalf("reconcile revision = %+v", result.Revision)
	}
	if !result.Verify.OK {
		t.Fatalf("verify = %+v", result.Verify)
	}
	fake.mu.Lock()
	restored := fake.services[got.KongID]
	_, foreignKept := fake.services["foreign-1"]
	_, extraGone := fake.services["owned-extra"]
	fake.mu.Unlock()
	if restored.Host != "prod.example" {
		t.Fatalf("kong host after reconcile = %q", restored.Host)
	}
	if !foreignKept {
		t.Fatal("reconcile deleted an untagged foreign object")
	}
	if extraGone {
		t.Fatal("owned extra object was not removed")
	}
	draft, err := catalog.GetByID(context.Background(), svc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if draft.Host != "draft.example" {
		t.Fatalf("reconcile overwrote prod draft host %q", draft.Host)
	}
	if !containsAction(audit.actions(), "config.reconcile") {
		t.Fatalf("audit actions = %v", audit.actions())
	}
	list, err := jobs.List(context.Background(), "t1", "prod")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) < 2 {
		t.Fatalf("expected deploy and reconcile jobs, got %+v", list)
	}
}

func TestReconcileRecreatesMissingKongObjects(t *testing.T) {
	cfg, catalog, fake, _, _ := setupProdDeploy(t)
	svc := &model.Service{TenantID: "t1", Name: "api", Host: "prod.example", Environment: "prod"}
	if err := cfg.gateway.CreateService(context.Background(), svc); err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.Deploy(context.Background(), "t1", "prod", "user-1", "baseline"); err != nil {
		t.Fatal(err)
	}
	got, err := catalog.GetByID(context.Background(), svc.ID)
	if err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	delete(fake.services, got.KongID)
	fake.mu.Unlock()

	report, err := cfg.DetectDrift(context.Background(), "t1", "prod")
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Missing) == 0 {
		t.Fatalf("expected missing object, report=%+v", report)
	}
	result, err := cfg.ReconcileCluster(context.Background(), "t1", "prod", "user-1")
	if err != nil {
		t.Fatal(err)
	}
	if result.Deployment.Status != model.DeploymentStatusSucceeded {
		t.Fatalf("status = %+v", result.Deployment)
	}
	after, err := catalog.GetByID(context.Background(), svc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.KongID == "" || after.KongID == got.KongID {
		t.Fatalf("expected recreated kong id, before %s after %s", got.KongID, after.KongID)
	}
}

func TestProdReconcileRequiresApprovalWhenPolicyOn(t *testing.T) {
	cfg, catalog, fake, _, _ := setupProdDeploy(t)
	cfg.SetRelease(newMemRelease())
	if _, err := cfg.UpdatePolicy(context.Background(), "t1", "admin-1", "tenant_admin", true, false); err != nil {
		t.Fatal(err)
	}
	svc := &model.Service{TenantID: "t1", Name: "api", Host: "prod.example", Environment: "prod"}
	if err := cfg.gateway.CreateService(context.Background(), svc); err != nil {
		t.Fatal(err)
	}
	pending, err := cfg.RequestApproval(context.Background(), "t1", "prod", "editor-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.Approve(context.Background(), "t1", pending.ID, "approver-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.Deploy(context.Background(), "t1", "prod", "editor-1", "approved deploy"); err != nil {
		t.Fatal(err)
	}
	got, err := catalog.GetByID(context.Background(), svc.ID)
	if err != nil {
		t.Fatal(err)
	}
	got.Host = "draft.example"
	if err := catalog.Update(context.Background(), got); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	live := fake.services[got.KongID]
	live.Host = "tampered.example"
	fake.services[got.KongID] = live
	fake.mu.Unlock()

	if _, err := cfg.ReconcileCluster(context.Background(), "t1", "prod", "editor-1"); err != nil {
		t.Fatalf("reconcile of last successful revision should reuse the approved hash: %v", err)
	}

	if _, err := cfg.UpdatePolicy(context.Background(), "t1", "admin-1", "tenant_admin", true, false); err != nil {
		t.Fatal(err)
	}
	cfg.SetRelease(newMemRelease())
	if _, err := cfg.UpdatePolicy(context.Background(), "t1", "admin-1", "tenant_admin", true, false); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	live = fake.services[got.KongID]
	if live.ID == "" {
		for id, item := range fake.services {
			live = item
			got.KongID = id
			break
		}
	}
	live.Host = "tampered-again.example"
	fake.services[live.ID] = live
	fake.mu.Unlock()
	if _, err := cfg.ReconcileCluster(context.Background(), "t1", "prod", "editor-1"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("reconcile without approval err = %v", err)
	}
	pending, err = cfg.RequestReconcileApproval(context.Background(), "t1", "prod", "editor-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.Approve(context.Background(), "t1", pending.ID, "approver-1"); err != nil {
		t.Fatal(err)
	}
	result, err := cfg.ReconcileCluster(context.Background(), "t1", "prod", "editor-1")
	if err != nil {
		t.Fatal(err)
	}
	if result.Deployment.Status != model.DeploymentStatusSucceeded {
		t.Fatalf("approved reconcile = %+v", result.Deployment)
	}
}

func TestDevReconcileSkipsApprove(t *testing.T) {
	cfg, catalog, fake, _, _ := setupProdDeploy(t)
	cfg.SetRelease(newMemRelease())
	if _, err := cfg.UpdatePolicy(context.Background(), "t1", "admin-1", "tenant_admin", true, false); err != nil {
		t.Fatal(err)
	}
	svc := &model.Service{TenantID: "t1", Name: "api", Host: "dev.example", Environment: "dev"}
	if err := cfg.gateway.CreateService(context.Background(), svc); err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.Deploy(context.Background(), "t1", "dev", "editor-1", "dev deploy"); err != nil {
		t.Fatal(err)
	}
	got, err := catalog.GetByID(context.Background(), svc.ID)
	if err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	live := fake.services[got.KongID]
	live.Host = "tampered.example"
	fake.services[got.KongID] = live
	fake.mu.Unlock()
	result, err := cfg.ReconcileCluster(context.Background(), "t1", "dev", "editor-1")
	if err != nil {
		t.Fatal(err)
	}
	if result.Deployment.Status != model.DeploymentStatusSucceeded {
		t.Fatalf("dev reconcile = %+v", result.Deployment)
	}
}
