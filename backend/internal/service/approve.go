package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

// ReleaseStore persists tenant/platform approval policy and approval records.
type ReleaseStore interface {
	GetPlatformPolicy(ctx context.Context) (*model.ReleasePolicy, error)
	GetTenantPolicy(ctx context.Context, tenantID string) (*model.ReleasePolicy, error)
	UpsertPolicy(ctx context.Context, policy *model.ReleasePolicy) error
	CreateApproval(ctx context.Context, item *model.ReleaseApproval) error
	UpdateApproval(ctx context.Context, item *model.ReleaseApproval) error
	GetApproval(ctx context.Context, id string) (*model.ReleaseApproval, error)
	ListApprovals(ctx context.Context, tenantID, env string) ([]model.ReleaseApproval, error)
}

func (s *ConfigService) SetRelease(store ReleaseStore) {
	s.release = store
}

// EffectivePolicy returns the tenant override when present, otherwise the platform policy.
func (s *ConfigService) EffectivePolicy(ctx context.Context, tenantID string) (model.ReleasePolicy, error) {
	fallback := model.ReleasePolicy{ID: model.PlatformPolicyID, Source: "platform"}
	if s.release == nil {
		return fallback, nil
	}
	if strings.TrimSpace(tenantID) != "" {
		tenantPolicy, err := s.release.GetTenantPolicy(ctx, tenantID)
		if err == nil {
			return *tenantPolicy, nil
		}
		if !errors.Is(err, repository.ErrNotFound) {
			return model.ReleasePolicy{}, err
		}
	}
	platform, err := s.release.GetPlatformPolicy(ctx)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return fallback, nil
		}
		return model.ReleasePolicy{}, err
	}
	return *platform, nil
}

// UpdatePolicy stores a tenant or platform approval policy.
func (s *ConfigService) UpdatePolicy(ctx context.Context, tenantID, userID, role string, requireProdApproval bool, platformScope bool) (model.ReleasePolicy, error) {
	if s.release == nil {
		return model.ReleasePolicy{}, fmt.Errorf("%w: release policy is not configured", ErrInvalid)
	}
	policy := &model.ReleasePolicy{
		RequireProdApproval: requireProdApproval,
		UpdatedBy:           userID,
	}
	if platformScope {
		if role != "platform_admin" {
			return model.ReleasePolicy{}, ErrForbidden
		}
		policy.ID = model.PlatformPolicyID
		policy.Source = "platform"
	} else {
		if err := requireTenantID(tenantID); err != nil {
			return model.ReleasePolicy{}, err
		}
		if role != "platform_admin" && role != "tenant_admin" {
			return model.ReleasePolicy{}, ErrForbidden
		}
		policy.TenantID = tenantID
		policy.Source = "tenant"
	}
	before, _ := s.EffectivePolicy(ctx, tenantID)
	if err := s.release.UpsertPolicy(ctx, policy); err != nil {
		return model.ReleasePolicy{}, err
	}
	if err := recordChange(ctx, s.auditor, "release.policy.update", "release_policy", policy.ID, tenantID, before, policy); err != nil {
		return model.ReleasePolicy{}, err
	}
	return *policy, nil
}

// RequestApproval records a pending prod approval for the current desired-state hash.
func (s *ConfigService) RequestApproval(ctx context.Context, tenantID, env, userID string) (*model.ReleaseApproval, error) {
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
	hash, err := s.desiredHash(ctx, tenantID, env)
	if err != nil {
		return nil, err
	}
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

func (s *ConfigService) ListApprovals(ctx context.Context, tenantID, env string) ([]model.ReleaseApproval, error) {
	if err := requireTenantID(tenantID); err != nil {
		return nil, err
	}
	env, err := optionalEnv(env)
	if err != nil {
		return nil, err
	}
	if s.release == nil {
		return []model.ReleaseApproval{}, nil
	}
	return s.release.ListApprovals(ctx, tenantID, env)
}

// Approve records an approver distinct from the editor.
func (s *ConfigService) Approve(ctx context.Context, tenantID, approvalID, userID string) (*model.ReleaseApproval, error) {
	return s.decideApproval(ctx, tenantID, approvalID, userID, model.ApprovalStatusApproved, "")
}

// Reject records a rejection of a pending prod approval.
func (s *ConfigService) Reject(ctx context.Context, tenantID, approvalID, userID, reason string) (*model.ReleaseApproval, error) {
	return s.decideApproval(ctx, tenantID, approvalID, userID, model.ApprovalStatusRejected, reason)
}

func (s *ConfigService) decideApproval(ctx context.Context, tenantID, approvalID, userID, status, reason string) (*model.ReleaseApproval, error) {
	if s.release == nil {
		return nil, fmt.Errorf("%w: release policy is not configured", ErrInvalid)
	}
	item, err := s.release.GetApproval(ctx, approvalID)
	if err != nil {
		return nil, err
	}
	if err := authorize(item.TenantID, tenantID); err != nil {
		return nil, err
	}
	if item.Status != model.ApprovalStatusPending {
		return nil, fmt.Errorf("%w: approval is not pending", ErrInvalid)
	}
	if strings.TrimSpace(userID) == "" {
		return nil, fmt.Errorf("%w: approver is required", ErrInvalid)
	}
	if userID == item.RequestedBy {
		return nil, fmt.Errorf("%w: approver must be distinct from the editor", ErrForbidden)
	}
	before := *item
	now := time.Now().UTC()
	item.Status = status
	item.DecidedBy = userID
	item.Reason = strings.TrimSpace(reason)
	item.DecidedAt = &now
	if err := s.release.UpdateApproval(ctx, item); err != nil {
		return nil, err
	}
	action := "config.approve"
	if status == model.ApprovalStatusRejected {
		action = "config.reject"
	}
	if err := recordChange(ctx, s.auditor, action, "release_approval", item.ID, item.TenantID, before, item); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *ConfigService) ensureDeployApproved(ctx context.Context, tenantID, env string) error {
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
		return fmt.Errorf("%w: prod deploy requires approval", ErrForbidden)
	}
	hash, err := s.desiredHash(ctx, tenantID, env)
	if err != nil {
		return err
	}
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
	return fmt.Errorf("%w: prod deploy requires an approver distinct from the editor", ErrForbidden)
}

func (s *ConfigService) desiredHash(ctx context.Context, tenantID, env string) (string, error) {
	snap, err := s.gateway.Snapshot(ctx, tenantID, env)
	if err != nil {
		return "", err
	}
	return DesiredStateHash(snap), nil
}

// DesiredStateHash fingerprints desired fields used for approval, ignoring Kong IDs.
func DesiredStateHash(snap model.Snapshot) string {
	type svc struct {
		ID, Name, Protocol, Host, Path, Status, Environment string
		Port                                                int
	}
	type route struct {
		ID, ServiceID, Name, Paths, Methods, Status, Environment string
		StripPath                                                bool
	}
	type plugin struct {
		ID, Name, PluginName, ServiceID, RouteID, Config, Environment, Status string
		Enabled                                                               bool
	}
	type mcp struct {
		ID, Name, Slug, Mode, Transport, UpstreamID, UpstreamURL, GatewayPath, AuthType, Status, Env string
		RateLimitRPM                                                                                 *int
		ReadTimeoutMs, WriteTimeoutMs, ConnectTimeoutMs                                              int
	}
	payload := struct {
		Services []svc    `json:"services"`
		Routes   []route  `json:"routes"`
		Plugins  []plugin `json:"plugins"`
		MCP      []mcp    `json:"mcp"`
	}{}
	for _, item := range snap.Services {
		payload.Services = append(payload.Services, svc{item.ID, item.Name, item.Protocol, item.Host, item.Path, item.Status, item.Environment, item.Port})
	}
	for _, item := range snap.Routes {
		payload.Routes = append(payload.Routes, route{item.ID, item.ServiceID, item.Name, item.Paths, item.Methods, item.Status, item.Environment, item.StripPath})
	}
	for _, item := range snap.Plugins {
		payload.Plugins = append(payload.Plugins, plugin{item.ID, item.Name, item.PluginName, item.ServiceID, item.RouteID, item.Config, item.Environment, item.Status, item.Enabled})
	}
	for _, item := range snap.MCPServers {
		payload.MCP = append(payload.MCP, mcp{item.ID, item.Name, item.Slug, item.Mode, item.Transport, item.UpstreamID, item.UpstreamURL, item.GatewayPath, item.AuthType, item.Status, item.Env, item.RateLimitRPM, item.ReadTimeoutMs, item.WriteTimeoutMs, item.ConnectTimeoutMs})
	}
	sort.Slice(payload.Services, func(i, j int) bool { return payload.Services[i].ID < payload.Services[j].ID })
	sort.Slice(payload.Routes, func(i, j int) bool { return payload.Routes[i].ID < payload.Routes[j].ID })
	sort.Slice(payload.Plugins, func(i, j int) bool { return payload.Plugins[i].ID < payload.Plugins[j].ID })
	sort.Slice(payload.MCP, func(i, j int) bool { return payload.MCP[i].ID < payload.MCP[j].ID })
	raw, err := json.Marshal(payload)
	if err != nil {
		sum := sha256.Sum256([]byte(fmt.Sprintf("%v", payload)))
		return hex.EncodeToString(sum[:])
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
