package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

const (
	policyScopeService            = "service"
	policyScopeRoute              = "route"
	policyScopeGlobal             = "global"
	policyScopeConsumer           = "consumer"
	conflictDuplicateRateLimiting = "duplicate_rate_limiting"
	conflictDuplicatePlugin       = "duplicate_plugin"
)

// EffectivePlugin is one plugin as shown on the read-only policies view.
type EffectivePlugin struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	PluginName    string `json:"plugin_name"`
	Scope         string `json:"scope"`
	ServiceID     string `json:"service_id,omitempty"`
	RouteID       string `json:"route_id,omitempty"`
	ConsumerID    string `json:"consumer_id,omitempty"`
	Enabled       bool   `json:"enabled"`
	Source        string `json:"source"`
	SystemManaged bool   `json:"system_managed"`
	Config        string `json:"config,omitempty"`
}

// PolicyConflict is a read-only warning such as duplicate rate-limiting.
type PolicyConflict struct {
	Kind       string   `json:"kind"`
	PluginName string   `json:"plugin_name"`
	Message    string   `json:"message"`
	PluginIDs  []string `json:"plugin_ids"`
	RouteID    string   `json:"route_id,omitempty"`
	RouteName  string   `json:"route_name,omitempty"`
}

// EffectiveRoutePolicies is the service vs route plugin set for one route.
type EffectiveRoutePolicies struct {
	RouteID        string            `json:"route_id"`
	RouteName      string            `json:"route_name"`
	ServicePlugins []EffectivePlugin `json:"service_plugins"`
	RoutePlugins   []EffectivePlugin `json:"route_plugins"`
	Enabled        []EffectivePlugin `json:"enabled"`
	Conflicts      []PolicyConflict  `json:"conflicts"`
}

// EffectiveServicePolicies groups plugins for one mapped service.
type EffectiveServicePolicies struct {
	ServiceID       string                   `json:"service_id"`
	ServiceName     string                   `json:"service_name"`
	ServicePlugins  []EffectivePlugin        `json:"service_plugins"`
	GlobalPlugins   []EffectivePlugin        `json:"global_plugins"`
	ConsumerPlugins []EffectivePlugin        `json:"consumer_plugins"`
	Routes          []EffectiveRoutePolicies `json:"routes"`
	Conflicts       []PolicyConflict         `json:"conflicts"`
}

// EffectivePolicyView is the read-only API, service, or MCP policies payload.
type EffectivePolicyView struct {
	Kind           string                     `json:"kind"`
	ResourceID     string                     `json:"resource_id"`
	Mapped         bool                       `json:"mapped"`
	Services       []EffectiveServicePolicies `json:"services"`
	ServicePlugins []EffectivePlugin          `json:"service_plugins,omitempty"`
	RoutePlugins   []EffectivePlugin          `json:"route_plugins,omitempty"`
	Enabled        []EffectivePlugin          `json:"enabled,omitempty"`
	Conflicts      []PolicyConflict           `json:"conflicts"`
}

func pluginSystemManaged(source string) bool {
	return strings.EqualFold(strings.TrimSpace(source), "system")
}

func toEffectivePlugin(plugin model.Plugin, scope string) EffectivePlugin {
	return EffectivePlugin{
		ID:            plugin.ID,
		Name:          plugin.Name,
		PluginName:    plugin.PluginName,
		Scope:         scope,
		ServiceID:     plugin.ServiceID,
		RouteID:       plugin.RouteID,
		ConsumerID:    plugin.ConsumerID,
		Enabled:       plugin.Enabled,
		Source:        plugin.Source,
		SystemManaged: pluginSystemManaged(plugin.Source),
		Config:        redactEffectiveConfig(plugin.PluginName, plugin.Config),
	}
}

func redactEffectiveConfig(pluginName, config string) string {
	if strings.TrimSpace(config) == "" {
		return "{}"
	}
	if pluginName != "request-transformer" {
		return config
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(config), &raw); err != nil {
		return "{}"
	}
	for _, section := range []string{"add", "replace", "append", "rename"} {
		redactTransformerSection(raw, section)
	}
	out, err := json.Marshal(raw)
	if err != nil {
		return "{}"
	}
	return string(out)
}

func redactTransformerSection(raw map[string]any, section string) {
	value, ok := raw[section]
	if !ok {
		return
	}
	typed, ok := value.(map[string]any)
	if !ok {
		return
	}
	headers, ok := typed["headers"]
	if !ok {
		return
	}
	switch list := headers.(type) {
	case []any:
		out := make([]any, 0, len(list))
		for _, item := range list {
			out = append(out, redactHeaderEntry(fmt.Sprint(item)))
		}
		typed["headers"] = out
	case []string:
		out := make([]string, 0, len(list))
		for _, item := range list {
			out = append(out, redactHeaderEntry(item))
		}
		typed["headers"] = out
	}
}

func redactHeaderEntry(entry string) string {
	name, _, found := strings.Cut(entry, ":")
	if !found {
		return entry
	}
	if isSecretHeader(name) {
		return strings.TrimSpace(name) + ":" + redactedHeaderValue
	}
	return entry
}

func enabledPlugins(items []EffectivePlugin) []EffectivePlugin {
	out := make([]EffectivePlugin, 0, len(items))
	for _, item := range items {
		if item.Enabled {
			out = append(out, item)
		}
	}
	return out
}

func detectPolicyConflicts(routeID, routeName string, enabled []EffectivePlugin) []PolicyConflict {
	conflicts := make([]PolicyConflict, 0)
	rateIDs := make([]string, 0)
	byName := map[string][]string{}
	for _, plugin := range enabled {
		name := strings.ToLower(strings.TrimSpace(plugin.PluginName))
		if name == "" {
			continue
		}
		byName[name] = append(byName[name], plugin.ID)
		if name == "rate-limiting" {
			rateIDs = append(rateIDs, plugin.ID)
		}
	}
	if len(rateIDs) > 1 {
		conflicts = append(conflicts, PolicyConflict{
			Kind:       conflictDuplicateRateLimiting,
			PluginName: "rate-limiting",
			Message:    "duplicate rate-limiting plugins apply to this route",
			PluginIDs:  rateIDs,
			RouteID:    routeID,
			RouteName:  routeName,
		})
	}
	for name, ids := range byName {
		if name == "rate-limiting" || len(ids) < 2 {
			continue
		}
		conflicts = append(conflicts, PolicyConflict{
			Kind:       conflictDuplicatePlugin,
			PluginName: name,
			Message:    "duplicate " + name + " plugins apply to this route",
			PluginIDs:  ids,
			RouteID:    routeID,
			RouteName:  routeName,
		})
	}
	return conflicts
}

func buildRoutePolicies(route model.Route, servicePlugins, allPlugins, globalPlugins []EffectivePlugin) EffectiveRoutePolicies {
	routePlugins := make([]EffectivePlugin, 0)
	for _, plugin := range allPlugins {
		if plugin.RouteID == route.ID && plugin.ConsumerID == "" {
			routePlugins = append(routePlugins, plugin)
		}
	}
	enabled := append(enabledPlugins(globalPlugins), enabledPlugins(servicePlugins)...)
	enabled = append(enabled, enabledPlugins(routePlugins)...)
	if enabled == nil {
		enabled = []EffectivePlugin{}
	}
	conflicts := detectPolicyConflicts(route.ID, route.Name, enabled)
	if servicePlugins == nil {
		servicePlugins = []EffectivePlugin{}
	}
	return EffectiveRoutePolicies{
		RouteID:        route.ID,
		RouteName:      route.Name,
		ServicePlugins: servicePlugins,
		RoutePlugins:   routePlugins,
		Enabled:        enabled,
		Conflicts:      conflicts,
	}
}

func collectConflicts(routes []EffectiveRoutePolicies) []PolicyConflict {
	out := make([]PolicyConflict, 0)
	for _, route := range routes {
		out = append(out, route.Conflicts...)
	}
	return out
}

func (s *GatewayService) EffectiveServicePolicies(ctx context.Context, serviceID, callerTenant string) (*EffectivePolicyView, error) {
	svc, err := s.GetService(ctx, serviceID, callerTenant)
	if err != nil {
		return nil, err
	}
	view, err := s.servicePolicyView(ctx, *svc, nil)
	if err != nil {
		return nil, err
	}
	return &EffectivePolicyView{
		Kind:       "service",
		ResourceID: svc.ID,
		Mapped:     true,
		Services:   []EffectiveServicePolicies{*view},
		Conflicts:  view.Conflicts,
	}, nil
}

func (s *GatewayService) servicePolicyView(ctx context.Context, svc model.Service, routeFilter map[string]bool) (*EffectiveServicePolicies, error) {
	plugins, err := s.plugins.ListByService(ctx, svc.ID)
	if err != nil {
		return nil, err
	}
	routes, err := s.routes.ListByService(ctx, svc.ID)
	if err != nil {
		return nil, err
	}
	servicePlugins := make([]EffectivePlugin, 0)
	all := make([]EffectivePlugin, 0, len(plugins))
	for _, plugin := range plugins {
		if plugin.TenantID != "" && plugin.TenantID != svc.TenantID {
			continue
		}
		if plugin.ConsumerID != "" {
			continue
		}
		scope := policyScopeService
		if plugin.RouteID != "" {
			scope = policyScopeRoute
		}
		item := toEffectivePlugin(plugin, scope)
		all = append(all, item)
		if plugin.RouteID == "" {
			servicePlugins = append(servicePlugins, item)
		}
	}
	globalPlugins, consumerPlugins, err := s.scopedPolicyPlugins(ctx, svc.TenantID, svc.Environment)
	if err != nil {
		return nil, err
	}
	routeViews := make([]EffectiveRoutePolicies, 0)
	for _, route := range routes {
		if route.TenantID != "" && route.TenantID != svc.TenantID {
			continue
		}
		if routeFilter != nil && !routeFilter[route.ID] {
			continue
		}
		routeViews = append(routeViews, buildRoutePolicies(route, servicePlugins, all, globalPlugins))
	}
	return &EffectiveServicePolicies{
		ServiceID:       svc.ID,
		ServiceName:     svc.Name,
		ServicePlugins:  servicePlugins,
		GlobalPlugins:   globalPlugins,
		ConsumerPlugins: consumerPlugins,
		Routes:          routeViews,
		Conflicts:       collectConflicts(routeViews),
	}, nil
}

func (s *GatewayService) scopedPolicyPlugins(ctx context.Context, tenantID, env string) ([]EffectivePlugin, []EffectivePlugin, error) {
	listed, err := s.plugins.List(ctx, tenantID, env)
	if err != nil {
		return nil, nil, err
	}
	globalPlugins := make([]EffectivePlugin, 0)
	consumerPlugins := make([]EffectivePlugin, 0)
	for _, plugin := range listed {
		if plugin.ConsumerID != "" {
			consumerPlugins = append(consumerPlugins, toEffectivePlugin(plugin, policyScopeConsumer))
			continue
		}
		if plugin.ServiceID == "" && plugin.RouteID == "" {
			globalPlugins = append(globalPlugins, toEffectivePlugin(plugin, policyScopeGlobal))
		}
	}
	return globalPlugins, consumerPlugins, nil
}

func (s *APICatalogService) SetPlugins(plugins PluginStore) {
	s.plugins = plugins
}

func (s *APICatalogService) EffectivePolicies(ctx context.Context, catalogID, callerTenant string) (*EffectivePolicyView, error) {
	item, err := s.requireCatalog(ctx, catalogID, callerTenant, false)
	if err != nil {
		return nil, err
	}
	mappings, err := s.store.ListMappings(ctx, item.ID)
	if err != nil {
		return nil, err
	}
	view := &EffectivePolicyView{
		Kind:       "api",
		ResourceID: item.ID,
		Mapped:     len(mappings) > 0,
		Services:   []EffectiveServicePolicies{},
		Conflicts:  []PolicyConflict{},
	}
	if !view.Mapped {
		return view, nil
	}
	if s.plugins == nil || s.services == nil || s.routes == nil {
		return view, nil
	}
	routeFilterByService := map[string]map[string]bool{}
	serviceWide := map[string]bool{}
	serviceIDs := map[string]bool{}
	for _, mapping := range mappings {
		serviceID := mapping.ServiceID
		if mapping.RouteID != "" {
			route, err := s.routes.GetByID(ctx, mapping.RouteID)
			if err != nil {
				return nil, err
			}
			if route.TenantID != item.TenantID {
				continue
			}
			serviceID = route.ServiceID
			if routeFilterByService[serviceID] == nil {
				routeFilterByService[serviceID] = map[string]bool{}
			}
			routeFilterByService[serviceID][route.ID] = true
		} else if mapping.ServiceID != "" {
			serviceWide[mapping.ServiceID] = true
		}
		if serviceID == "" {
			continue
		}
		serviceIDs[serviceID] = true
	}
	gateway := &GatewayService{services: s.services, routes: s.routes, plugins: s.plugins}
	for serviceID := range serviceIDs {
		svc, err := s.services.GetByID(ctx, serviceID)
		if err != nil {
			return nil, err
		}
		if svc.TenantID != item.TenantID {
			continue
		}
		filter := routeFilterByService[serviceID]
		if serviceWide[serviceID] {
			filter = nil
		}
		serviceView, err := gateway.servicePolicyView(ctx, *svc, filter)
		if err != nil {
			return nil, err
		}
		view.Services = append(view.Services, *serviceView)
		view.Conflicts = append(view.Conflicts, serviceView.Conflicts...)
	}
	return view, nil
}

func (s *MCPService) EffectivePolicies(ctx context.Context, serverID, callerTenant string) (*EffectivePolicyView, error) {
	server, err := s.GetServer(ctx, serverID, callerTenant)
	if err != nil {
		return nil, err
	}
	routePlugins := s.mcpRoutePlugins(server)
	globalPlugins := []EffectivePlugin{}
	consumerPlugins := []EffectivePlugin{}
	if s.plugins != nil {
		listed, err := s.plugins.List(ctx, server.TenantID, server.Env)
		if err != nil {
			return nil, err
		}
		for _, plugin := range listed {
			if plugin.ConsumerID != "" {
				consumerPlugins = append(consumerPlugins, toEffectivePlugin(plugin, policyScopeConsumer))
				continue
			}
			if plugin.ServiceID == "" && plugin.RouteID == "" {
				globalPlugins = append(globalPlugins, toEffectivePlugin(plugin, policyScopeGlobal))
			}
		}
	}
	enabled := append(enabledPlugins(globalPlugins), enabledPlugins(routePlugins)...)
	routeName := server.Name
	conflicts := detectPolicyConflicts(server.KongRouteID, routeName, enabled)
	routeView := EffectiveRoutePolicies{
		RouteID:        server.KongRouteID,
		RouteName:      routeName,
		ServicePlugins: []EffectivePlugin{},
		RoutePlugins:   routePlugins,
		Enabled:        enabled,
		Conflicts:      conflicts,
	}
	serviceView := EffectiveServicePolicies{
		ServiceID:       server.KongServiceID,
		ServiceName:     server.Name,
		ServicePlugins:  []EffectivePlugin{},
		GlobalPlugins:   globalPlugins,
		ConsumerPlugins: consumerPlugins,
		Routes:          []EffectiveRoutePolicies{routeView},
		Conflicts:       conflicts,
	}
	return &EffectivePolicyView{
		Kind:           "mcp",
		ResourceID:     server.ID,
		Mapped:         true,
		Services:       []EffectiveServicePolicies{serviceView},
		ServicePlugins: []EffectivePlugin{},
		RoutePlugins:   routePlugins,
		Enabled:        enabled,
		Conflicts:      conflicts,
	}, nil
}

func (s *MCPService) mcpRoutePlugins(server *model.MCPServer) []EffectivePlugin {
	enabled := server.Status != "disabled"
	out := make([]EffectivePlugin, 0, 4)
	if server.AuthType != "" && server.AuthType != "none" {
		out = append(out, EffectivePlugin{
			ID: server.KongAuthPluginID, Name: server.AuthType, PluginName: server.AuthType,
			Scope: policyScopeRoute, RouteID: server.KongRouteID, Enabled: enabled,
			Source: "system", SystemManaged: true, Config: "{}",
		})
	}
	if server.RateLimitRPM != nil && *server.RateLimitRPM > 0 {
		cfg, err := json.Marshal(map[string]any{"minute": *server.RateLimitRPM, "policy": "local"})
		if err != nil {
			cfg = []byte("{}")
		}
		out = append(out, EffectivePlugin{
			ID: server.KongRatePluginID, Name: "rate-limiting", PluginName: "rate-limiting",
			Scope: policyScopeRoute, RouteID: server.KongRouteID, Enabled: enabled,
			Source: "system", SystemManaged: true, Config: string(cfg),
		})
	}
	if server.Mode == mcpModeRestAdapter {
		out = append(out, EffectivePlugin{
			ID: server.KongTransformPluginID, Name: "request-transformer", PluginName: "request-transformer",
			Scope: policyScopeRoute, RouteID: server.KongRouteID, Enabled: enabled,
			Source: "system", SystemManaged: true,
			Config: `{"add":{"headers":["X-MCP-Runtime-Secret:[redacted]"]}}`,
		})
	}
	if strings.TrimSpace(s.usageIngest) != "" || strings.TrimSpace(server.KongLogPluginID) != "" {
		out = append(out, EffectivePlugin{
			ID: server.KongLogPluginID, Name: "http-log", PluginName: "http-log",
			Scope: policyScopeRoute, RouteID: server.KongRouteID, Enabled: enabled,
			Source: "system", SystemManaged: true, Config: "{}",
		})
	}
	return out
}
