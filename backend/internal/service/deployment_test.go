package service

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

type memDeployments struct {
	mu    sync.Mutex
	items []model.Deployment
}

func (m *memDeployments) Create(ctx context.Context, d *model.Deployment) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if d.ID == "" {
		d.ID = fmt.Sprintf("dep-%d", len(m.items)+1)
	}
	if d.CreatedAt.IsZero() {
		d.CreatedAt = time.Now().UTC()
	}
	m.items = append(m.items, *d)
	return nil
}

func (m *memDeployments) Update(ctx context.Context, d *model.Deployment) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.items {
		if m.items[i].ID == d.ID {
			m.items[i] = *d
			return nil
		}
	}
	return repository.ErrNotFound
}

func (m *memDeployments) Get(ctx context.Context, id string) (*model.Deployment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, item := range m.items {
		if item.ID == id {
			copy := item
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (m *memDeployments) List(ctx context.Context, tenantID, env string) ([]model.Deployment, error) {
	if tenantID == "" {
		return nil, repository.ErrTenantRequired
	}
	return m.list(tenantID, env, false)
}

func (m *memDeployments) ListAll(ctx context.Context, env string) ([]model.Deployment, error) {
	return m.list("", env, true)
}

func (m *memDeployments) list(tenantID, env string, all bool) ([]model.Deployment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.Deployment, 0)
	for _, item := range m.items {
		if (all || item.TenantID == tenantID) && (env == "" || item.Environment == env) {
			out = append(out, item)
		}
	}
	return out, nil
}

func TestSnapshotPublishDoesNotCreateDeployment(t *testing.T) {
	catalog := &memDB{}
	fake := newFakeKong()
	mcp := newTestMCP(t, &memMCP{}, catalog, fake)
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, mcp.kong)
	cfg := NewConfigService(gw, &memConfigs{})
	jobs := &memDeployments{}
	cfg.SetDeployments(jobs)

	if _, err := cfg.Publish(context.Background(), "t1", "dev", "user-1", "snapshot"); err != nil {
		t.Fatal(err)
	}
	list, err := jobs.List(context.Background(), "t1", "dev")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Fatalf("snapshot created deployments: %+v", list)
	}
}

func TestRollbackCreatesSucceededDeployment(t *testing.T) {
	catalog := &memDB{}
	fake := newFakeKong()
	mcp := newTestMCP(t, &memMCP{}, catalog, fake)
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, mcp.kong)
	cfg := NewConfigService(gw, &memConfigs{})
	jobs := &memDeployments{}
	cfg.SetDeployments(jobs)

	created := &model.Service{TenantID: "t1", Name: "api", Host: "a.example", Protocol: "http", Port: 80, Path: "/", Environment: "dev"}
	if err := gw.CreateService(context.Background(), created); err != nil {
		t.Fatal(err)
	}
	deployed, err := cfg.Deploy(context.Background(), "t1", "dev", "user-1", "initial")
	if err != nil {
		t.Fatal(err)
	}
	current, err := catalog.GetByID(context.Background(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	current.Host = "b.example"
	if err := catalog.Update(context.Background(), current); err != nil {
		t.Fatal(err)
	}
	rolled, err := cfg.RollbackDeployment(context.Background(), "t1", deployed.Deployment.ID, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	list, err := cfg.ListDeployments(context.Background(), "t1", "dev")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("deployments = %+v", list)
	}
	var job model.Deployment
	for _, item := range list {
		if item.Action == model.DeploymentActionRollback {
			job = item
		}
	}
	if job.Status != model.DeploymentStatusSucceeded || job.Action != model.DeploymentActionRollback {
		t.Fatalf("job = %+v", job)
	}
	if job.RevisionID != rolled.ID || job.Logs == "" || job.FailureReason != "" {
		t.Fatalf("job details = %+v", job)
	}
	got, err := cfg.GetDeployment(context.Background(), job.ID, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != job.ID {
		t.Fatalf("get = %+v", got)
	}
	if _, err := cfg.GetDeployment(context.Background(), job.ID, "other"); err == nil {
		t.Fatal("expected tenant-scoped get to reject another tenant")
	}
	if _, err := cfg.ListDeployments(context.Background(), "", "dev"); err == nil {
		t.Fatal("expected tenant-scoped list to reject empty tenant")
	}
}

func TestFailedRollbackRecordsDeploymentReason(t *testing.T) {
	catalog := &memDB{}
	fake := newFakeKong()
	mcp := newTestMCP(t, &memMCP{}, catalog, fake)
	gw := NewGatewayService(catalog, routeAdapter{catalog}, pluginAdapter{catalog}, catalog, mcp.kong)
	cfg := NewConfigService(gw, &memConfigs{})
	jobs := &memDeployments{}
	cfg.SetDeployments(jobs)

	created := &model.Service{TenantID: "t1", Name: "api", Host: "a.example", Protocol: "http", Port: 80, Path: "/", Environment: "dev"}
	if err := gw.CreateService(context.Background(), created); err != nil {
		t.Fatal(err)
	}
	deployed, err := cfg.Deploy(context.Background(), "t1", "dev", "user-1", "initial")
	if err != nil {
		t.Fatal(err)
	}
	current, err := catalog.GetByID(context.Background(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	current.Host = "b.example"
	if err := catalog.Update(context.Background(), current); err != nil {
		t.Fatal(err)
	}
	fake.fail = true
	if _, err := cfg.RollbackDeployment(context.Background(), "t1", deployed.Deployment.ID, "user-1"); err == nil {
		t.Fatal("expected rollback failure")
	}
	list, err := jobs.List(context.Background(), "t1", "dev")
	if err != nil {
		t.Fatal(err)
	}
	failed := false
	for _, item := range list {
		if item.Action == model.DeploymentActionRollback && item.Status == model.DeploymentStatusFailed && item.FailureReason != "" {
			failed = true
		}
	}
	if !failed {
		t.Fatalf("failed job = %+v", list)
	}
}
