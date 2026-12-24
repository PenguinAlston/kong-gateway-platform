package service

import (
	"fmt"
	"strings"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

func emptyValidateResult(env, versionID string) model.ValidateResult {
	return model.ValidateResult{
		Valid:       true,
		Environment: env,
		VersionID:   versionID,
		Errors:      []model.FieldError{},
	}
}

func addFieldError(result *model.ValidateResult, kind, name, field, message string) {
	result.Errors = append(result.Errors, model.FieldError{
		Kind: kind, Name: name, Field: field, Message: message,
	})
	result.Valid = false
}

// ValidateSnapshot checks refs, route conflicts, plugin targets, and MCP
// protocol capabilities for a live catalog or a stored revision.
func ValidateSnapshot(snap model.Snapshot) model.ValidateResult {
	result := emptyValidateResult(snap.Environment, "")
	services := make(map[string]model.Service, len(snap.Services))
	serviceNames := map[string]string{}
	for _, svc := range snap.Services {
		name := strings.TrimSpace(svc.Name)
		if name == "" {
			addFieldError(&result, "service", svc.ID, "name", "name is required")
		} else if prev, ok := serviceNames[name]; ok {
			addFieldError(&result, "service", name, "name", "duplicate service name also used by "+prev)
		} else {
			serviceNames[name] = svc.ID
		}
		if strings.TrimSpace(svc.Host) == "" {
			addFieldError(&result, "service", nameOrID(name, svc.ID), "host", "host is required")
		}
		if svc.Port < 1 || svc.Port > 65535 {
			addFieldError(&result, "service", nameOrID(name, svc.ID), "port", "port must be between 1 and 65535")
		}
		if snap.Environment != "" && svc.Environment != "" && svc.Environment != snap.Environment {
			addFieldError(&result, "service", nameOrID(name, svc.ID), "environment", "environment must match the revision")
		}
		services[svc.ID] = svc
	}

	routes := make(map[string]model.Route, len(snap.Routes))
	routeNames := map[string]string{}
	type routeMatch struct {
		name    string
		path    string
		methods []string
	}
	matches := make([]routeMatch, 0)
	for _, rt := range snap.Routes {
		name := strings.TrimSpace(rt.Name)
		label := nameOrID(name, rt.ID)
		if name == "" {
			addFieldError(&result, "route", rt.ID, "name", "name is required")
		} else if prev, ok := routeNames[name]; ok {
			addFieldError(&result, "route", name, "name", "duplicate route name also used by "+prev)
		} else {
			routeNames[name] = rt.ID
		}
		if strings.TrimSpace(rt.ServiceID) == "" {
			addFieldError(&result, "route", label, "service_id", "service_id is required")
		} else if svc, ok := services[rt.ServiceID]; !ok {
			addFieldError(&result, "route", label, "service_id", "service "+rt.ServiceID+" is missing")
		} else if snap.Environment != "" && rt.Environment != "" && rt.Environment != snap.Environment {
			addFieldError(&result, "route", label, "environment", "environment must match the revision")
		} else if svc.Environment != "" && rt.Environment != "" && svc.Environment != rt.Environment {
			addFieldError(&result, "route", label, "service_id", "route environment must match its service")
		}
		paths, err := decodeList(rt.Paths)
		if err != nil {
			addFieldError(&result, "route", label, "paths", err.Error())
			paths = nil
		} else if len(paths) == 0 {
			addFieldError(&result, "route", label, "paths", "at least one path is required")
		}
		methods, err := decodeList(rt.Methods)
		if err != nil {
			addFieldError(&result, "route", label, "methods", err.Error())
			methods = nil
		}
		for _, path := range paths {
			path = strings.TrimSpace(path)
			if path == "" {
				addFieldError(&result, "route", label, "paths", "path cannot be empty")
				continue
			}
			matches = append(matches, routeMatch{name: label, path: path, methods: methods})
		}
		routes[rt.ID] = rt
	}
	for i := 0; i < len(matches); i++ {
		for j := i + 1; j < len(matches); j++ {
			if matches[i].path != matches[j].path || !methodsOverlap(matches[i].methods, matches[j].methods) {
				continue
			}
			addFieldError(&result, "route", matches[j].name, "paths",
				fmt.Sprintf("path %s conflicts with route %s", matches[i].path, matches[i].name))
		}
	}

	for _, plugin := range snap.Plugins {
		label := nameOrID(strings.TrimSpace(plugin.Name), plugin.ID)
		if strings.TrimSpace(plugin.Name) == "" {
			addFieldError(&result, "plugin", plugin.ID, "name", "name is required")
		}
		if strings.TrimSpace(plugin.PluginName) == "" {
			addFieldError(&result, "plugin", label, "plugin_name", "plugin_name is required")
		}
		// Empty service, route, and consumer is a Kong global plugin.
		if plugin.ServiceID != "" {
			if _, ok := services[plugin.ServiceID]; !ok {
				addFieldError(&result, "plugin", label, "service_id", "service "+plugin.ServiceID+" is missing")
			}
		}
		if plugin.RouteID != "" {
			rt, ok := routes[plugin.RouteID]
			if !ok {
				addFieldError(&result, "plugin", label, "route_id", "route "+plugin.RouteID+" is missing")
			} else if plugin.ServiceID != "" && rt.ServiceID != plugin.ServiceID {
				addFieldError(&result, "plugin", label, "route_id", "route does not belong to the selected service")
			}
		}
		if _, err := parseConfig(plugin.Config); err != nil {
			addFieldError(&result, "plugin", label, "config", err.Error())
		}
		if snap.Environment != "" && plugin.Environment != "" && plugin.Environment != snap.Environment {
			addFieldError(&result, "plugin", label, "environment", "environment must match the revision")
		}
	}

	if model.SnapshotManagesGatewayUpstreams(snap) {
		validateGatewayUpstreams(&result, snap, services)
	}
	if model.SnapshotManagesMCP(snap) {
		validateMCPSnapshot(&result, snap, services, routes)
	}
	return result
}

func validateGatewayUpstreams(result *model.ValidateResult, snap model.Snapshot, services map[string]model.Service) {
	upstreams := map[string]model.GatewayUpstream{}
	names := map[string]string{}
	for _, upstream := range snap.GatewayUpstreams {
		label := nameOrID(strings.TrimSpace(upstream.Name), upstream.ID)
		if strings.TrimSpace(upstream.Name) == "" {
			addFieldError(result, "gateway_upstream", upstream.ID, "name", "name is required")
		} else if prev, ok := names[upstream.Name]; ok {
			addFieldError(result, "gateway_upstream", upstream.Name, "name", "duplicate upstream name also used by "+prev)
		} else {
			names[upstream.Name] = upstream.ID
		}
		if snap.Environment != "" && upstream.Environment != "" && upstream.Environment != snap.Environment {
			addFieldError(result, "gateway_upstream", label, "environment", "environment must match the revision")
		}
		if upstream.Algorithm != "" && !kongAlgorithmSupported(upstream.Algorithm) {
			addFieldError(result, "gateway_upstream", label, "algorithm", "algorithm is not supported by Kong 3.9.5 OSS")
		}
		upstreams[upstream.ID] = upstream
	}
	enabledByUpstream := map[string]int{}
	for _, target := range snap.GatewayTargets {
		label := nameOrID(strings.TrimSpace(target.Target), target.ID)
		if strings.TrimSpace(target.Target) == "" {
			addFieldError(result, "gateway_target", target.ID, "target", "target is required")
		}
		if _, ok := upstreams[target.UpstreamID]; !ok {
			addFieldError(result, "gateway_target", label, "upstream_id", "upstream "+target.UpstreamID+" is missing")
		}
		if target.Enabled || target.Status == "" || target.Status == "enabled" || target.Status == "active" {
			enabledByUpstream[target.UpstreamID]++
		}
	}
	for _, svc := range services {
		if strings.TrimSpace(svc.UpstreamID) == "" {
			continue
		}
		if _, ok := upstreams[svc.UpstreamID]; !ok {
			addFieldError(result, "service", nameOrID(svc.Name, svc.ID), "upstream_id", "upstream "+svc.UpstreamID+" is missing")
			continue
		}
		if enabledByUpstream[svc.UpstreamID] == 0 {
			addFieldError(result, "service", nameOrID(svc.Name, svc.ID), "upstream_id", "attached upstream needs at least one enabled target")
		}
	}
}

func validateMCPSnapshot(result *model.ValidateResult, snap model.Snapshot, services map[string]model.Service, routes map[string]model.Route) {
	upstreams := make(map[string]model.MCPUpstream, len(snap.MCPUpstreams))
	for _, upstream := range snap.MCPUpstreams {
		label := nameOrID(strings.TrimSpace(upstream.Name), upstream.ID)
		if strings.TrimSpace(upstream.Name) == "" {
			addFieldError(result, "mcp_upstream", upstream.ID, "name", "name is required")
		}
		if snap.Environment != "" && upstream.Env != "" && upstream.Env != snap.Environment {
			addFieldError(result, "mcp_upstream", label, "env", "environment must match the revision")
		}
		upstreams[upstream.ID] = upstream
	}

	servers := make(map[string]model.MCPServer, len(snap.MCPServers))
	slugs := map[string]string{}
	paths := map[string]string{}
	toolsByServer := map[string][]model.MCPTool{}
	for _, tool := range snap.MCPTools {
		toolsByServer[tool.ServerID] = append(toolsByServer[tool.ServerID], tool)
	}
	for _, server := range snap.MCPServers {
		label := nameOrID(strings.TrimSpace(server.Slug), server.ID)
		if strings.TrimSpace(server.Name) == "" {
			addFieldError(result, "mcp_server", server.ID, "name", "name is required")
		}
		if strings.TrimSpace(server.Slug) == "" {
			addFieldError(result, "mcp_server", server.ID, "slug", "slug is required")
		} else if prev, ok := slugs[server.Slug]; ok {
			addFieldError(result, "mcp_server", label, "slug", "duplicate slug also used by "+prev)
		} else {
			slugs[server.Slug] = server.ID
		}
		if server.GatewayPath != "" {
			if prev, ok := paths[server.GatewayPath]; ok {
				addFieldError(result, "mcp_server", label, "gateway_path", "gateway_path conflicts with "+prev)
			} else {
				paths[server.GatewayPath] = label
			}
		}
		if server.UpstreamID != "" {
			if _, ok := upstreams[server.UpstreamID]; !ok {
				addFieldError(result, "mcp_server", label, "upstream_id", "upstream "+server.UpstreamID+" is missing")
			}
		}
		if snap.Environment != "" && server.Env != "" && server.Env != snap.Environment {
			addFieldError(result, "mcp_server", label, "env", "environment must match the revision")
		}
		validateMCPCapabilities(result, server, toolsByServer[server.ID])
		servers[server.ID] = server
	}

	toolNames := map[string]string{}
	for _, tool := range snap.MCPTools {
		label := nameOrID(strings.TrimSpace(tool.Name), tool.ID)
		server, ok := servers[tool.ServerID]
		if strings.TrimSpace(tool.ServerID) == "" || !ok {
			addFieldError(result, "mcp_tool", label, "server_id", "MCP server "+tool.ServerID+" is missing")
		} else {
			key := server.Slug + "|" + tool.Name
			if prev, exists := toolNames[key]; exists {
				addFieldError(result, "mcp_tool", label, "name", "duplicate tool name also used by "+prev)
			} else {
				toolNames[key] = tool.ID
			}
			if server.Mode != mcpModeRestAdapter {
				addFieldError(result, "mcp_tool", label, "server_id", "tools can only be attached to a rest_adapter MCP server")
			}
		}
		if tool.ServiceID != "" {
			if _, ok := services[tool.ServiceID]; !ok {
				addFieldError(result, "mcp_tool", label, "service_id", "service "+tool.ServiceID+" is missing")
			}
		}
		if tool.RouteID != "" {
			rt, ok := routes[tool.RouteID]
			if !ok {
				addFieldError(result, "mcp_tool", label, "route_id", "route "+tool.RouteID+" is missing")
			} else if tool.ServiceID != "" && rt.ServiceID != tool.ServiceID {
				addFieldError(result, "mcp_tool", label, "route_id", "route does not belong to the selected service")
			}
		}
	}
}

func validateMCPCapabilities(result *model.ValidateResult, server model.MCPServer, tools []model.MCPTool) {
	label := nameOrID(strings.TrimSpace(server.Slug), server.ID)
	modeCaps, err := mcpModeCapabilities(server.Mode)
	if err != nil {
		addFieldError(result, "mcp_server", label, "mode", err.Error())
		return
	}
	transport := strings.TrimSpace(server.Transport)
	if transport == "" {
		transport = mcpTransportStreamableHTTP
	}
	if err := ValidateMCPTransport(server.Mode, transport); err != nil {
		addFieldError(result, "mcp_server", label, "transport", err.Error())
	} else if transport == mcpTransportSSE && modeCaps.SSE.Status == mcpCapabilityUnsupported {
		addFieldError(result, "mcp_server", label, "transport", modeCaps.SSE.Detail)
	} else if transport == mcpTransportStreamableHTTP && modeCaps.StreamableHTTP.Status == mcpCapabilityUnsupported {
		addFieldError(result, "mcp_server", label, "transport", modeCaps.StreamableHTTP.Detail)
	}
	if modeCaps.JSONRPCPost.Status == mcpCapabilityUnsupported {
		addFieldError(result, "mcp_server", label, "jsonrpc_post", modeCaps.JSONRPCPost.Detail)
	}
	if len(tools) > 0 && modeCaps.Tools.Status == mcpCapabilityUnsupported {
		addFieldError(result, "mcp_server", label, "tools", modeCaps.Tools.Detail)
	}
}

func methodsOverlap(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 {
		return true
	}
	seen := make(map[string]struct{}, len(a))
	for _, method := range a {
		seen[strings.ToUpper(strings.TrimSpace(method))] = struct{}{}
	}
	for _, method := range b {
		if _, ok := seen[strings.ToUpper(strings.TrimSpace(method))]; ok {
			return true
		}
	}
	return false
}

func nameOrID(name, id string) string {
	if strings.TrimSpace(name) != "" {
		return name
	}
	return id
}
