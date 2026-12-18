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
		if err := s.SetRouteRateLimit(ctx, rt.ID, "", second, 0); err != nil {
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
	if callerTenant != "" {
		if err := authorize(rt.TenantID, callerTenant); err != nil {
			return err
		}
	}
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
	return s.ensureRoutePlugin(ctx, rt, "rate-limiting", string(raw))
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
		if err := s.SetRouteRateLimit(ctx, route.ID, "", tenant.QuotaQPS, 0); err != nil {
			return err
		}
	}
	return nil
}

func (s *GatewayService) SyncEnvironment(ctx context.Context, tenantID, from, to string) error {
	from, err := NormalizeEnv(from)
	if err != nil {
		return err
	}
	to, err = NormalizeEnv(to)
	if err != nil {
		return err
	}
	if from == to {
		return fmt.Errorf("%w: source and target environments must differ", ErrInvalid)
	}
	source, err := s.Snapshot(ctx, tenantID, from)
	if err != nil {
		return err
	}
	target, err := s.Snapshot(ctx, tenantID, to)
	if err != nil {
		return err
	}
	existingServices := map[string]model.Service{}
	for _, svc := range target.Services {
		existingServices[svc.Name] = svc
	}
	serviceIDs := map[string]string{}
	for _, svc := range source.Services {
		if current, ok := existingServices[svc.Name]; ok {
			serviceIDs[svc.ID] = current.ID
			continue
		}
		created := svc
		created.ID = ""
		created.KongID = ""
		created.Environment = to
		if err := s.CreateService(ctx, &created); err != nil {
			return err
		}
		serviceIDs[svc.ID] = created.ID
	}
	existingRoutes := map[string]bool{}
	for _, rt := range target.Routes {
		existingRoutes[rt.Name] = true
	}
	for _, rt := range source.Routes {
		if existingRoutes[rt.Name] {
			continue
		}
		paths, err := decodeList(rt.Paths)
		if err != nil {
			return err
		}
		methods, err := decodeList(rt.Methods)
		if err != nil {
			return err
		}
		created := &model.Route{
			TenantID: tenantID, ServiceID: serviceIDs[rt.ServiceID], Name: rt.Name,
			Environment: to, StripPath: rt.StripPath, Status: "active",
		}
		if err := s.CreateRoute(ctx, created, paths, methods); err != nil {
			return err
		}
	}
	return recordChange(ctx, s.auditor, "environment.sync", "environment", to, tenantID, map[string]string{"from": from}, map[string]string{"to": to})
}
