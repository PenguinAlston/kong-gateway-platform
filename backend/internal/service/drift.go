package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type kongTagInfo struct {
	platform bool
	tenant   string
	env      string
	rid      string
	mcp      bool
	foreign  bool
}

func parseKongTags(tags []string) kongTagInfo {
	info := kongTagInfo{}
	if len(tags) == 0 {
		info.foreign = true
		return info
	}
	for _, tag := range tags {
		switch {
		case tag == tagPlatform:
			info.platform = true
		case tag == mcpTag:
			info.mcp = true
		case strings.HasPrefix(tag, tagTenantPrefix):
			info.tenant = strings.TrimPrefix(tag, tagTenantPrefix)
		case strings.HasPrefix(tag, tagEnvPrefix):
			info.env = strings.TrimPrefix(tag, tagEnvPrefix)
		case strings.HasPrefix(tag, tagIDPrefix):
			info.rid = strings.TrimPrefix(tag, tagIDPrefix)
		}
	}
	if !info.platform && info.tenant == "" && info.rid == "" {
		info.foreign = true
	}
	return info
}

func tagVisibleToTenant(info kongTagInfo, tenantID, env string) bool {
	if info.foreign {
		return true
	}
	if info.tenant != "" && info.tenant != tenantID {
		return false
	}
	if info.env != "" && info.env != env {
		return false
	}
	return true
}

// DetectDrift compares the last successful revision with Kong for the default cluster.
// The call is read-only: untagged foreign objects are reported and left in place.
func (s *ConfigService) DetectDrift(ctx context.Context, tenantID, env string) (model.DriftReport, error) {
	if err := requireTenantID(tenantID); err != nil {
		return model.DriftReport{}, err
	}
	env, err := NormalizeEnv(env)
	if err != nil {
		return model.DriftReport{}, err
	}
	clusterID, err := s.configs.DefaultClusterID(ctx)
	if err != nil {
		return model.DriftReport{}, err
	}
	desired, revisionID, err := s.driftBaseline(ctx, tenantID, env)
	if err != nil {
		return model.DriftReport{}, err
	}
	report, err := s.gateway.ObserveDrift(ctx, tenantID, env, desired)
	if err != nil {
		return model.DriftReport{}, err
	}
	report.ClusterID = clusterID
	report.TenantID = tenantID
	report.Environment = env
	report.RevisionID = revisionID
	return report, nil
}

func (s *ConfigService) driftBaseline(ctx context.Context, tenantID, env string) (model.Snapshot, string, error) {
	snap, revisionID, ok, err := s.latestSucceededRevision(ctx, tenantID, env)
	if err != nil {
		return model.Snapshot{}, "", err
	}
	if ok {
		return snap, revisionID, nil
	}
	current, err := s.gateway.Snapshot(ctx, tenantID, env)
	if err != nil {
		return model.Snapshot{}, "", err
	}
	return current, "", nil
}

func (s *ConfigService) latestSucceededRevision(ctx context.Context, tenantID, env string) (model.Snapshot, string, bool, error) {
	if s.deployments == nil {
		return model.Snapshot{}, "", false, nil
	}
	list, err := s.deployments.List(ctx, tenantID, env)
	if err != nil {
		return model.Snapshot{}, "", false, err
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
		return model.Snapshot{}, "", false, nil
	}
	version, err := s.configs.Get(ctx, best.RevisionID)
	if err != nil {
		return model.Snapshot{}, "", false, err
	}
	snap, ok, err := s.LatestSucceededSnapshot(ctx, tenantID, env)
	if err != nil {
		return model.Snapshot{}, "", false, err
	}
	if !ok || snap == nil {
		return model.Snapshot{}, "", false, nil
	}
	return *snap, version.ID, true, nil
}

// ObserveDrift lists Kong objects and compares them with the desired snapshot.
func (s *GatewayService) ObserveDrift(ctx context.Context, tenantID, env string, desired model.Snapshot) (model.DriftReport, error) {
	report := model.DriftReport{
		TenantID:    tenantID,
		Environment: env,
		Missing:     []model.DriftItem{},
		Extra:       []model.DriftItem{},
		Mismatched:  []model.DriftItem{},
		Foreign:     []model.DriftItem{},
	}
	if s == nil || s.kong == nil {
		return report, fmt.Errorf("%w: kong client is required", ErrInvalid)
	}
	services, err := s.kong.ListServices(ctx)
	if err != nil {
		return report, err
	}
	routes, err := s.kong.ListRoutes(ctx)
	if err != nil {
		return report, err
	}
	plugins, err := s.kong.ListPlugins(ctx)
	if err != nil {
		return report, err
	}
	var liveUpstreamList []kong.Upstream
	if s.upstreams != nil {
		liveUpstreamList, err = s.kong.ListUpstreams(ctx)
		if err != nil {
			return report, err
		}
	}
	liveServices := map[string]kong.Service{}
	for _, item := range services {
		liveServices[item.ID] = item
	}
	liveRoutes := map[string]kong.Route{}
	for _, item := range routes {
		liveRoutes[item.ID] = item
	}
	livePlugins := map[string]kong.Plugin{}
	for _, item := range plugins {
		livePlugins[item.ID] = item
	}

	keepServices := map[string]bool{}
	keepRoutes := map[string]bool{}
	keepPlugins := map[string]bool{}

	for _, svc := range desired.Services {
		report.Checked++
		if strings.TrimSpace(svc.KongID) == "" {
			addDrift(&report, model.DriftStatusMissing, "service", svc.ID, svc.Name, "", "kong_id", "set", "", "desired service is missing from Kong")
			continue
		}
		keepServices[svc.KongID] = true
		live, ok := liveServices[svc.KongID]
		if !ok {
			addDrift(&report, model.DriftStatusMissing, "service", svc.ID, svc.Name, svc.KongID, "kong_id", svc.KongID, "", "kong object not found")
			continue
		}
		compareOwnedTags(&report, "service", svc.ID, svc.Name, svc.KongID, live.Tags, svc.TenantID)
		compareDriftField(&report, "service", svc.ID, svc.Name, svc.KongID, "name", KongObjectName(svc.TenantID, svc.Environment, svc.Name), live.Name)
		compareDriftField(&report, "service", svc.ID, svc.Name, svc.KongID, "protocol", svc.Protocol, live.Protocol)
		compareDriftField(&report, "service", svc.ID, svc.Name, svc.KongID, "host", s.expectedKongServiceHost(ctx, svc), live.Host)
		compareDriftField(&report, "service", svc.ID, svc.Name, svc.KongID, "port", strconv.Itoa(svc.Port), strconv.Itoa(live.Port))
		compareDriftField(&report, "service", svc.ID, svc.Name, svc.KongID, "path", svc.Path, live.Path)
		compareDriftField(&report, "service", svc.ID, svc.Name, svc.KongID, "connect_timeout", strconv.Itoa(defaultIfZero(svc.ConnectTimeout, defaultKongTimeoutMs)), strconv.Itoa(live.ConnectTimeout))
		compareDriftField(&report, "service", svc.ID, svc.Name, svc.KongID, "write_timeout", strconv.Itoa(defaultIfZero(svc.WriteTimeout, defaultKongTimeoutMs)), strconv.Itoa(live.WriteTimeout))
		compareDriftField(&report, "service", svc.ID, svc.Name, svc.KongID, "read_timeout", strconv.Itoa(defaultIfZero(svc.ReadTimeout, defaultKongTimeoutMs)), strconv.Itoa(live.ReadTimeout))
		compareDriftField(&report, "service", svc.ID, svc.Name, svc.KongID, "retries", strconv.Itoa(defaultIfZero(svc.Retries, defaultKongRetries)), strconv.Itoa(live.Retries))
	}
	for _, rt := range desired.Routes {
		report.Checked++
		if strings.TrimSpace(rt.KongID) == "" {
			addDrift(&report, model.DriftStatusMissing, "route", rt.ID, rt.Name, "", "kong_id", "set", "", "desired route is missing from Kong")
			continue
		}
		keepRoutes[rt.KongID] = true
		live, ok := liveRoutes[rt.KongID]
		if !ok {
			addDrift(&report, model.DriftStatusMissing, "route", rt.ID, rt.Name, rt.KongID, "kong_id", rt.KongID, "", "kong object not found")
			continue
		}
		compareOwnedTags(&report, "route", rt.ID, rt.Name, rt.KongID, live.Tags, rt.TenantID)
		compareDriftField(&report, "route", rt.ID, rt.Name, rt.KongID, "name", KongObjectName(rt.TenantID, rt.Environment, rt.Name), live.Name)
		paths, pathErr := decodeList(rt.Paths)
		if pathErr != nil {
			addDrift(&report, model.DriftStatusMismatch, "route", rt.ID, rt.Name, rt.KongID, "paths", rt.Paths, "", pathErr.Error())
		} else {
			compareDriftField(&report, "route", rt.ID, rt.Name, rt.KongID, "paths", joinSorted(paths), joinSorted(live.Paths))
		}
		methods, methodErr := decodeList(rt.Methods)
		if methodErr != nil {
			addDrift(&report, model.DriftStatusMismatch, "route", rt.ID, rt.Name, rt.KongID, "methods", rt.Methods, "", methodErr.Error())
		} else {
			compareDriftField(&report, "route", rt.ID, rt.Name, rt.KongID, "methods", joinSorted(methods), joinSorted(live.Methods))
		}
		gotStrip := ""
		if live.StripPath != nil {
			gotStrip = strconv.FormatBool(*live.StripPath)
		}
		compareDriftField(&report, "route", rt.ID, rt.Name, rt.KongID, "strip_path", strconv.FormatBool(rt.StripPath), gotStrip)
	}
	for _, plugin := range desired.Plugins {
		report.Checked++
		if strings.TrimSpace(plugin.KongID) == "" {
			addDrift(&report, model.DriftStatusMissing, "plugin", plugin.ID, plugin.Name, "", "kong_id", "set", "", "desired plugin is missing from Kong")
			continue
		}
		keepPlugins[plugin.KongID] = true
		live, ok := livePlugins[plugin.KongID]
		if !ok {
			addDrift(&report, model.DriftStatusMissing, "plugin", plugin.ID, plugin.Name, plugin.KongID, "kong_id", plugin.KongID, "", "kong object not found")
			continue
		}
		compareOwnedTags(&report, "plugin", plugin.ID, plugin.Name, plugin.KongID, live.Tags, plugin.TenantID)
		compareDriftField(&report, "plugin", plugin.ID, plugin.Name, plugin.KongID, "plugin_name", plugin.PluginName, live.Name)
		gotEnabled := ""
		if live.Enabled != nil {
			gotEnabled = strconv.FormatBool(*live.Enabled)
		}
		compareDriftField(&report, "plugin", plugin.ID, plugin.Name, plugin.KongID, "enabled", strconv.FormatBool(plugin.Enabled), gotEnabled)
	}
	keepUpstreams := map[string]bool{}
	if s.upstreams != nil && model.SnapshotManagesGatewayUpstreams(desired) {
		s.observeGatewayUpstreamDrift(ctx, &report, desired, liveUpstreamList, keepUpstreams)
	}
	if s.mcp != nil && model.SnapshotManagesMCP(desired) {
		s.mcp.observeMCPDrift(ctx, &report, desired, liveServices, liveRoutes, livePlugins, keepServices, keepRoutes, keepPlugins)
	}

	for _, live := range services {
		classifyObserved(&report, tenantID, env, "service", live.ID, live.Name, live.Tags, keepServices[live.ID])
	}
	for _, live := range routes {
		classifyObserved(&report, tenantID, env, "route", live.ID, live.Name, live.Tags, keepRoutes[live.ID])
	}
	for _, live := range plugins {
		classifyObserved(&report, tenantID, env, "plugin", live.ID, live.Name, live.Tags, keepPlugins[live.ID])
	}
	for _, live := range liveUpstreamList {
		classifyObserved(&report, tenantID, env, "gateway_upstream", live.ID, live.Name, live.Tags, keepUpstreams[live.ID])
	}
	report.InSync = len(report.Missing) == 0 && len(report.Extra) == 0 && len(report.Mismatched) == 0
	return report, nil
}

func (s *GatewayService) observeGatewayUpstreamDrift(ctx context.Context, report *model.DriftReport, desired model.Snapshot, liveList []kong.Upstream, keep map[string]bool) {
	live := map[string]kong.Upstream{}
	for _, item := range liveList {
		live[item.ID] = item
	}
	byID := map[string]model.GatewayUpstream{}
	for _, upstream := range desired.GatewayUpstreams {
		byID[upstream.ID] = upstream
		report.Checked++
		if strings.TrimSpace(upstream.KongID) == "" {
			addDrift(report, model.DriftStatusMissing, "gateway_upstream", upstream.ID, upstream.Name, "", "kong_id", "set", "", "desired upstream is missing from Kong")
			continue
		}
		keep[upstream.KongID] = true
		got, ok := live[upstream.KongID]
		if !ok {
			addDrift(report, model.DriftStatusMissing, "gateway_upstream", upstream.ID, upstream.Name, upstream.KongID, "kong_id", upstream.KongID, "", "kong object not found")
			continue
		}
		compareOwnedTags(report, "gateway_upstream", upstream.ID, upstream.Name, upstream.KongID, got.Tags, upstream.TenantID)
		compareDriftField(report, "gateway_upstream", upstream.ID, upstream.Name, upstream.KongID, "name", KongObjectName(upstream.TenantID, upstream.Environment, upstream.Name), got.Name)
		compareDriftField(report, "gateway_upstream", upstream.ID, upstream.Name, upstream.KongID, "algorithm", upstream.Algorithm, got.Algorithm)
		if got.Healthchecks != nil && got.Healthchecks.Active != nil {
			wantEnabled := "false"
			if upstream.HealthCheck.ActiveEnabled {
				wantEnabled = "true"
			}
			gotEnabled := "false"
			if got.Healthchecks.Active.Healthy.Interval > 0 || got.Healthchecks.Active.Unhealthy.Interval > 0 {
				gotEnabled = "true"
			}
			compareDriftField(report, "gateway_upstream", upstream.ID, upstream.Name, upstream.KongID, "active_health_check", wantEnabled, gotEnabled)
		}
	}
	for _, target := range desired.GatewayTargets {
		report.Checked++
		upstream, ok := byID[target.UpstreamID]
		if !ok || strings.TrimSpace(upstream.KongID) == "" || strings.TrimSpace(target.KongID) == "" {
			addDrift(report, model.DriftStatusMissing, "gateway_target", target.ID, target.Target, target.KongID, "kong_id", "set", "", "desired target is missing from Kong")
			continue
		}
		got, err := s.kong.GetTarget(ctx, upstream.KongID, target.KongID)
		if err != nil {
			addDrift(report, model.DriftStatusMissing, "gateway_target", target.ID, target.Target, target.KongID, "kong_id", target.KongID, "", kongReadMessage(err))
			continue
		}
		compareOwnedTags(report, "gateway_target", target.ID, target.Target, target.KongID, got.Tags, target.TenantID)
		compareDriftField(report, "gateway_target", target.ID, target.Target, target.KongID, "target", target.Target, got.Target)
		compareDriftField(report, "gateway_target", target.ID, target.Target, target.KongID, "weight", strconv.Itoa(kongTargetWeight(&target)), strconv.Itoa(got.Weight))
	}
}

func (s *MCPService) observeMCPDrift(ctx context.Context, report *model.DriftReport, desired model.Snapshot, liveServices map[string]kong.Service, liveRoutes map[string]kong.Route, livePlugins map[string]kong.Plugin, keepServices, keepRoutes, keepPlugins map[string]bool) {
	if s == nil {
		return
	}
	for _, server := range desired.MCPServers {
		report.Checked++
		if strings.TrimSpace(server.KongServiceID) == "" {
			addDrift(report, model.DriftStatusMissing, "mcp_server", server.ID, server.Name, "", "kong_service_id", "set", "", "desired MCP service is missing from Kong")
		} else {
			keepServices[server.KongServiceID] = true
			live, ok := liveServices[server.KongServiceID]
			if !ok {
				addDrift(report, model.DriftStatusMissing, "mcp_server", server.ID, server.Name, server.KongServiceID, "kong_service_id", server.KongServiceID, "", "kong object not found")
			} else {
				compareOwnedTags(report, "mcp_server", server.ID, server.Name, server.KongServiceID, live.Tags, server.TenantID)
				compareDriftField(report, "mcp_server", server.ID, server.Name, server.KongServiceID, "name", KongObjectName(server.TenantID, server.Env, "mcp-"+server.Slug), live.Name)
				if resolved, resolveErr := s.resolvedUpstreamURL(ctx, &server); resolveErr != nil {
					addDrift(report, model.DriftStatusMismatch, "mcp_server", server.ID, server.Name, server.KongServiceID, "upstream_url", server.UpstreamURL, "", resolveErr.Error())
				} else if upstream, parseErr := parseMCPUpstream(resolved); parseErr != nil {
					addDrift(report, model.DriftStatusMismatch, "mcp_server", server.ID, server.Name, server.KongServiceID, "upstream_url", resolved, "", parseErr.Error())
				} else {
					compareDriftField(report, "mcp_server", server.ID, server.Name, server.KongServiceID, "protocol", upstream.Scheme, live.Protocol)
					compareDriftField(report, "mcp_server", server.ID, server.Name, server.KongServiceID, "host", upstream.Hostname(), live.Host)
					compareDriftField(report, "mcp_server", server.ID, server.Name, server.KongServiceID, "port", strconv.Itoa(upstreamPort(upstream)), strconv.Itoa(live.Port))
					compareDriftField(report, "mcp_server", server.ID, server.Name, server.KongServiceID, "path", upstreamPath(upstream), live.Path)
				}
			}
		}
		report.Checked++
		if strings.TrimSpace(server.KongRouteID) == "" {
			addDrift(report, model.DriftStatusMissing, "mcp_server", server.ID, server.Name, "", "kong_route_id", "set", "", "desired MCP route is missing from Kong")
		} else {
			keepRoutes[server.KongRouteID] = true
			live, ok := liveRoutes[server.KongRouteID]
			if !ok {
				addDrift(report, model.DriftStatusMissing, "mcp_server", server.ID, server.Name, server.KongRouteID, "kong_route_id", server.KongRouteID, "", "kong object not found")
			} else {
				compareOwnedTags(report, "mcp_server", server.ID, server.Name, server.KongRouteID, live.Tags, server.TenantID)
				compareDriftField(report, "mcp_server", server.ID, server.Name, server.KongRouteID, "route_path", server.GatewayPath, firstOrEmpty(live.Paths))
			}
		}
		observeMCPPlugin(report, server, server.KongAuthPluginID, server.AuthType, server.AuthType != "none", livePlugins, keepPlugins)
		needRate := server.RateLimitRPM != nil && *server.RateLimitRPM > 0
		observeMCPPlugin(report, server, server.KongRatePluginID, "rate-limiting", needRate, livePlugins, keepPlugins)
		observeMCPPlugin(report, server, server.KongTransformPluginID, "request-transformer", server.Mode == mcpModeRestAdapter, livePlugins, keepPlugins)
		observeMCPPlugin(report, server, server.KongLogPluginID, "http-log", strings.TrimSpace(server.KongLogPluginID) != "", livePlugins, keepPlugins)
	}
}

func observeMCPPlugin(report *model.DriftReport, server model.MCPServer, kongID, wantName string, required bool, livePlugins map[string]kong.Plugin, keepPlugins map[string]bool) {
	if !required {
		return
	}
	report.Checked++
	if strings.TrimSpace(kongID) == "" {
		addDrift(report, model.DriftStatusMissing, "mcp_server", server.ID, server.Name, "", wantName, "set", "", "desired MCP plugin is missing from Kong")
		return
	}
	keepPlugins[kongID] = true
	live, ok := livePlugins[kongID]
	if !ok {
		addDrift(report, model.DriftStatusMissing, "mcp_server", server.ID, server.Name, kongID, wantName, kongID, "", "kong object not found")
		return
	}
	compareOwnedTags(report, "mcp_server", server.ID, server.Name, kongID, live.Tags, server.TenantID)
	compareDriftField(report, "mcp_server", server.ID, server.Name, kongID, wantName, wantName, live.Name)
}

func classifyObserved(report *model.DriftReport, tenantID, env, kind, kongID, name string, tags []string, kept bool) {
	info := parseKongTags(tags)
	if !tagVisibleToTenant(info, tenantID, env) {
		return
	}
	if kept {
		return
	}
	if info.foreign {
		addDrift(report, model.DriftStatusForeign, kind, "", name, kongID, "tags", "owned", strings.Join(tags, ","), "untagged foreign Kong object is reported and not deleted")
		return
	}
	if info.tenant != "" && info.tenant != tenantID {
		return
	}
	addDrift(report, model.DriftStatusExtra, kind, info.rid, name, kongID, "kong_id", "", kongID, "owned Kong object is not in the desired revision")
}

func compareOwnedTags(report *model.DriftReport, kind, id, name, kongID string, tags []string, tenantID string) {
	if err := kongOwned(tags, tenantID, id); err != nil {
		addDrift(report, model.DriftStatusMismatch, kind, id, name, kongID, "tags", "owned", strings.Join(tags, ","), err.Error())
	}
}

func compareDriftField(report *model.DriftReport, kind, id, name, kongID, field, want, got string) {
	if want == got {
		return
	}
	addDrift(report, model.DriftStatusMismatch, kind, id, name, kongID, field, want, got, field+" does not match Kong")
}

func addDrift(report *model.DriftReport, status, kind, id, name, kongID, field, want, got, message string) {
	item := model.DriftItem{
		Kind: kind, ID: id, Name: name, KongID: kongID, Field: field, Want: want, Got: got, Status: status, Message: message,
	}
	switch status {
	case model.DriftStatusMissing:
		report.Missing = append(report.Missing, item)
	case model.DriftStatusExtra:
		report.Extra = append(report.Extra, item)
	case model.DriftStatusForeign:
		item.Tags = splitTags(got)
		report.Foreign = append(report.Foreign, item)
	default:
		report.Mismatched = append(report.Mismatched, item)
	}
}

func splitTags(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	return strings.Split(raw, ",")
}
