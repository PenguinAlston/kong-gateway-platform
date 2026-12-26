package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

// DeployedCatalog looks up the last successfully deployed revision snapshot.
type DeployedCatalog interface {
	LatestSucceededSnapshot(ctx context.Context, tenantID, env string) (*model.Snapshot, bool, error)
}

// Deploy validates desired state, pushes it through the existing Kong adapter,
// records a revision, and stores the attempt as a Deployment.
func (s *ConfigService) Deploy(ctx context.Context, tenantID, env, userID, summary string) (model.DeployResult, error) {
	if tenantID == "" {
		return model.DeployResult{}, fmt.Errorf("%w: tenant_id is required", ErrInvalid)
	}
	env, err := NormalizeEnv(env)
	if err != nil {
		return model.DeployResult{}, err
	}
	if err := s.ensureDeployApproved(ctx, tenantID, env); err != nil {
		return model.DeployResult{}, err
	}
	unlock, err := s.lockDeploy(ctx, tenantID, env)
	if err != nil {
		return model.DeployResult{}, err
	}
	defer unlock()
	desired, err := s.gateway.Snapshot(ctx, tenantID, env)
	if err != nil {
		return model.DeployResult{}, err
	}
	checked := ValidateSnapshot(desired)
	checked.Environment = env
	if !checked.Valid {
		return model.DeployResult{Validate: checked}, fmt.Errorf("%w: deploy validation failed", ErrInvalid)
	}
	if strings.TrimSpace(summary) == "" {
		summary = "deploy desired state"
	}

	previous, err := s.deployBaseline(ctx, tenantID, env)
	if err != nil {
		return model.DeployResult{Validate: checked}, err
	}
	job, err := s.takePendingPublish(ctx, tenantID, env)
	if err != nil {
		return model.DeployResult{Validate: checked}, err
	}
	if job == nil {
		job, err = s.beginDeployment(ctx, tenantID, env, userID, model.DeploymentActionPublish, "")
		if err != nil {
			return model.DeployResult{Validate: checked}, err
		}
	} else if err := s.resumeDeployment(ctx, job); err != nil {
		return model.DeployResult{Validate: checked, Deployment: job}, err
	}
	return s.runDeploy(ctx, job, tenantID, env, userID, summary, previous, desired, checked)
}

func (s *ConfigService) runDeploy(ctx context.Context, job *model.Deployment, tenantID, env, userID, summary string, previous *model.Snapshot, desired model.Snapshot, checked model.ValidateResult) (model.DeployResult, error) {
	s.appendDeploymentLog(ctx, job, "validated desired state")
	s.appendDeploymentLog(ctx, job, "pushing desired state to kong")

	if err := s.gateway.Reconcile(ctx, desired); err != nil {
		return s.failDeploy(ctx, job, tenantID, previous, desired, checked, err)
	}
	if previous != nil {
		if err := s.gateway.DeleteExtras(ctx, *previous, desired); err != nil {
			return s.failDeploy(ctx, job, tenantID, previous, desired, checked, err)
		}
	}
	recorded, err := s.gateway.Snapshot(ctx, tenantID, env)
	if err != nil {
		return s.failDeploy(ctx, job, tenantID, previous, desired, checked, err)
	}
	s.appendDeploymentLog(ctx, job, "verifying kong objects")
	verified, err := s.gateway.VerifyKong(ctx, recorded)
	if err != nil {
		return s.failDeploy(ctx, job, tenantID, previous, desired, checked, err)
	}
	s.storeVerify(ctx, job, verified)
	if !verified.OK {
		return s.failDeploy(ctx, job, tenantID, previous, desired, checked, verifyFailure(verified))
	}
	version, err := s.recordRevision(ctx, tenantID, env, userID, summary, recorded)
	if err != nil {
		return s.failDeploy(ctx, job, tenantID, previous, desired, checked, err)
	}
	if err := s.finishDeployment(ctx, job, version.ID, nil); err != nil {
		return model.DeployResult{Deployment: job, Revision: version, Validate: checked, Verify: verified}, err
	}
	s.appendDeploymentLog(ctx, job, "recorded revision "+version.ID)
	return model.DeployResult{Deployment: job, Revision: version, Validate: checked, Verify: verified}, nil
}

// RetryDeployment re-runs a failed publish job without creating duplicate Kong objects.
func (s *ConfigService) RetryDeployment(ctx context.Context, tenantID, deploymentID, userID string) (model.DeployResult, error) {
	if s.deployments == nil {
		return model.DeployResult{}, fmt.Errorf("%w: deployments are not configured", ErrInvalid)
	}
	job, err := s.deployments.Get(ctx, deploymentID)
	if err != nil {
		return model.DeployResult{}, err
	}
	if err := authorize(job.TenantID, tenantID); err != nil {
		return model.DeployResult{}, err
	}
	if job.Status != model.DeploymentStatusFailed {
		return model.DeployResult{}, fmt.Errorf("%w: only failed deployments can be retried", ErrInvalid)
	}
	if job.Action == model.DeploymentActionReconcile {
		return model.DeployResult{}, fmt.Errorf("%w: use reconcile retry for failed reconcile jobs", ErrInvalid)
	}
	if job.Action != model.DeploymentActionPublish {
		return model.DeployResult{}, fmt.Errorf("%w: only failed Deploy jobs can be retried", ErrInvalid)
	}
	if err := s.ensureDeployApproved(ctx, job.TenantID, job.Environment); err != nil {
		return model.DeployResult{}, err
	}
	unlock, err := s.lockDeploy(ctx, job.TenantID, job.Environment)
	if err != nil {
		return model.DeployResult{}, err
	}
	defer unlock()
	desired, err := s.gateway.Snapshot(ctx, job.TenantID, job.Environment)
	if err != nil {
		return model.DeployResult{}, err
	}
	checked := ValidateSnapshot(desired)
	checked.Environment = job.Environment
	if !checked.Valid {
		return model.DeployResult{Validate: checked, Deployment: job}, fmt.Errorf("%w: deploy validation failed", ErrInvalid)
	}
	previous, err := s.deployBaseline(ctx, job.TenantID, job.Environment)
	if err != nil {
		return model.DeployResult{Validate: checked, Deployment: job}, err
	}
	now := time.Now().UTC()
	job.Status = model.DeploymentStatusRunning
	job.FailureReason = ""
	job.FinishedAt = nil
	job.StartedAt = &now
	job.Logs += now.Format(time.RFC3339) + " retrying failed deploy\n"
	if err := s.deployments.Update(ctx, job); err != nil {
		return model.DeployResult{Deployment: job, Validate: checked}, err
	}
	return s.runDeploy(ctx, job, job.TenantID, job.Environment, userID, "retry deploy", previous, desired, checked)
}

// VerifyDeployment reads Kong back for a stored Deployment's current desired state.
func (s *ConfigService) VerifyDeployment(ctx context.Context, tenantID, deploymentID string) (model.VerifyResult, error) {
	job, err := s.GetDeployment(ctx, deploymentID, tenantID)
	if err != nil {
		return model.VerifyResult{}, err
	}
	snap, err := s.gateway.Snapshot(ctx, job.TenantID, job.Environment)
	if err != nil {
		return model.VerifyResult{}, err
	}
	result, err := s.gateway.VerifyKong(ctx, snap)
	if err != nil {
		return result, err
	}
	s.storeVerify(ctx, job, result)
	return result, nil
}

func (s *ConfigService) storeVerify(ctx context.Context, job *model.Deployment, result model.VerifyResult) {
	if job == nil || s.deployments == nil {
		return
	}
	raw, err := json.Marshal(result)
	if err != nil {
		job.VerifyResult = err.Error()
	} else {
		job.VerifyResult = string(raw)
	}
	now := time.Now().UTC()
	job.VerifiedAt = &now
	if err := s.deployments.Update(ctx, job); err != nil {
		job.Logs += time.Now().UTC().Format(time.RFC3339) + " verify persist failed: " + err.Error() + "\n"
	}
}

func (s *ConfigService) failDeploy(ctx context.Context, job *model.Deployment, tenantID string, previous *model.Snapshot, desired model.Snapshot, checked model.ValidateResult, cause error) (model.DeployResult, error) {
	if current, snapErr := s.gateway.Snapshot(ctx, tenantID, desired.Environment); snapErr != nil {
		cause = fmt.Errorf("%w; refresh desired state: %v", cause, snapErr)
	} else {
		desired = current
	}
	if previous != nil {
		if rbErr := s.gateway.Reconcile(ctx, *previous); rbErr != nil {
			cause = fmt.Errorf("%w; kong restore failed: %v", cause, rbErr)
		} else if rbErr := s.gateway.DeleteExtras(ctx, desired, *previous); rbErr != nil {
			cause = fmt.Errorf("%w; kong cleanup failed: %v", cause, rbErr)
		} else if rbErr := s.gateway.RestoreKongIDs(ctx, *previous, desired); rbErr != nil {
			cause = fmt.Errorf("%w; kong id restore failed: %v", cause, rbErr)
		} else {
			cause = fmt.Errorf("%w; kong restored to last success", cause)
		}
	} else {
		empty := model.Snapshot{Environment: desired.Environment}
		if rbErr := s.gateway.DeleteExtras(ctx, desired, empty); rbErr != nil {
			cause = fmt.Errorf("%w; kong cleanup failed: %v", cause, rbErr)
		} else if rbErr := s.gateway.RestoreKongIDs(ctx, empty, desired); rbErr != nil {
			cause = fmt.Errorf("%w; kong id restore failed: %v", cause, rbErr)
		}
	}
	if finishErr := s.finishDeployment(ctx, job, "", cause); finishErr != nil {
		return model.DeployResult{Deployment: job, Validate: checked}, fmt.Errorf("%w; mark deployment failed: %v", cause, finishErr)
	}
	return model.DeployResult{Deployment: job, Validate: checked}, cause
}

func (s *ConfigService) takePendingPublish(ctx context.Context, tenantID, env string) (*model.Deployment, error) {
	if s.deployments == nil {
		return nil, nil
	}
	list, err := s.deployments.List(ctx, tenantID, env)
	if err != nil {
		return nil, err
	}
	var best *model.Deployment
	for i := range list {
		item := list[i]
		if item.Status != model.DeploymentStatusPending || item.Action != model.DeploymentActionPublish {
			continue
		}
		if best == nil || item.CreatedAt.After(best.CreatedAt) {
			copy := item
			best = &copy
		}
	}
	return best, nil
}

func (s *ConfigService) resumeDeployment(ctx context.Context, job *model.Deployment) error {
	if job == nil || s.deployments == nil {
		return nil
	}
	now := time.Now().UTC()
	job.Status = model.DeploymentStatusRunning
	job.FailureReason = ""
	job.FinishedAt = nil
	job.StartedAt = &now
	job.Logs += now.Format(time.RFC3339) + " running pending publish\n"
	return s.deployments.Update(ctx, job)
}

func (s *ConfigService) beginPendingDeployment(ctx context.Context, tenantID, env, userID, action, clusterID, revisionID, note string) (*model.Deployment, error) {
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
		RevisionID:  revisionID,
		Action:      action,
		Status:      model.DeploymentStatusPending,
		Logs:        now.Format(time.RFC3339) + " pending " + action + "\n",
		CreatedBy:   userID,
	}
	if strings.TrimSpace(note) != "" {
		job.Logs += now.Format(time.RFC3339) + " " + note + "\n"
	}
	if err := s.deployments.Create(ctx, job); err != nil {
		return nil, err
	}
	return job, nil
}

func (s *ConfigService) deployBaseline(ctx context.Context, tenantID, env string) (*model.Snapshot, error) {
	snap, ok, err := s.LatestSucceededSnapshot(ctx, tenantID, env)
	if err != nil {
		return nil, err
	}
	if ok {
		return snap, nil
	}
	published, err := s.latestPublished(ctx, tenantID, env)
	if err != nil {
		return nil, err
	}
	if published != nil && snapshotHasKongIDs(*published) {
		return published, nil
	}
	return nil, nil
}

// LatestSucceededSnapshot returns the revision captured by the last successful Deployment.
func (s *ConfigService) LatestSucceededSnapshot(ctx context.Context, tenantID, env string) (*model.Snapshot, bool, error) {
	if s.deployments == nil {
		return nil, false, nil
	}
	list, err := s.deployments.List(ctx, tenantID, env)
	if err != nil {
		return nil, false, err
	}
	var best *model.Deployment
	for i := range list {
		item := list[i]
		if item.Status != model.DeploymentStatusSucceeded || strings.TrimSpace(item.RevisionID) == "" {
			continue
		}
		if best == nil || item.CreatedAt.After(best.CreatedAt) {
			copy := item
			best = &copy
		}
	}
	if best == nil {
		return nil, false, nil
	}
	version, err := s.configs.Get(ctx, best.RevisionID)
	if err != nil {
		return nil, false, err
	}
	var snap model.Snapshot
	if err := json.Unmarshal([]byte(version.ConfigSnapshot), &snap); err != nil {
		return nil, false, fmt.Errorf("%w: stored snapshot: %v", ErrInvalid, err)
	}
	snap = normalizeSnapshot(snap, *version)
	return &snap, true, nil
}

func (s *ConfigService) recordRevision(ctx context.Context, tenantID, env, userID, summary string, snap model.Snapshot) (*model.ConfigVersion, error) {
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
	snap.ClusterID = clusterID
	if len(snap.ResourceKinds) == 0 {
		if s.gateway.ManagesMCP() {
			snap.ResourceKinds = append([]string(nil), model.SnapshotResourceKinds...)
		} else {
			snap.ResourceKinds = append([]string(nil), model.LegacySnapshotResourceKinds...)
		}
	}
	raw, err := json.Marshal(snap)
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
		ResourceKinds:  append([]string(nil), snap.ResourceKinds...),
		ChangeSummary:  summary,
		CreatedBy:      userID,
	}
	if err := s.configs.Create(ctx, version); err != nil {
		return nil, err
	}
	publishedAt := time.Now().UTC()
	if err := s.configs.UpdateStatus(ctx, version.ID, "published", &publishedAt); err != nil {
		return nil, err
	}
	version.Status = "published"
	version.PublishedAt = &publishedAt
	if err := recordChange(ctx, s.auditor, "config.deploy", "config_version", version.ID, tenantID, nil, version); err != nil {
		return nil, err
	}
	return version, nil
}

// RestoreKongIDs writes Kong identifiers from the last successful snapshot back
// onto desired-state rows after a failed Deploy restored Kong.
func (s *GatewayService) RestoreKongIDs(ctx context.Context, previous, desired model.Snapshot) error {
	prevServices := map[string]model.Service{}
	for _, svc := range previous.Services {
		prevServices[svc.ID] = svc
	}
	for _, svc := range desired.Services {
		current, err := s.services.GetByID(ctx, svc.ID)
		if err != nil {
			continue
		}
		want := ""
		if prev, ok := prevServices[svc.ID]; ok {
			want = prev.KongID
		}
		if current.KongID == want {
			continue
		}
		current.KongID = want
		if err := s.services.Update(ctx, current); err != nil {
			return err
		}
	}
	prevRoutes := map[string]model.Route{}
	for _, rt := range previous.Routes {
		prevRoutes[rt.ID] = rt
	}
	for _, rt := range desired.Routes {
		current, err := s.routes.GetByID(ctx, rt.ID)
		if err != nil {
			continue
		}
		want := ""
		if prev, ok := prevRoutes[rt.ID]; ok {
			want = prev.KongID
		}
		if current.KongID == want {
			continue
		}
		current.KongID = want
		if err := s.routes.Update(ctx, current); err != nil {
			return err
		}
	}
	prevPlugins := map[string]model.Plugin{}
	for _, plugin := range previous.Plugins {
		prevPlugins[plugin.ID] = plugin
	}
	for _, plugin := range desired.Plugins {
		current, err := s.plugins.GetByID(ctx, plugin.ID)
		if err != nil {
			continue
		}
		want := ""
		if prev, ok := prevPlugins[plugin.ID]; ok {
			want = prev.KongID
		}
		if current.KongID == want {
			continue
		}
		current.KongID = want
		if err := s.plugins.Update(ctx, current); err != nil {
			return err
		}
	}
	if s.mcp == nil {
		return nil
	}
	return s.mcp.RestoreKongIDs(ctx, previous, desired)
}

func snapshotHasKongIDs(snap model.Snapshot) bool {
	for _, svc := range snap.Services {
		if svc.KongID != "" {
			return true
		}
	}
	for _, rt := range snap.Routes {
		if rt.KongID != "" {
			return true
		}
	}
	for _, plugin := range snap.Plugins {
		if plugin.KongID != "" {
			return true
		}
	}
	for _, server := range snap.MCPServers {
		if server.KongServiceID != "" || server.KongRouteID != "" {
			return true
		}
	}
	return false
}
