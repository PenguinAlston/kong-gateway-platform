package service

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

func (s *GatewayService) enforceRouteQuota(ctx context.Context, tenantID string) error {
	if s.tenants == nil {
		return nil
	}
	tenant, err := s.tenants.GetByID(ctx, tenantID)
	if err != nil {
		return err
	}
	if tenant.QuotaRoutes <= 0 {
		return nil
	}
	count, err := s.routes.Count(ctx, tenantID)
	if err != nil {
		return err
	}
	if count >= tenant.QuotaRoutes {
		return fmt.Errorf("%w: route quota exceeded (%d)", ErrInvalid, tenant.QuotaRoutes)
	}
	return nil
}

func (s *GatewayService) applyRouteControls(ctx context.Context, rt *model.Route) error {
	second := 0
	if s.tenants != nil {
		tenant, err := s.tenants.GetByID(ctx, rt.TenantID)
		if err != nil {
			return err
		}
		second = tenant.QuotaQPS
	}
	if second > 0 {
		if err := s.setRouteRateLimit(ctx, rt, second, 0); err != nil {
			return err
		}
	}
	if s.usageIngest == "" {
		return nil
	}
	raw, err := json.Marshal(map[string]any{
		"http_endpoint": s.usageIngest,
		"method":        "POST",
		"timeout":       1000,
		"keepalive":     1000,
		"content_type":  "application/json",
		"headers":       map[string]string{"X-Usage-Token": s.usageToken},
	})
	if err != nil {
		return err
	}
	return s.ensureRoutePlugin(ctx, rt, "http-log", string(raw))
}

func (s *GatewayService) SetRouteRateLimit(ctx context.Context, routeID, callerTenant string, second, minute int) error {
	rt, err := s.routes.GetByID(ctx, routeID)
	if err != nil {
		return err
	}
	if err := authorize(rt.TenantID, callerTenant); err != nil {
		return err
	}
	return s.setRouteRateLimit(ctx, rt, second, minute)
}

// setRouteRateLimit attaches the rate-limiting plugin to a route the caller has
// already been cleared for. Route creation and quota re-application reach routes
// through paths of their own and must not go back through caller authorization.
func (s *GatewayService) setRouteRateLimit(ctx context.Context, rt *model.Route, second, minute int) error {
	if second < 0 || minute < 0 {
		return fmt.Errorf("%w: rate limits must be zero or positive", ErrInvalid)
	}
	if s.tenants != nil && second > 0 {
		tenant, err := s.tenants.GetByID(ctx, rt.TenantID)
		if err != nil {
			return err
		}
		if tenant.QuotaQPS > 0 && second > tenant.QuotaQPS {
			return fmt.Errorf("%w: second limit exceeds tenant quota_qps %d", ErrInvalid, tenant.QuotaQPS)
		}
	}
	config := map[string]any{
		"policy":         "local",
		"limit_by":       "consumer",
		"fault_tolerant": true,
	}
	if second > 0 {
		config["second"] = second
	}
	if minute > 0 {
		config["minute"] = minute
	}
	if second == 0 && minute == 0 {
		return fmt.Errorf("%w: set second or minute", ErrInvalid)
	}
	raw, err := json.Marshal(config)
	if err != nil {
		return err
	}
	if err := s.ensureRoutePlugin(ctx, rt, "rate-limiting", string(raw)); err != nil {
		return err
	}
	return recordChange(ctx, s.auditor, "route.rate_limit", "route", rt.ID, rt.TenantID, nil, map[string]any{
		"second": second, "minute": minute,
	})
}

// RouteQuota reports a tenant's route limit and how many routes already count
// against it. A limit of zero means the tenant is not capped.
func (s *GatewayService) RouteQuota(ctx context.Context, tenantID string) (limit, used int, err error) {
	if s.tenants == nil {
		return 0, 0, nil
	}
	tenant, err := s.tenants.GetByID(ctx, tenantID)
	if err != nil {
		return 0, 0, err
	}
	used, err = s.routes.Count(ctx, tenantID)
	if err != nil {
		return 0, 0, err
	}
	return tenant.QuotaRoutes, used, nil
}

func (s *GatewayService) ensureRoutePlugin(ctx context.Context, rt *model.Route, pluginName, configJSON string) error {
	existing, err := s.plugins.ListByRoute(ctx, rt.ID)
	if err != nil {
		return err
	}
	for i := range existing {
		if existing[i].PluginName != pluginName {
			continue
		}
		existing[i].Config = configJSON
		existing[i].Enabled = true
		existing[i].Status = "active"
		if err := s.plugins.Update(ctx, &existing[i]); err != nil {
			return err
		}
		if !LiveSync(existing[i].Environment) {
			return nil
		}
		return s.pushPlugin(ctx, &existing[i])
	}
	return s.CreatePlugin(ctx, &model.Plugin{
		TenantID:    rt.TenantID,
		Name:        pluginName,
		PluginName:  pluginName,
		ServiceID:   rt.ServiceID,
		RouteID:     rt.ID,
		Config:      configJSON,
		Enabled:     true,
		Source:      "system",
		Environment: rt.Environment,
		Status:      "active",
	})
}

func (s *GatewayService) rollbackRoute(ctx context.Context, rt *model.Route, cause error) error {
	if rt.KongID != "" {
		if delErr := s.kong.DeleteRoute(ctx, rt.KongID); delErr != nil {
			cause = fmt.Errorf("%w; kong cleanup: %v", cause, delErr)
		}
	}
	return rolledBack(cause, s.routes.Delete(ctx, rt.ID))
}

func (s *GatewayService) ReapplyQuota(ctx context.Context, tenantID string) error {
	if s.tenants == nil {
		return nil
	}
	tenant, err := s.tenants.GetByID(ctx, tenantID)
	if err != nil {
		return err
	}
	if tenant.QuotaQPS <= 0 {
		return nil
	}
	routes, err := s.routes.List(ctx, tenantID, "")
	if err != nil {
		return err
	}
	for _, route := range routes {
		if err := s.SetRouteRateLimit(ctx, route.ID, tenantID, tenant.QuotaQPS, 0); err != nil {
			return err
		}
	}
	return nil
}
