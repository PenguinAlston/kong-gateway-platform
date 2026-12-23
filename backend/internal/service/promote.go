package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

// PromoteEnvironment copies source config into the target environment, records a
// target revision, and creates a Deployment. Production follows the same
// approve / Deploy / verify path as a normal prod release.
func (s *ConfigService) PromoteEnvironment(ctx context.Context, tenantID, from, to, userID string, overrides []model.UpstreamOverride) (model.PromoteResult, error) {
	if tenantID == "" {
		return model.PromoteResult{}, fmt.Errorf("%w: tenant_id is required", ErrInvalid)
	}
	diff, err := s.gateway.SyncEnvironment(ctx, tenantID, from, to, overrides)
	if err != nil {
		return model.PromoteResult{}, err
	}
	result := model.PromoteResult{Status: "promoted", From: from, To: to, Diff: diff}

	if to == "prod" {
		if err := s.ensureDeployApproved(ctx, tenantID, to); err != nil {
			if !errors.Is(err, ErrForbidden) {
				return result, err
			}
			pending, pendingErr := s.recordPendingPromotion(ctx, tenantID, from, to, userID)
			if pendingErr != nil {
				return result, pendingErr
			}
			result.Status = "pending_deploy"
			result.Revision = pending.Revision
			result.Deployment = pending.Deployment
			result.DeployRequired = true
			result.ApprovalRequired = true
			return result, nil
		}
	}

	deployed, err := s.Deploy(ctx, tenantID, to, userID, fmt.Sprintf("promote from %s to %s", from, to))
	result.Revision = deployed.Revision
	result.Deployment = deployed.Deployment
	result.Validate = deployed.Validate
	result.Verify = deployed.Verify
	if err != nil {
		return result, err
	}
	result.Status = "deployed"
	return result, nil
}

func (s *ConfigService) recordPendingPromotion(ctx context.Context, tenantID, from, to, userID string) (model.PromoteResult, error) {
	snap, err := s.gateway.Snapshot(ctx, tenantID, to)
	if err != nil {
		return model.PromoteResult{}, err
	}
	version, err := s.recordRevision(ctx, tenantID, to, userID, fmt.Sprintf("promote from %s to %s", from, to), snap)
	if err != nil {
		return model.PromoteResult{}, err
	}
	job, err := s.beginPendingDeployment(ctx, tenantID, to, userID, model.DeploymentActionPublish, version.ClusterID, version.ID, "waiting for prod approval and Deploy")
	if err != nil {
		return model.PromoteResult{}, err
	}
	return model.PromoteResult{Revision: version, Deployment: job}, nil
}
