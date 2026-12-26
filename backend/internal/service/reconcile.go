package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

// ReconcileCluster re-applies the last successful revision to Kong as an explicit Deployment.
// It does not rewrite prod desired drafts, does not delete untagged foreign objects, and records audit.
func (s *ConfigService) ReconcileCluster(ctx context.Context, tenantID, env, userID string) (model.ReconcileResult, error) {
	if err := requireTenantID(tenantID); err != nil {
		return model.ReconcileResult{}, err
	}
	env, err := NormalizeEnv(env)
	if err != nil {
		return model.ReconcileResult{}, err
	}
	desired, revision, err := s.requireReconcileRevision(ctx, tenantID, env)
	if err != nil {
		return model.ReconcileResult{}, err
	}
	if err := s.ensureReconcileApproved(ctx, tenantID, env, desired); err != nil {
		return model.ReconcileResult{}, err
	}
	before, err := s.DetectDrift(ctx, tenantID, env)
	if err != nil {
		return model.ReconcileResult{}, err
	}
	unlock, err := s.lockDeploy(ctx, tenantID, env)
	if err != nil {
		return model.ReconcileResult{Drift: before}, err
	}
	defer unlock()
	job, err := s.beginDeployment(ctx, tenantID, env, userID, model.DeploymentActionReconcile, revision.ClusterID)
	if err != nil {
		return model.ReconcileResult{Drift: before}, err
	}
	return s.runReconcile(ctx, job, tenantID, env, revision, desired, before)
}

// RetryReconcile re-runs a failed reconcile job against the last successful revision.
func (s *ConfigService) RetryReconcile(ctx context.Context, tenantID, deploymentID, userID string) (model.ReconcileResult, error) {
	if s.deployments == nil {
		return model.ReconcileResult{}, fmt.Errorf("%w: deployments are not configured", ErrInvalid)
	}
	job, err := s.deployments.Get(ctx, deploymentID)
	if err != nil {
		return model.ReconcileResult{}, err
	}
	if err := authorize(job.TenantID, tenantID); err != nil {
		return model.ReconcileResult{}, err
	}
	if job.Status != model.DeploymentStatusFailed {
		return model.ReconcileResult{}, fmt.Errorf("%w: only failed deployments can be retried", ErrInvalid)
	}
	if job.Action != model.DeploymentActionReconcile {
		return model.ReconcileResult{}, fmt.Errorf("%w: only failed reconcile jobs can be retried", ErrInvalid)
	}
	desired, revision, err := s.requireReconcileRevision(ctx, job.TenantID, job.Environment)
	if err != nil {
		return model.ReconcileResult{}, err
	}
	if err := s.ensureReconcileApproved(ctx, job.TenantID, job.Environment, desired); err != nil {
		return model.ReconcileResult{}, err
	}
	before, err := s.DetectDrift(ctx, job.TenantID, job.Environment)
	if err != nil {
		return model.ReconcileResult{}, err
	}
	unlock, err := s.lockDeploy(ctx, job.TenantID, job.Environment)
	if err != nil {
		return model.ReconcileResult{Drift: before}, err
	}
	defer unlock()
	now := time.Now().UTC()
	job.Status = model.DeploymentStatusRunning
	job.FailureReason = ""
	job.FinishedAt = nil
	job.StartedAt = &now
	job.Logs += now.Format(time.RFC3339) + " retrying failed reconcile\n"
	if err := s.deployments.Update(ctx, job); err != nil {
		return model.ReconcileResult{Deployment: job, Drift: before}, err
	}
	return s.runReconcile(ctx, job, job.TenantID, job.Environment, revision, desired, before)
}

func (s *ConfigService) runReconcile(ctx context.Context, job *model.Deployment, tenantID, env string, revision *model.ConfigVersion, desired model.Snapshot, before model.DriftReport) (model.ReconcileResult, error) {
	s.appendDeploymentLog(ctx, job, "reconciling last successful revision "+revision.ID)
	s.appendDeploymentLog(ctx, job, fmt.Sprintf("drift before reconcile: missing=%d extra=%d mismatched=%d foreign=%d", len(before.Missing), len(before.Extra), len(before.Mismatched), len(before.Foreign)))
	if err := s.gateway.Reconcile(ctx, desired); err != nil {
		return s.failReconcile(ctx, job, before, err)
	}
	refreshed, err := s.gateway.RefreshKongIDs(ctx, desired)
	if err != nil {
		return s.failReconcile(ctx, job, before, err)
	}
	desired = refreshed
	if err := s.gateway.DeleteOwnedExtras(ctx, tenantID, env, desired); err != nil {
		return s.failReconcile(ctx, job, before, err)
	}
	s.appendDeploymentLog(ctx, job, "verifying kong objects against last successful revision")
	verified, err := s.gateway.VerifyKong(ctx, desired)
	if err != nil {
		return s.failReconcile(ctx, job, before, err)
	}
	s.storeVerify(ctx, job, verified)
	if !verified.OK {
		return s.failReconcile(ctx, job, before, verifyFailure(verified))
	}
	if err := s.finishDeployment(ctx, job, revision.ID, nil); err != nil {
		return model.ReconcileResult{Deployment: job, Revision: revision, Drift: before, Verify: verified}, err
	}
	after, driftErr := s.DetectDrift(ctx, tenantID, env)
	if driftErr != nil {
		after = before
	}
	if err := recordChange(ctx, s.auditor, "config.reconcile", "deployment", job.ID, tenantID, before, after); err != nil {
		return model.ReconcileResult{Deployment: job, Revision: revision, Drift: after, Verify: verified}, err
	}
	s.appendDeploymentLog(ctx, job, "recorded reconcile audit")
	return model.ReconcileResult{Deployment: job, Revision: revision, Drift: after, Verify: verified}, nil
}

func (s *ConfigService) failReconcile(ctx context.Context, job *model.Deployment, before model.DriftReport, cause error) (model.ReconcileResult, error) {
	if finishErr := s.finishDeployment(ctx, job, "", cause); finishErr != nil {
		return model.ReconcileResult{Deployment: job, Drift: before}, fmt.Errorf("%w; mark deployment failed: %v", cause, finishErr)
	}
	return model.ReconcileResult{Deployment: job, Drift: before}, cause
}

func (s *ConfigService) requireReconcileRevision(ctx context.Context, tenantID, env string) (model.Snapshot, *model.ConfigVersion, error) {
	snap, revisionID, ok, err := s.latestSucceededRevision(ctx, tenantID, env)
	if err != nil {
		return model.Snapshot{}, nil, err
	}
	if !ok || strings.TrimSpace(revisionID) == "" {
		return model.Snapshot{}, nil, fmt.Errorf("%w: reconcile requires a successful deployment revision", ErrInvalid)
	}
	version, err := s.configs.Get(ctx, revisionID)
	if err != nil {
		return model.Snapshot{}, nil, err
	}
	return snap, version, nil
}

func (s *ConfigService) ensureReconcileApproved(ctx context.Context, tenantID, env string, desired model.Snapshot) error {
	if FastApply(env) || env != "prod" {
		return nil
	}
	policy, err := s.EffectivePolicy(ctx, tenantID)
	if err != nil {
		return err
	}
	if !policy.RequireProdApproval {
		return nil
	}
	if s.release == nil {
		return fmt.Errorf("%w: prod reconcile requires approval", ErrForbidden)
	}
	hash := DesiredStateHash(desired)
	list, err := s.release.ListApprovals(ctx, tenantID, env)
	if err != nil {
		return err
	}
	for _, item := range list {
		if item.Status != model.ApprovalStatusApproved || item.DesiredHash != hash {
			continue
		}
		if item.DecidedBy == "" || item.DecidedBy == item.RequestedBy {
			continue
		}
		return nil
	}
	return fmt.Errorf("%w: prod reconcile requires an approver distinct from the editor", ErrForbidden)
}

// RequestReconcileApproval records a pending prod approval for the last successful revision hash.
func (s *ConfigService) RequestReconcileApproval(ctx context.Context, tenantID, env, userID string) (*model.ReleaseApproval, error) {
	if err := requireTenantID(tenantID); err != nil {
		return nil, err
	}
	env, err := NormalizeEnv(env)
	if err != nil {
		return nil, err
	}
	if FastApply(env) {
		return nil, fmt.Errorf("%w: development fast-apply skips approve", ErrInvalid)
	}
	if env != "prod" {
		return nil, fmt.Errorf("%w: approval is only required for prod Deploy", ErrInvalid)
	}
	if s.release == nil {
		return nil, fmt.Errorf("%w: release policy is not configured", ErrInvalid)
	}
	desired, _, err := s.requireReconcileRevision(ctx, tenantID, env)
	if err != nil {
		return nil, err
	}
	hash := DesiredStateHash(desired)
	existing, err := s.release.ListApprovals(ctx, tenantID, env)
	if err != nil {
		return nil, err
	}
	for i := range existing {
		item := existing[i]
		if item.DesiredHash == hash && (item.Status == model.ApprovalStatusPending || item.Status == model.ApprovalStatusApproved) {
			copy := item
			return &copy, nil
		}
	}
	item := &model.ReleaseApproval{
		TenantID:    tenantID,
		Environment: env,
		Status:      model.ApprovalStatusPending,
		DesiredHash: hash,
		RequestedBy: userID,
	}
	if err := s.release.CreateApproval(ctx, item); err != nil {
		return nil, err
	}
	if err := recordChange(ctx, s.auditor, "config.approval.request", "release_approval", item.ID, tenantID, nil, item); err != nil {
		return nil, err
	}
	return item, nil
}

// DeleteOwnedExtras removes Kong objects owned by this tenant and environment that
// are not in the desired revision. Untagged foreign objects are left in place.
func (s *GatewayService) DeleteOwnedExtras(ctx context.Context, tenantID, env string, desired model.Snapshot) error {
	if s == nil || s.kong == nil {
		return fmt.Errorf("%w: kong client is required", ErrInvalid)
	}
	keepServices := map[string]bool{}
	keepRoutes := map[string]bool{}
	keepPlugins := map[string]bool{}
	for _, svc := range desired.Services {
		if svc.KongID != "" {
			keepServices[svc.KongID] = true
		}
	}
	for _, rt := range desired.Routes {
		if rt.KongID != "" {
			keepRoutes[rt.KongID] = true
		}
	}
	for _, plugin := range desired.Plugins {
		if plugin.KongID != "" {
			keepPlugins[plugin.KongID] = true
		}
	}
	if model.SnapshotManagesMCP(desired) {
		for _, server := range desired.MCPServers {
			if server.KongServiceID != "" {
				keepServices[server.KongServiceID] = true
			}
			if server.KongRouteID != "" {
				keepRoutes[server.KongRouteID] = true
			}
			for _, id := range []string{server.KongAuthPluginID, server.KongRatePluginID, server.KongTransformPluginID, server.KongLogPluginID} {
				if id != "" {
					keepPlugins[id] = true
				}
			}
		}
	}
	plugins, err := s.kong.ListPlugins(ctx)
	if err != nil {
		return err
	}
	routes, err := s.kong.ListRoutes(ctx)
	if err != nil {
		return err
	}
	services, err := s.kong.ListServices(ctx)
	if err != nil {
		return err
	}
	for _, plugin := range plugins {
		if keepPlugins[plugin.ID] || !ownedExtra(plugin.Tags, tenantID, env) {
			continue
		}
		if err := s.kong.DeletePlugin(ctx, plugin.ID); err != nil {
			return err
		}
	}
	for _, route := range routes {
		if keepRoutes[route.ID] || !ownedExtra(route.Tags, tenantID, env) {
			continue
		}
		if err := s.kong.DeleteRoute(ctx, route.ID); err != nil {
			return err
		}
	}
	for _, svc := range services {
		if keepServices[svc.ID] || !ownedExtra(svc.Tags, tenantID, env) {
			continue
		}
		if err := s.kong.DeleteService(ctx, svc.ID); err != nil {
			return err
		}
	}
	if s.upstreams != nil && model.SnapshotManagesGatewayUpstreams(desired) {
		keepUpstreams := map[string]bool{}
		for _, item := range desired.GatewayUpstreams {
			if item.KongID != "" {
				keepUpstreams[item.KongID] = true
			}
		}
		liveUpstreams, err := s.kong.ListUpstreams(ctx)
		if err != nil {
			return err
		}
		for _, item := range liveUpstreams {
			if keepUpstreams[item.ID] || !ownedExtra(item.Tags, tenantID, env) {
				continue
			}
			if err := s.kong.DeleteUpstream(ctx, item.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func ownedExtra(tags []string, tenantID, env string) bool {
	info := parseKongTags(tags)
	if info.foreign || !info.platform {
		return false
	}
	if info.tenant != tenantID {
		return false
	}
	if info.env != "" && info.env != env {
		return false
	}
	return true
}
