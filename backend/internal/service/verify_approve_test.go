package service

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

type memRelease struct {
	mu        sync.Mutex
	platform  *model.ReleasePolicy
	tenants   map[string]model.ReleasePolicy
	approvals []model.ReleaseApproval
}

func newMemRelease() *memRelease {
	return &memRelease{
		platform: &model.ReleasePolicy{ID: model.PlatformPolicyID, Source: "platform"},
		tenants:  map[string]model.ReleasePolicy{},
	}
}

func (m *memRelease) GetPlatformPolicy(ctx context.Context) (*model.ReleasePolicy, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.platform == nil {
		return nil, repository.ErrNotFound
	}
	copy := *m.platform
	return &copy, nil
}

func (m *memRelease) GetTenantPolicy(ctx context.Context, tenantID string) (*model.ReleasePolicy, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, ok := m.tenants[tenantID]
	if !ok {
		return nil, repository.ErrNotFound
	}
	copy := item
	return &copy, nil
}

func (m *memRelease) UpsertPolicy(ctx context.Context, policy *model.ReleasePolicy) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if policy.TenantID == "" {
		copy := *policy
		copy.Source = "platform"
		m.platform = &copy
		return nil
	}
	copy := *policy
	copy.Source = "tenant"
	m.tenants[policy.TenantID] = copy
	return nil
}

func (m *memRelease) CreateApproval(ctx context.Context, item *model.ReleaseApproval) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if item.ID == "" {
		item.ID = "appr-" + itoa(len(m.approvals)+1)
	}
	m.approvals = append(m.approvals, *item)
	return nil
}

func (m *memRelease) UpdateApproval(ctx context.Context, item *model.ReleaseApproval) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.approvals {
		if m.approvals[i].ID == item.ID {
			m.approvals[i] = *item
			return nil
		}
	}
	return repository.ErrNotFound
}

func (m *memRelease) GetApproval(ctx context.Context, id string) (*model.ReleaseApproval, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, item := range m.approvals {
		if item.ID == id {
			copy := item
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (m *memRelease) ListApprovals(ctx context.Context, tenantID, env string) ([]model.ReleaseApproval, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.ReleaseApproval, 0)
	for i := len(m.approvals) - 1; i >= 0; i-- {
		item := m.approvals[i]
		if item.TenantID == tenantID && (env == "" || item.Environment == env) {
			out = append(out, item)
		}
	}
	return out, nil
}

type memAuditor struct {
	mu      sync.Mutex
	entries []model.AuditLog
}

func (m *memAuditor) Record(ctx context.Context, entry model.AuditLog) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries = append(m.entries, entry)
	return nil
}

func (m *memAuditor) actions() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, 0, len(m.entries))
	for _, entry := range m.entries {
		out = append(out, entry.Action)
	}
	return out
}

func setupProdDeploy(t *testing.T) (*ConfigService, *memDB, *fakeKong, *memDeployments, *MCPService) {
	t.Helper()
	catalog := &memDB{}
	fake := newFakeKong()
	mcpStore := &memMCP{}
	mcp := newTestMCP(t, mcpStore, catalog, fake)
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, mcp.kong)
	gw.SetMCP(mcp)
	cfg := NewConfigService(gw, &memConfigs{})
	jobs := &memDeployments{}
	cfg.SetDeployments(jobs)
	mcp.SetDeployedCatalog(cfg)
	return cfg, catalog, fake, jobs, mcp
}

func TestDeployVerifiesKongReadBack(t *testing.T) {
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
	result, err := cfg.Deploy(context.Background(), "t1", "prod", "user-1", "verify")
	if err != nil {
		t.Fatal(err)
	}
	if result.Deployment.Status != model.DeploymentStatusSucceeded {
		t.Fatalf("status = %s reason %s", result.Deployment.Status, result.Deployment.FailureReason)
	}
	if !result.Verify.OK || result.Verify.Checked == 0 {
		t.Fatalf("verify = %+v", result.Verify)
	}
	if result.Deployment.VerifiedAt == nil || result.Deployment.VerifyResult == "" {
		t.Fatalf("deployment verify fields = %+v", result.Deployment)
	}
	got, err := catalog.GetByID(context.Background(), svc.ID)
	if err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	fake.tamperHost = "tampered.example"
	fake.mu.Unlock()
	checked, err := cfg.VerifyDeployment(context.Background(), "t1", result.Deployment.ID)
	if err != nil {
		t.Fatal(err)
	}
	if checked.OK {
		t.Fatalf("expected mismatch after tamper, kong id %s", got.KongID)
	}
}

func TestDeployFailsWhenKongReadBackMismatches(t *testing.T) {
	cfg, _, fake, jobs, _ := setupProdDeploy(t)
	svc := &model.Service{TenantID: "t1", Name: "api", Host: "prod.example", Environment: "prod"}
	if err := cfg.gateway.CreateService(context.Background(), svc); err != nil {
		t.Fatal(err)
	}
	fake.tamperHost = "wrong.example"
	result, err := cfg.Deploy(context.Background(), "t1", "prod", "user-1", "mismatch")
	if err == nil {
		t.Fatal("expected verify failure")
	}
	if result.Deployment == nil || result.Deployment.Status != model.DeploymentStatusFailed || result.Deployment.FailureReason == "" {
		t.Fatalf("failed deployment = %+v", result.Deployment)
	}
	list, err := jobs.List(context.Background(), "t1", "prod")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].FailureReason == "" {
		t.Fatalf("stored job = %+v", list)
	}
}

func TestRetryFailedDeployDoesNotDuplicateKongObjects(t *testing.T) {
	cfg, catalog, fake, _, _ := setupProdDeploy(t)
	svc := &model.Service{TenantID: "t1", Name: "api", Host: "a.example", Environment: "prod"}
	if err := cfg.gateway.CreateService(context.Background(), svc); err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.Deploy(context.Background(), "t1", "prod", "user-1", "initial"); err != nil {
		t.Fatal(err)
	}
	current, err := catalog.GetByID(context.Background(), svc.ID)
	if err != nil {
		t.Fatal(err)
	}
	current.Host = "b.example"
	if err := catalog.Update(context.Background(), current); err != nil {
		t.Fatal(err)
	}
	fake.failWrites = 1
	failed, err := cfg.Deploy(context.Background(), "t1", "prod", "user-1", "broken")
	if err == nil {
		t.Fatal("expected deploy failure")
	}
	before := kongServiceCount(fake)
	retried, err := cfg.RetryDeployment(context.Background(), "t1", failed.Deployment.ID, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	if retried.Deployment.Status != model.DeploymentStatusSucceeded {
		t.Fatalf("retry status = %+v", retried.Deployment)
	}
	if kongServiceCount(fake) != before {
		t.Fatalf("retry duplicated kong services: before %d after %d", before, kongServiceCount(fake))
	}
	live, err := fakeKongHost(fake, current.KongID)
	if err != nil {
		t.Fatal(err)
	}
	if live != "b.example" {
		t.Fatalf("kong host after retry = %q", live)
	}
}

func TestProdDeployRequiresDistinctApproverWhenPolicyOn(t *testing.T) {
	cfg, _, fake, _, _ := setupProdDeploy(t)
	release := newMemRelease()
	audit := &memAuditor{}
	cfg.SetRelease(release)
	cfg.SetAuditor(audit)
	if _, err := cfg.UpdatePolicy(context.Background(), "t1", "admin-1", "tenant_admin", true, false); err != nil {
		t.Fatal(err)
	}
	svc := &model.Service{TenantID: "t1", Name: "api", Host: "prod.example", Environment: "prod"}
	if err := cfg.gateway.CreateService(context.Background(), svc); err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.Deploy(context.Background(), "t1", "prod", "editor-1", "needs approval"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("deploy without approval err = %v", err)
	}
	if len(fake.services) != 0 {
		t.Fatalf("unauthorized deploy pushed kong: %+v", fake.services)
	}
	pending, err := cfg.RequestApproval(context.Background(), "t1", "prod", "editor-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.Approve(context.Background(), "t1", pending.ID, "editor-1"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("self approve err = %v", err)
	}
	if _, err := cfg.Reject(context.Background(), "t1", pending.ID, "approver-1", "not yet"); err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.Deploy(context.Background(), "t1", "prod", "editor-1", "rejected"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("deploy after reject err = %v", err)
	}
	pending, err = cfg.RequestApproval(context.Background(), "t1", "prod", "editor-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.Approve(context.Background(), "t1", pending.ID, "approver-1"); err != nil {
		t.Fatal(err)
	}
	result, err := cfg.Deploy(context.Background(), "t1", "prod", "editor-1", "approved")
	if err != nil {
		t.Fatal(err)
	}
	if result.Deployment.Status != model.DeploymentStatusSucceeded {
		t.Fatalf("approved deploy = %+v", result.Deployment)
	}
	actions := audit.actions()
	if !containsAction(actions, "config.approve") || !containsAction(actions, "config.reject") {
		t.Fatalf("audit actions = %v", actions)
	}
}

func TestDevFastApplySkipsApprove(t *testing.T) {
	cfg, _, fake, _, _ := setupProdDeploy(t)
	cfg.SetRelease(newMemRelease())
	if _, err := cfg.UpdatePolicy(context.Background(), "t1", "admin-1", "tenant_admin", true, false); err != nil {
		t.Fatal(err)
	}
	svc := &model.Service{TenantID: "t1", Name: "api", Host: "dev.example", Environment: "dev"}
	if err := cfg.gateway.CreateService(context.Background(), svc); err != nil {
		t.Fatal(err)
	}
	if svc.KongID == "" {
		t.Fatal("dev fast-apply skipped kong")
	}
	if _, err := cfg.RequestApproval(context.Background(), "t1", "dev", "editor-1"); err == nil {
		t.Fatal("expected dev approval request to be skipped")
	}
	if _, err := cfg.Deploy(context.Background(), "t1", "dev", "editor-1", "dev deploy"); err != nil {
		t.Fatal(err)
	}
	if len(fake.services) == 0 {
		t.Fatal("dev deploy did not keep kong objects")
	}
}

func TestTenantPolicyOverridesPlatform(t *testing.T) {
	cfg := NewConfigService(nil, nil)
	release := newMemRelease()
	cfg.SetRelease(release)
	if _, err := cfg.UpdatePolicy(context.Background(), "", "root", "platform_admin", true, true); err != nil {
		t.Fatal(err)
	}
	got, err := cfg.EffectivePolicy(context.Background(), "t1")
	if err != nil {
		t.Fatal(err)
	}
	if !got.RequireProdApproval || got.Source != "platform" {
		t.Fatalf("platform policy = %+v", got)
	}
	if _, err := cfg.UpdatePolicy(context.Background(), "t1", "admin-1", "tenant_admin", false, false); err != nil {
		t.Fatal(err)
	}
	got, err = cfg.EffectivePolicy(context.Background(), "t1")
	if err != nil {
		t.Fatal(err)
	}
	if got.RequireProdApproval || got.Source != "tenant" {
		t.Fatalf("tenant policy = %+v", got)
	}
}

func kongServiceCount(fake *fakeKong) int {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	return len(fake.services)
}

func containsAction(actions []string, want string) bool {
	for _, action := range actions {
		if action == want {
			return true
		}
	}
	return false
}
