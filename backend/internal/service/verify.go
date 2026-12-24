package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

// VerifyKong reads owned Kong objects back and compares the IDs and fields used today.
func (s *GatewayService) VerifyKong(ctx context.Context, snap model.Snapshot) (model.VerifyResult, error) {
	result := model.VerifyResult{OK: true, Mismatches: []model.VerifyMismatch{}}
	if s == nil || s.kong == nil {
		result.OK = false
		result.Mismatches = append(result.Mismatches, model.VerifyMismatch{
			Kind: "kong", Field: "client", Message: "kong client is required",
		})
		return result, nil
	}
	if s.upstreams != nil && model.SnapshotManagesGatewayUpstreams(snap) {
		s.verifyGatewayUpstreams(ctx, &result, snap)
	}
	for _, svc := range snap.Services {
		s.verifyService(ctx, &result, svc)
	}
	for _, rt := range snap.Routes {
		s.verifyRoute(ctx, &result, rt)
	}
	for _, plugin := range snap.Plugins {
		s.verifyPlugin(ctx, &result, plugin)
	}
	if s.mcp != nil && model.SnapshotManagesMCP(snap) {
		if err := s.mcp.VerifyKong(ctx, snap, &result); err != nil {
			return result, err
		}
	}
	result.OK = len(result.Mismatches) == 0
	return result, nil
}

func (s *GatewayService) verifyService(ctx context.Context, result *model.VerifyResult, svc model.Service) {
	result.Checked++
	if strings.TrimSpace(svc.KongID) == "" {
		addMismatch(result, "service", svc.ID, svc.Name, "kong_id", "set", "", "service has no Kong ID after deploy")
		return
	}
	live, err := s.kong.GetService(ctx, svc.KongID)
	if err != nil {
		addMismatch(result, "service", svc.ID, svc.Name, "kong_id", svc.KongID, "", kongReadMessage(err))
		return
	}
	if err := kongOwned(live.Tags, svc.TenantID, svc.ID); err != nil {
		addMismatch(result, "service", svc.ID, svc.Name, "tags", "owned", strings.Join(live.Tags, ","), err.Error())
	}
	wantName := KongObjectName(svc.TenantID, svc.Environment, svc.Name)
	compareString(result, "service", svc.ID, svc.Name, "name", wantName, live.Name)
	compareString(result, "service", svc.ID, svc.Name, "protocol", svc.Protocol, live.Protocol)
	compareString(result, "service", svc.ID, svc.Name, "host", s.expectedKongServiceHost(ctx, svc), live.Host)
	compareString(result, "service", svc.ID, svc.Name, "port", strconv.Itoa(svc.Port), strconv.Itoa(live.Port))
	compareString(result, "service", svc.ID, svc.Name, "path", svc.Path, live.Path)
	compareString(result, "service", svc.ID, svc.Name, "connect_timeout", strconv.Itoa(defaultIfZero(svc.ConnectTimeout, defaultKongTimeoutMs)), strconv.Itoa(live.ConnectTimeout))
	compareString(result, "service", svc.ID, svc.Name, "write_timeout", strconv.Itoa(defaultIfZero(svc.WriteTimeout, defaultKongTimeoutMs)), strconv.Itoa(live.WriteTimeout))
	compareString(result, "service", svc.ID, svc.Name, "read_timeout", strconv.Itoa(defaultIfZero(svc.ReadTimeout, defaultKongTimeoutMs)), strconv.Itoa(live.ReadTimeout))
	compareString(result, "service", svc.ID, svc.Name, "retries", strconv.Itoa(defaultIfZero(svc.Retries, defaultKongRetries)), strconv.Itoa(live.Retries))
}

func (s *GatewayService) verifyGatewayUpstreams(ctx context.Context, result *model.VerifyResult, snap model.Snapshot) {
	for _, upstream := range snap.GatewayUpstreams {
		result.Checked++
		if strings.TrimSpace(upstream.KongID) == "" {
			addMismatch(result, "gateway_upstream", upstream.ID, upstream.Name, "kong_id", "set", "", "upstream has no Kong ID after deploy")
			continue
		}
		live, err := s.kong.GetUpstream(ctx, upstream.KongID)
		if err != nil {
			addMismatch(result, "gateway_upstream", upstream.ID, upstream.Name, "kong_id", upstream.KongID, "", kongReadMessage(err))
			continue
		}
		if err := kongOwned(live.Tags, upstream.TenantID, upstream.ID); err != nil {
			addMismatch(result, "gateway_upstream", upstream.ID, upstream.Name, "tags", "owned", strings.Join(live.Tags, ","), err.Error())
		}
		compareString(result, "gateway_upstream", upstream.ID, upstream.Name, "name", KongObjectName(upstream.TenantID, upstream.Environment, upstream.Name), live.Name)
		compareString(result, "gateway_upstream", upstream.ID, upstream.Name, "algorithm", upstream.Algorithm, live.Algorithm)
		if live.Healthchecks != nil && live.Healthchecks.Active != nil {
			wantEnabled := "false"
			if upstream.HealthCheck.ActiveEnabled {
				wantEnabled = "true"
			}
			gotEnabled := "false"
			if live.Healthchecks.Active.Healthy.Interval > 0 || live.Healthchecks.Active.Unhealthy.Interval > 0 {
				gotEnabled = "true"
			}
			compareString(result, "gateway_upstream", upstream.ID, upstream.Name, "active_health_check", wantEnabled, gotEnabled)
		} else if upstream.HealthCheck.ActiveEnabled {
			addMismatch(result, "gateway_upstream", upstream.ID, upstream.Name, "healthchecks", "active", "", "kong upstream is missing healthchecks")
		}
	}
	byID := map[string]model.GatewayUpstream{}
	for _, upstream := range snap.GatewayUpstreams {
		byID[upstream.ID] = upstream
	}
	for _, target := range snap.GatewayTargets {
		result.Checked++
		upstream, ok := byID[target.UpstreamID]
		if !ok || strings.TrimSpace(upstream.KongID) == "" {
			addMismatch(result, "gateway_target", target.ID, target.Target, "upstream", target.UpstreamID, "", "target upstream is missing from Kong")
			continue
		}
		if strings.TrimSpace(target.KongID) == "" {
			addMismatch(result, "gateway_target", target.ID, target.Target, "kong_id", "set", "", "target has no Kong ID after deploy")
			continue
		}
		live, err := s.kong.GetTarget(ctx, upstream.KongID, target.KongID)
		if err != nil {
			addMismatch(result, "gateway_target", target.ID, target.Target, "kong_id", target.KongID, "", kongReadMessage(err))
			continue
		}
		if err := kongOwned(live.Tags, target.TenantID, target.ID); err != nil {
			addMismatch(result, "gateway_target", target.ID, target.Target, "tags", "owned", strings.Join(live.Tags, ","), err.Error())
		}
		compareString(result, "gateway_target", target.ID, target.Target, "target", target.Target, live.Target)
		compareString(result, "gateway_target", target.ID, target.Target, "weight", strconv.Itoa(kongTargetWeight(&target)), strconv.Itoa(live.Weight))
	}
}

func (s *GatewayService) verifyRoute(ctx context.Context, result *model.VerifyResult, rt model.Route) {
	result.Checked++
	if strings.TrimSpace(rt.KongID) == "" {
		addMismatch(result, "route", rt.ID, rt.Name, "kong_id", "set", "", "route has no Kong ID after deploy")
		return
	}
	live, err := s.kong.GetRoute(ctx, rt.KongID)
	if err != nil {
		addMismatch(result, "route", rt.ID, rt.Name, "kong_id", rt.KongID, "", kongReadMessage(err))
		return
	}
	if err := kongOwned(live.Tags, rt.TenantID, rt.ID); err != nil {
		addMismatch(result, "route", rt.ID, rt.Name, "tags", "owned", strings.Join(live.Tags, ","), err.Error())
	}
	wantName := KongObjectName(rt.TenantID, rt.Environment, rt.Name)
	compareString(result, "route", rt.ID, rt.Name, "name", wantName, live.Name)
	paths, err := decodeList(rt.Paths)
	if err != nil {
		addMismatch(result, "route", rt.ID, rt.Name, "paths", rt.Paths, "", err.Error())
	} else {
		compareString(result, "route", rt.ID, rt.Name, "paths", joinSorted(paths), joinSorted(live.Paths))
	}
	methods, err := decodeList(rt.Methods)
	if err != nil {
		addMismatch(result, "route", rt.ID, rt.Name, "methods", rt.Methods, "", err.Error())
	} else {
		compareString(result, "route", rt.ID, rt.Name, "methods", joinSorted(methods), joinSorted(live.Methods))
	}
	gotStrip := ""
	if live.StripPath != nil {
		gotStrip = strconv.FormatBool(*live.StripPath)
	}
	compareString(result, "route", rt.ID, rt.Name, "strip_path", strconv.FormatBool(rt.StripPath), gotStrip)
	svc, err := s.services.GetByID(ctx, rt.ServiceID)
	if err != nil {
		addMismatch(result, "route", rt.ID, rt.Name, "service_id", rt.ServiceID, "", err.Error())
		return
	}
	gotService := ""
	if live.Service != nil {
		gotService = live.Service.ID
	}
	compareString(result, "route", rt.ID, rt.Name, "service", svc.KongID, gotService)
}

func (s *GatewayService) verifyPlugin(ctx context.Context, result *model.VerifyResult, plugin model.Plugin) {
	result.Checked++
	if strings.TrimSpace(plugin.KongID) == "" {
		addMismatch(result, "plugin", plugin.ID, plugin.Name, "kong_id", "set", "", "plugin has no Kong ID after deploy")
		return
	}
	live, err := s.kong.GetPlugin(ctx, plugin.KongID)
	if err != nil {
		addMismatch(result, "plugin", plugin.ID, plugin.Name, "kong_id", plugin.KongID, "", kongReadMessage(err))
		return
	}
	if err := kongOwned(live.Tags, plugin.TenantID, plugin.ID); err != nil {
		addMismatch(result, "plugin", plugin.ID, plugin.Name, "tags", "owned", strings.Join(live.Tags, ","), err.Error())
	}
	compareString(result, "plugin", plugin.ID, plugin.Name, "plugin_name", plugin.PluginName, live.Name)
	gotEnabled := ""
	if live.Enabled != nil {
		gotEnabled = strconv.FormatBool(*live.Enabled)
	}
	compareString(result, "plugin", plugin.ID, plugin.Name, "enabled", strconv.FormatBool(plugin.Enabled), gotEnabled)
	wantCfg, err := parseConfig(plugin.Config)
	if err != nil {
		addMismatch(result, "plugin", plugin.ID, plugin.Name, "config", plugin.Config, "", err.Error())
		return
	}
	compareString(result, "plugin", plugin.ID, plugin.Name, "config", canonicalJSON(wantCfg), canonicalJSON(live.Config))
}

// VerifyKong reads MCP Kong service, route, and plugin IDs back after Deploy.
func (s *MCPService) VerifyKong(ctx context.Context, snap model.Snapshot, result *model.VerifyResult) error {
	if s == nil || s.kong == nil {
		return nil
	}
	for _, server := range snap.MCPServers {
		s.verifyMCPServer(ctx, result, server)
	}
	return nil
}

func (s *MCPService) verifyMCPServer(ctx context.Context, result *model.VerifyResult, server model.MCPServer) {
	result.Checked++
	if strings.TrimSpace(server.KongServiceID) == "" {
		addMismatch(result, "mcp_server", server.ID, server.Name, "kong_service_id", "set", "", "MCP server has no Kong service ID after deploy")
		return
	}
	live, err := s.kong.GetService(ctx, server.KongServiceID)
	if err != nil {
		addMismatch(result, "mcp_server", server.ID, server.Name, "kong_service_id", server.KongServiceID, "", kongReadMessage(err))
		return
	}
	if err := kongOwned(live.Tags, server.TenantID, server.ID); err != nil {
		addMismatch(result, "mcp_server", server.ID, server.Name, "tags", "owned", strings.Join(live.Tags, ","), err.Error())
	}
	wantName := KongObjectName(server.TenantID, server.Env, "mcp-"+server.Slug)
	compareString(result, "mcp_server", server.ID, server.Name, "name", wantName, live.Name)
	if resolved, resolveErr := s.resolvedUpstreamURL(ctx, &server); resolveErr != nil {
		addMismatch(result, "mcp_server", server.ID, server.Name, "upstream_url", server.UpstreamURL, "", resolveErr.Error())
	} else if upstream, parseErr := parseMCPUpstream(resolved); parseErr != nil {
		addMismatch(result, "mcp_server", server.ID, server.Name, "upstream_url", resolved, "", parseErr.Error())
	} else {
		compareString(result, "mcp_server", server.ID, server.Name, "protocol", upstream.Scheme, live.Protocol)
		compareString(result, "mcp_server", server.ID, server.Name, "host", upstream.Hostname(), live.Host)
		compareString(result, "mcp_server", server.ID, server.Name, "port", strconv.Itoa(upstreamPort(upstream)), strconv.Itoa(live.Port))
		compareString(result, "mcp_server", server.ID, server.Name, "path", upstreamPath(upstream), live.Path)
	}
	compareString(result, "mcp_server", server.ID, server.Name, "connect_timeout", strconv.Itoa(server.ConnectTimeoutMs), strconv.Itoa(live.ConnectTimeout))
	compareString(result, "mcp_server", server.ID, server.Name, "read_timeout", strconv.Itoa(server.ReadTimeoutMs), strconv.Itoa(live.ReadTimeout))
	compareString(result, "mcp_server", server.ID, server.Name, "write_timeout", strconv.Itoa(server.WriteTimeoutMs), strconv.Itoa(live.WriteTimeout))

	result.Checked++
	if strings.TrimSpace(server.KongRouteID) == "" {
		addMismatch(result, "mcp_server", server.ID, server.Name, "kong_route_id", "set", "", "MCP server has no Kong route ID after deploy")
	} else {
		route, routeErr := s.kong.GetRoute(ctx, server.KongRouteID)
		if routeErr != nil {
			addMismatch(result, "mcp_server", server.ID, server.Name, "kong_route_id", server.KongRouteID, "", kongReadMessage(routeErr))
		} else {
			if err := kongOwned(route.Tags, server.TenantID, server.ID); err != nil {
				addMismatch(result, "mcp_server", server.ID, server.Name, "route_tags", "owned", strings.Join(route.Tags, ","), err.Error())
			}
			compareString(result, "mcp_server", server.ID, server.Name, "route_path", server.GatewayPath, firstOrEmpty(route.Paths))
			gotService := ""
			if route.Service != nil {
				gotService = route.Service.ID
			}
			compareString(result, "mcp_server", server.ID, server.Name, "route_service", server.KongServiceID, gotService)
		}
	}
	s.verifyMCPPlugin(ctx, result, server, server.KongAuthPluginID, server.AuthType, server.AuthType != "none")
	needRate := server.RateLimitRPM != nil && *server.RateLimitRPM > 0
	s.verifyMCPPlugin(ctx, result, server, server.KongRatePluginID, "rate-limiting", needRate)
	s.verifyMCPPlugin(ctx, result, server, server.KongTransformPluginID, "request-transformer", server.Mode == mcpModeRestAdapter)
	s.verifyMCPPlugin(ctx, result, server, server.KongLogPluginID, "http-log", strings.TrimSpace(s.usageIngest) != "")
}

func (s *MCPService) verifyMCPPlugin(ctx context.Context, result *model.VerifyResult, server model.MCPServer, kongID, wantName string, required bool) {
	if !required {
		return
	}
	result.Checked++
	if strings.TrimSpace(kongID) == "" {
		addMismatch(result, "mcp_server", server.ID, server.Name, wantName, "set", "", "MCP plugin has no Kong ID after deploy")
		return
	}
	live, err := s.kong.GetPlugin(ctx, kongID)
	if err != nil {
		addMismatch(result, "mcp_server", server.ID, server.Name, wantName, kongID, "", kongReadMessage(err))
		return
	}
	if err := kongOwned(live.Tags, server.TenantID, server.ID); err != nil {
		addMismatch(result, "mcp_server", server.ID, server.Name, wantName+"_tags", "owned", strings.Join(live.Tags, ","), err.Error())
	}
	compareString(result, "mcp_server", server.ID, server.Name, wantName, wantName, live.Name)
}

func addMismatch(result *model.VerifyResult, kind, id, name, field, want, got, message string) {
	result.Mismatches = append(result.Mismatches, model.VerifyMismatch{
		Kind: kind, ID: id, Name: name, Field: field, Want: want, Got: got, Message: message,
	})
}

func compareString(result *model.VerifyResult, kind, id, name, field, want, got string) {
	if want == got {
		return
	}
	addMismatch(result, kind, id, name, field, want, got, field+" does not match Kong")
}

func kongReadMessage(err error) string {
	if kong.NotFound(err) {
		return "kong object not found"
	}
	return err.Error()
}

func joinSorted(items []string) string {
	copied := append([]string(nil), items...)
	sort.Strings(copied)
	return strings.Join(copied, ",")
}

func canonicalJSON(value any) string {
	if value == nil {
		return "{}"
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf("%v", value)
	}
	return string(raw)
}

func firstOrEmpty(items []string) string {
	if len(items) == 0 {
		return ""
	}
	return items[0]
}

func verifyFailure(result model.VerifyResult) error {
	if result.OK {
		return nil
	}
	if len(result.Mismatches) == 0 {
		return fmt.Errorf("%w: kong verify failed", ErrInvalid)
	}
	first := result.Mismatches[0]
	return fmt.Errorf("%w: kong verify failed: %s %s %s", ErrInvalid, first.Kind, first.Name, first.Message)
}
