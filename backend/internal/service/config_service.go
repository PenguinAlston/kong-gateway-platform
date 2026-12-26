package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type ConfigStore interface {
	Create(ctx context.Context, v *model.ConfigVersion) error
	UpdateStatus(ctx context.Context, id, status string, publishedAt *time.Time) error
	Get(ctx context.Context, id string) (*model.ConfigVersion, error)
	List(ctx context.Context, tenantID, env string) ([]model.ConfigVersion, error)
	ListAll(ctx context.Context, env string) ([]model.ConfigVersion, error)
	NextVersion(ctx context.Context, tenantID, env string) (int, error)
	DefaultClusterID(ctx context.Context) (string, error)
}

type DeploymentStore interface {
	Create(ctx context.Context, d *model.Deployment) error
	Update(ctx context.Context, d *model.Deployment) error
	Get(ctx context.Context, id string) (*model.Deployment, error)
	List(ctx context.Context, tenantID, env string) ([]model.Deployment, error)
	ListAll(ctx context.Context, env string) ([]model.Deployment, error)
}

type ConfigService struct {
	gateway     *GatewayService
	configs     ConfigStore
	deployments DeploymentStore
	release     ReleaseStore
	auditor     Auditor
	locker      DeployLocker
}

func NewConfigService(gateway *GatewayService, configs ConfigStore) *ConfigService {
	return &ConfigService{gateway: gateway, configs: configs}
}

func (s *ConfigService) SetAuditor(auditor Auditor) {
	s.auditor = auditor
}

func (s *ConfigService) SetDeployments(store DeploymentStore) {
	s.deployments = store
}

func (s *ConfigService) ListDeployments(ctx context.Context, tenantID, env string) ([]model.Deployment, error) {
	if err := requireTenantID(tenantID); err != nil {
		return nil, err
	}
	env, err := optionalEnv(env)
	if err != nil {
		return nil, err
	}
	if s.deployments == nil {
		return []model.Deployment{}, nil
	}
	return s.deployments.List(ctx, tenantID, env)
}

func (s *ConfigService) ListAllDeployments(ctx context.Context, env string) ([]model.Deployment, error) {
	env, err := optionalEnv(env)
	if err != nil {
		return nil, err
	}
	if s.deployments == nil {
		return []model.Deployment{}, nil
	}
	return s.deployments.ListAll(ctx, env)
}

func (s *ConfigService) GetDeployment(ctx context.Context, id, callerTenant string) (*model.Deployment, error) {
	if s.deployments == nil {
		return nil, fmt.Errorf("%w: deployments are not configured", ErrInvalid)
	}
	item, err := s.deployments.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := authorizeRead(ctx, item.TenantID, callerTenant); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *ConfigService) List(ctx context.Context, tenantID, env string) ([]model.ConfigVersion, error) {
	if err := requireTenantID(tenantID); err != nil {
		return nil, err
	}
	env, err := optionalEnv(env)
	if err != nil {
		return nil, err
	}
	return s.configs.List(ctx, tenantID, env)
}

func (s *ConfigService) ListAll(ctx context.Context, env string) ([]model.ConfigVersion, error) {
	env, err := optionalEnv(env)
	if err != nil {
		return nil, err
	}
	return s.configs.ListAll(ctx, env)
}

func (s *ConfigService) Validate(ctx context.Context, callerTenant, tenantID, env, versionID string) (model.ValidateResult, error) {
	if strings.TrimSpace(versionID) != "" {
		target, err := s.configs.Get(ctx, versionID)
		if err != nil {
			return model.ValidateResult{}, err
		}
		if err := authorizeRead(ctx, target.TenantID, callerTenant); err != nil {
			return model.ValidateResult{}, err
		}
		var snap model.Snapshot
		if err := json.Unmarshal([]byte(target.ConfigSnapshot), &snap); err != nil {
			return model.ValidateResult{}, fmt.Errorf("%w: stored snapshot: %v", ErrInvalid, err)
		}
		snap = normalizeSnapshot(snap, *target)
		result := ValidateSnapshot(snap)
		result.VersionID = target.ID
		result.Environment = target.Environment
		return result, nil
	}
	if tenantID == "" {
		return model.ValidateResult{}, fmt.Errorf("%w: tenant_id is required", ErrInvalid)
	}
	env, err := NormalizeEnv(env)
	if err != nil {
		return model.ValidateResult{}, err
	}
	current, err := s.gateway.Snapshot(ctx, tenantID, env)
	if err != nil {
		return model.ValidateResult{}, err
	}
	return ValidateSnapshot(current), nil
}

func (s *ConfigService) Diff(ctx context.Context, callerTenant, tenantID, env, versionID string) (model.PreviewDiff, error) {
	if strings.TrimSpace(versionID) != "" {
		return s.previewSnapshotRollback(ctx, callerTenant, versionID)
	}
	return s.PreviewPublish(ctx, tenantID, env)
}

func (s *ConfigService) PreviewPublish(ctx context.Context, tenantID, env string) (model.PreviewDiff, error) {
	if tenantID == "" {
		return model.PreviewDiff{}, fmt.Errorf("%w: tenant_id is required", ErrInvalid)
	}
	env, err := NormalizeEnv(env)
	if err != nil {
		return model.PreviewDiff{}, err
	}
	current, err := s.gateway.Snapshot(ctx, tenantID, env)
	if err != nil {
		return model.PreviewDiff{}, err
	}
	previous, err := s.latestPublished(ctx, tenantID, env)
	if err != nil {
		return model.PreviewDiff{}, err
	}
	return DiffCatalog(previous, current)
}

func (s *ConfigService) PreviewRollback(ctx context.Context, callerTenant, versionID string) (model.PreviewDiff, error) {
	if _, err := s.requireSuccessfulRevision(ctx, callerTenant, versionID); err != nil {
		return model.PreviewDiff{}, err
	}
	return s.previewSnapshotRollback(ctx, callerTenant, versionID)
}

func (s *ConfigService) PreviewRollbackDeployment(ctx context.Context, callerTenant, deploymentID string) (model.PreviewDiff, error) {
	job, err := s.requireSuccessfulDeployment(ctx, callerTenant, deploymentID)
	if err != nil {
		return model.PreviewDiff{}, err
	}
	return s.previewSnapshotRollback(ctx, callerTenant, job.RevisionID)
}

func (s *ConfigService) previewSnapshotRollback(ctx context.Context, callerTenant, versionID string) (model.PreviewDiff, error) {
	target, err := s.configs.Get(ctx, versionID)
	if err != nil {
		return model.PreviewDiff{}, err
	}
	if err := authorizeRead(ctx, target.TenantID, callerTenant); err != nil {
		return model.PreviewDiff{}, err
	}
	var desired model.Snapshot
	if err := json.Unmarshal([]byte(target.ConfigSnapshot), &desired); err != nil {
		return model.PreviewDiff{}, fmt.Errorf("%w: stored snapshot: %v", ErrInvalid, err)
	}
	desired = normalizeSnapshot(desired, *target)
	current, err := s.gateway.Snapshot(ctx, target.TenantID, target.Environment)
	if err != nil {
		return model.PreviewDiff{}, err
	}
	diff, err := DiffCatalog(&current, desired)
	if err != nil {
		return model.PreviewDiff{}, err
	}
	if !model.SnapshotManagesGatewayUpstreams(desired) {
		bucket(&diff, model.ResourceChange{
			Kind: "gateway_upstream", Name: "upstreams", Action: "skipped",
			Reason: "snapshot has no Upstream section; live Kong Upstreams and Targets are left unchanged",
		})
	}
	if !model.SnapshotManagesMCP(desired) {
		bucket(&diff, model.ResourceChange{
			Kind: "mcp_server", Name: "mcp", Action: "skipped",
			Reason: "snapshot has no MCP section; live MCP servers, upstreams, and tools are left unchanged",
		})
	}
	return diff, nil
}

func (s *ConfigService) requireSuccessfulRevision(ctx context.Context, callerTenant, versionID string) (*model.ConfigVersion, error) {
	target, err := s.configs.Get(ctx, versionID)
	if err != nil {
		return nil, err
	}
	if err := authorizeRead(ctx, target.TenantID, callerTenant); err != nil {
		return nil, err
	}
	if s.deployments == nil {
		return nil, fmt.Errorf("%w: rollback requires a successful deployment revision", ErrInvalid)
	}
	list, err := s.deployments.List(ctx, target.TenantID, target.Environment)
	if err != nil {
		return nil, err
	}
	for _, item := range list {
		if item.Status == model.DeploymentStatusSucceeded && item.RevisionID == target.ID {
			return target, nil
		}
	}
	return nil, fmt.Errorf("%w: rollback target must be a successful deployment revision", ErrInvalid)
}

func (s *ConfigService) requireSuccessfulDeployment(ctx context.Context, callerTenant, deploymentID string) (*model.Deployment, error) {
	if s.deployments == nil {
		return nil, fmt.Errorf("%w: deployments are not configured", ErrInvalid)
	}
	job, err := s.deployments.Get(ctx, deploymentID)
	if err != nil {
		return nil, err
	}
	if err := authorizeRead(ctx, job.TenantID, callerTenant); err != nil {
		return nil, err
	}
	if job.Status != model.DeploymentStatusSucceeded || strings.TrimSpace(job.RevisionID) == "" {
		return nil, fmt.Errorf("%w: rollback target must be a successful deployment revision", ErrInvalid)
	}
	return job, nil
}

func (s *ConfigService) latestPublished(ctx context.Context, tenantID, env string) (*model.Snapshot, error) {
	list, err := s.configs.List(ctx, tenantID, env)
	if err != nil {
		return nil, err
	}
	var best *model.ConfigVersion
	for i := range list {
		if list[i].Status != "published" {
			continue
		}
		if best == nil || list[i].VersionNumber > best.VersionNumber {
			copy := list[i]
			best = &copy
		}
	}
	if best == nil {
		return nil, nil
	}
	var snap model.Snapshot
	if err := json.Unmarshal([]byte(best.ConfigSnapshot), &snap); err != nil {
		return nil, fmt.Errorf("%w: stored snapshot: %v", ErrInvalid, err)
	}
	snap = normalizeSnapshot(snap, *best)
	return &snap, nil
}

func (s *ConfigService) Get(ctx context.Context, id, callerTenant string) (*model.ConfigVersion, error) {
	version, err := s.configs.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := authorizeRead(ctx, version.TenantID, callerTenant); err != nil {
		return nil, err
	}
	return version, nil
}

func (s *ConfigService) Publish(ctx context.Context, tenantID, env, userID, summary string) (*model.ConfigVersion, error) {
	if tenantID == "" {
		return nil, fmt.Errorf("%w: tenant_id is required", ErrInvalid)
	}
	env, err := NormalizeEnv(env)
	if err != nil {
		return nil, err
	}
	snap, err := s.gateway.Snapshot(ctx, tenantID, env)
	if err != nil {
		return nil, err
	}
	return s.publishSnapshot(ctx, tenantID, env, userID, summary, "", snap, nil)
}

func (s *ConfigService) RollbackDeployment(ctx context.Context, callerTenant, deploymentID, userID string) (*model.ConfigVersion, error) {
	job, err := s.requireSuccessfulDeployment(ctx, callerTenant, deploymentID)
	if err != nil {
		return nil, err
	}
	return s.Rollback(ctx, callerTenant, job.RevisionID, userID)
}

func (s *ConfigService) Rollback(ctx context.Context, callerTenant, versionID, userID string) (*model.ConfigVersion, error) {
	target, err := s.requireSuccessfulRevision(ctx, callerTenant, versionID)
	if err != nil {
		return nil, err
	}
	if err := authorize(target.TenantID, callerTenant); err != nil {
		return nil, err
	}
	var snap model.Snapshot
	if err := json.Unmarshal([]byte(target.ConfigSnapshot), &snap); err != nil {
		return nil, fmt.Errorf("%w: stored snapshot: %v", ErrInvalid, err)
	}
	snap = normalizeSnapshot(snap, *target)

	if snap.Environment == "" {
		snap.Environment = target.Environment
	}
	current, err := s.gateway.Snapshot(ctx, target.TenantID, target.Environment)
	if err != nil {
		return nil, err
	}
	apply := snap
	if !model.SnapshotManagesGatewayUpstreams(snap) && s.gateway.ManagesGatewayUpstreams() {
		apply.GatewayUpstreams = append([]model.GatewayUpstream(nil), current.GatewayUpstreams...)
		apply.GatewayTargets = append([]model.GatewayTarget(nil), current.GatewayTargets...)
		apply.ResourceKinds = append([]string(nil), model.SnapshotResourceKinds...)
	}
	if !model.SnapshotManagesMCP(snap) && s.gateway.ManagesMCP() {
		apply.MCPUpstreams = append([]model.MCPUpstream(nil), current.MCPUpstreams...)
		apply.MCPServers = append([]model.MCPServer(nil), current.MCPServers...)
		apply.MCPTools = append([]model.MCPTool(nil), current.MCPTools...)
		apply.MCPResources = append([]model.MCPResource(nil), current.MCPResources...)
		apply.MCPPrompts = append([]model.MCPPrompt(nil), current.MCPPrompts...)
		apply.MCPServerUpstreams = append([]model.MCPServerUpstream(nil), current.MCPServerUpstreams...)
		apply.ResourceKinds = append([]string(nil), model.SnapshotResourceKinds...)
	}
	summary := fmt.Sprintf("rollback to version %d", target.VersionNumber)
	unlock, err := s.lockDeploy(ctx, target.TenantID, target.Environment)
	if err != nil {
		return nil, err
	}
	defer unlock()
	job, err := s.beginDeployment(ctx, target.TenantID, target.Environment, userID, model.DeploymentActionRollback, target.ClusterID)
	if err != nil {
		return nil, err
	}
	s.appendDeploymentLog(ctx, job, "rolling back to revision "+target.ID)
	version, err := s.publishSnapshot(ctx, target.TenantID, target.Environment, userID, summary, target.ID, apply, &current)
	if err != nil {
		if finishErr := s.finishDeployment(ctx, job, "", err); finishErr != nil {
			return nil, fmt.Errorf("%w; mark deployment failed: %v", err, finishErr)
		}
		return nil, err
	}
	recorded, snapErr := s.gateway.Snapshot(ctx, target.TenantID, target.Environment)
	if snapErr != nil {
		if finishErr := s.finishDeployment(ctx, job, "", snapErr); finishErr != nil {
			return version, fmt.Errorf("%w; mark deployment failed: %v", snapErr, finishErr)
		}
		return version, snapErr
	}
	s.appendDeploymentLog(ctx, job, "verifying kong objects")
	verified, verifyErr := s.gateway.VerifyKong(ctx, recorded)
	if verifyErr != nil {
		if finishErr := s.finishDeployment(ctx, job, "", verifyErr); finishErr != nil {
			return version, fmt.Errorf("%w; mark deployment failed: %v", verifyErr, finishErr)
		}
		return version, verifyErr
	}
	s.storeVerify(ctx, job, verified)
	if !verified.OK {
		cause := verifyFailure(verified)
		if finishErr := s.finishDeployment(ctx, job, "", cause); finishErr != nil {
			return version, fmt.Errorf("%w; mark deployment failed: %v", cause, finishErr)
		}
		return version, cause
	}
	if err := s.finishDeployment(ctx, job, version.ID, nil); err != nil {
		return version, err
	}
	return version, nil
}

func (s *ConfigService) publishSnapshot(ctx context.Context, tenantID, env, userID, summary, rollbackFrom string, desired model.Snapshot, previous *model.Snapshot) (*model.ConfigVersion, error) {
	number, err := s.configs.NextVersion(ctx, tenantID, env)
	if err != nil {
		return nil, err
	}
	clusterID, err := s.configs.DefaultClusterID(ctx)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(clusterID) == "" {
		return nil, fmt.Errorf("%w: cluster_id is required", ErrInvalid)
	}
	desired.ClusterID = clusterID
	if len(desired.ResourceKinds) == 0 {
		if s.gateway.ManagesMCP() {
			desired.ResourceKinds = append([]string(nil), model.SnapshotResourceKinds...)
		} else {
			desired.ResourceKinds = append([]string(nil), model.LegacySnapshotResourceKinds...)
		}
	}
	raw, err := json.Marshal(desired)
	if err != nil {
		return nil, err
	}
	version := &model.ConfigVersion{
		TenantID:       tenantID,
		ClusterID:      clusterID,
		Environment:    env,
		VersionNumber:  number,
		Status:         "publishing",
		ConfigSnapshot: string(raw),
		ResourceKinds:  append([]string(nil), desired.ResourceKinds...),
		ChangeSummary:  summary,
		RollbackFrom:   rollbackFrom,
		CreatedBy:      userID,
	}
	if err := s.configs.Create(ctx, version); err != nil {
		return nil, err
	}
	fail := func(cause error) error {
		if markErr := s.configs.UpdateStatus(ctx, version.ID, "failed", nil); markErr != nil {
			return fmt.Errorf("%w; mark version failed: %v", cause, markErr)
		}
		version.Status = "failed"
		return cause
	}
	if previous != nil {
		if err := s.gateway.Replace(ctx, tenantID, env, desired); err != nil {
			return nil, fail(err)
		}
	}
	pushKong := previous != nil || LiveSync(env)
	if pushKong {
		if err := s.gateway.Reconcile(ctx, desired); err != nil {
			if previous != nil {
				if rbErr := s.gateway.Replace(ctx, tenantID, env, *previous); rbErr != nil {
					return nil, fail(fmt.Errorf("%w; platform rollback failed: %v", err, rbErr))
				}
				if rbErr := s.gateway.Reconcile(ctx, *previous); rbErr != nil {
					return nil, fail(fmt.Errorf("%w; kong restore failed: %v", err, rbErr))
				}
				return nil, fail(fmt.Errorf("%w; platform state rolled back", err))
			}
			return nil, fail(fmt.Errorf("%w; platform resources were left unchanged", err))
		}
	}
	if previous != nil {
		if err := s.gateway.DeleteExtras(ctx, *previous, desired); err != nil {
			if rbErr := s.gateway.Replace(ctx, tenantID, env, *previous); rbErr != nil {
				return nil, fail(fmt.Errorf("%w; platform rollback failed: %v", err, rbErr))
			}
			if rbErr := s.gateway.Reconcile(ctx, *previous); rbErr != nil {
				return nil, fail(fmt.Errorf("%w; kong restore failed: %v", err, rbErr))
			}
			return nil, fail(fmt.Errorf("%w; platform state rolled back", err))
		}
	}
	now := time.Now().UTC()
	if err := s.configs.UpdateStatus(ctx, version.ID, "published", &now); err != nil {
		return nil, err
	}
	version.Status = "published"
	version.PublishedAt = &now
	action := "config.publish"
	if rollbackFrom != "" {
		action = "config.rollback"
	}
	if err := recordChange(ctx, s.auditor, action, "config_version", version.ID, tenantID, nil, version); err != nil {
		return nil, err
	}
	return version, nil
}

func normalizeSnapshot(snap model.Snapshot, version model.ConfigVersion) model.Snapshot {
	if snap.Environment == "" {
		snap.Environment = version.Environment
	}
	if snap.ClusterID == "" {
		snap.ClusterID = version.ClusterID
	}
	if len(snap.ResourceKinds) == 0 {
		if len(version.ResourceKinds) > 0 {
			snap.ResourceKinds = append([]string(nil), version.ResourceKinds...)
		} else {
			snap.ResourceKinds = append([]string(nil), model.LegacySnapshotResourceKinds...)
		}
	}
	return snap
}

func (s *ConfigService) beginDeployment(ctx context.Context, tenantID, env, userID, action, clusterID string) (*model.Deployment, error) {
	if s.deployments == nil {
		return nil, nil
	}
	if strings.TrimSpace(clusterID) == "" {
		id, err := s.configs.DefaultClusterID(ctx)
		if err != nil {
			return nil, err
		}
		clusterID = id
	}
	now := time.Now().UTC()
	job := &model.Deployment{
		TenantID:    tenantID,
		ClusterID:   clusterID,
		Environment: env,
		Action:      action,
		Status:      model.DeploymentStatusPending,
		Logs:        now.Format(time.RFC3339) + " pending " + action + "\n",
		CreatedBy:   userID,
	}
	if err := s.deployments.Create(ctx, job); err != nil {
		return nil, err
	}
	job.Status = model.DeploymentStatusRunning
	job.StartedAt = &now
	job.Logs += time.Now().UTC().Format(time.RFC3339) + " running\n"
	if err := s.deployments.Update(ctx, job); err != nil {
		return nil, err
	}
	return job, nil
}

func (s *ConfigService) appendDeploymentLog(ctx context.Context, job *model.Deployment, line string) {
	if job == nil || s.deployments == nil {
		return
	}
	job.Logs += time.Now().UTC().Format(time.RFC3339) + " " + line + "\n"
	if err := s.deployments.Update(ctx, job); err != nil {
		job.Logs += time.Now().UTC().Format(time.RFC3339) + " log persist failed: " + err.Error() + "\n"
	}
}

func (s *ConfigService) finishDeployment(ctx context.Context, job *model.Deployment, revisionID string, cause error) error {
	if job == nil || s.deployments == nil {
		return nil
	}
	now := time.Now().UTC()
	job.FinishedAt = &now
	job.RevisionID = revisionID
	if cause != nil {
		job.Status = model.DeploymentStatusFailed
		job.FailureReason = cause.Error()
		job.Logs += now.Format(time.RFC3339) + " failed: " + cause.Error() + "\n"
	} else {
		job.Status = model.DeploymentStatusSucceeded
		job.Logs += now.Format(time.RFC3339) + " succeeded\n"
	}
	return s.deployments.Update(ctx, job)
}
