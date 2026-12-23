package service

import (
	"context"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type deckFile struct {
	FormatVersion string        `yaml:"_format_version"`
	Services      []deckService `yaml:"services"`
}

type deckService struct {
	Name     string       `yaml:"name"`
	Protocol string       `yaml:"protocol"`
	Host     string       `yaml:"host"`
	Port     int          `yaml:"port"`
	Path     string       `yaml:"path,omitempty"`
	Routes   []deckRoute  `yaml:"routes,omitempty"`
	Plugins  []deckPlugin `yaml:"plugins,omitempty"`
}

type deckRoute struct {
	Name      string       `yaml:"name"`
	Paths     []string     `yaml:"paths"`
	Methods   []string     `yaml:"methods,omitempty"`
	StripPath bool         `yaml:"strip_path"`
	Plugins   []deckPlugin `yaml:"plugins,omitempty"`
}

type deckPlugin struct {
	Name   string         `yaml:"name"`
	Config map[string]any `yaml:"config,omitempty"`
}

func (s *ConfigService) ExportYAML(ctx context.Context, tenantID, env string) (string, error) {
	if tenantID == "" {
		return "", fmt.Errorf("%w: tenant_id is required", ErrInvalid)
	}
	env, err := NormalizeEnv(env)
	if err != nil {
		return "", err
	}
	snap, err := s.gateway.Snapshot(ctx, tenantID, env)
	if err != nil {
		return "", err
	}
	file, err := snapshotToDeck(snap)
	if err != nil {
		return "", err
	}
	raw, err := yaml.Marshal(file)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (s *ConfigService) PreviewImport(ctx context.Context, tenantID, env, document string) (model.DeckPlan, error) {
	plan, err := s.prepareDeck(ctx, tenantID, env, document)
	if err != nil {
		return model.DeckPlan{}, err
	}
	return plan.view, nil
}

func (s *ConfigService) ImportYAML(ctx context.Context, tenantID, env, document string) error {
	plan, err := s.prepareDeck(ctx, tenantID, env, document)
	if err != nil {
		return err
	}
	if !plan.view.Valid {
		return fmt.Errorf("%w: deck import has conflicts", ErrConflict)
	}
	if err := s.applyDeck(ctx, tenantID, env, plan); err != nil {
		return err
	}
	summary := map[string]int{"creates": len(plan.view.Creates), "updates": len(plan.view.Updates)}
	return recordChange(ctx, s.auditor, "config.import", "deck", env, tenantID, nil, summary)
}

type deckServiceOp struct {
	action  string
	service model.Service
}

type deckRouteOp struct {
	action      string
	serviceName string
	route       model.Route
	paths       []string
	methods     []string
}

type deckPluginOp struct {
	action      string
	serviceName string
	routeName   string
	plugin      model.Plugin
}

type deckApply struct {
	view     model.DeckPlan
	services []deckServiceOp
	routes   []deckRouteOp
	plugins  []deckPluginOp
}

func (s *ConfigService) prepareDeck(ctx context.Context, tenantID, env, document string) (deckApply, error) {
	if tenantID == "" {
		return deckApply{}, fmt.Errorf("%w: tenant_id is required", ErrInvalid)
	}
	env, err := NormalizeEnv(env)
	if err != nil {
		return deckApply{}, err
	}
	var file deckFile
	if err := yaml.Unmarshal([]byte(document), &file); err != nil {
		return deckApply{}, fmt.Errorf("%w: deck yaml: %v", ErrInvalid, err)
	}
	snap, err := s.gateway.Snapshot(ctx, tenantID, env)
	if err != nil {
		return deckApply{}, err
	}
	return planDeck(tenantID, env, file, snap), nil
}

func planDeck(tenantID, env string, file deckFile, snap model.Snapshot) deckApply {
	plan := deckApply{view: emptyDeckPlan()}
	existingServices := map[string]model.Service{}
	for _, svc := range snap.Services {
		existingServices[svc.Name] = svc
	}
	existingRoutes := map[string]model.Route{}
	for _, rt := range snap.Routes {
		existingRoutes[rt.Name] = rt
	}
	serviceNames := serviceNames(snap)
	routeNames := routeNames(snap)
	existingPlugins := map[string]model.Plugin{}
	for _, plugin := range snap.Plugins {
		existingPlugins[pluginIdentity(plugin, serviceNames, routeNames)] = plugin
	}
	seenServices := map[string]bool{}
	seenRoutes := map[string]bool{}
	for _, svc := range file.Services {
		if stringsTrim(svc.Name) == "" || stringsTrim(svc.Host) == "" {
			plan.view.Valid = false
			plan.view.Conflicts = append(plan.view.Conflicts, model.ResourceChange{
				Kind: "service", Name: svc.Name, Action: "conflict", Reason: "name and host are required",
			})
			continue
		}
		if svc.Port != 0 && (svc.Port < 1 || svc.Port > 65535) {
			plan.view.Valid = false
			plan.view.Conflicts = append(plan.view.Conflicts, model.ResourceChange{
				Kind: "service", Name: svc.Name, Action: "conflict", Reason: "invalid port",
			})
			continue
		}
		if seenServices[svc.Name] {
			plan.view.Valid = false
			plan.view.Conflicts = append(plan.view.Conflicts, model.ResourceChange{
				Kind: "service", Name: svc.Name, Action: "conflict", Reason: "duplicate service name in file",
			})
			continue
		}
		seenServices[svc.Name] = true
		desired := model.Service{
			TenantID: tenantID, Name: svc.Name, Protocol: svc.Protocol, Host: svc.Host,
			Port: svc.Port, Path: svc.Path, Environment: env, Status: "active",
		}
		if desired.Protocol == "" {
			desired.Protocol = "http"
		}
		if desired.Port == 0 {
			desired.Port = 80
		}
		if desired.Path == "" {
			desired.Path = "/"
		}
		if current, ok := existingServices[svc.Name]; ok {
			desired.ID = current.ID
			fields := serviceFields(&current, &desired)
			if len(fields) > 0 {
				plan.services = append(plan.services, deckServiceOp{action: "update", service: desired})
				plan.view.Updates = append(plan.view.Updates, model.ResourceChange{Kind: "service", Name: svc.Name, Action: "updated", Fields: fields})
			}
		} else {
			plan.services = append(plan.services, deckServiceOp{action: "create", service: desired})
			plan.view.Creates = append(plan.view.Creates, model.ResourceChange{Kind: "service", Name: svc.Name, Action: "added", Fields: serviceFields(nil, &desired)})
		}
		for _, plugin := range svc.Plugins {
			appendDeckPlugin(&plan, existingPlugins, tenantID, env, svc.Name, "", plugin)
		}
		for _, rt := range svc.Routes {
			if stringsTrim(rt.Name) == "" || len(rt.Paths) == 0 {
				plan.view.Valid = false
				plan.view.Conflicts = append(plan.view.Conflicts, model.ResourceChange{
					Kind: "route", Name: rt.Name, Action: "conflict", Reason: "name and paths are required",
				})
				continue
			}
			if seenRoutes[rt.Name] {
				plan.view.Valid = false
				plan.view.Conflicts = append(plan.view.Conflicts, model.ResourceChange{
					Kind: "route", Name: rt.Name, Action: "conflict", Reason: "duplicate route name in file",
				})
				continue
			}
			seenRoutes[rt.Name] = true
			encodedPaths, err := encodeList(rt.Paths)
			if err != nil {
				plan.view.Valid = false
				plan.view.Conflicts = append(plan.view.Conflicts, model.ResourceChange{
					Kind: "route", Name: rt.Name, Action: "conflict", Reason: err.Error(),
				})
				continue
			}
			encodedMethods, err := encodeList(rt.Methods)
			if err != nil {
				plan.view.Valid = false
				plan.view.Conflicts = append(plan.view.Conflicts, model.ResourceChange{
					Kind: "route", Name: rt.Name, Action: "conflict", Reason: err.Error(),
				})
				continue
			}
			desiredRoute := model.Route{
				TenantID: tenantID, Name: rt.Name, Paths: encodedPaths, Methods: encodedMethods,
				Environment: env, StripPath: rt.StripPath, Status: "active",
			}
			if current, ok := existingRoutes[rt.Name]; ok {
				desiredRoute.ID = current.ID
				prevService := serviceNames[current.ServiceID]
				currentCopy := current
				fields, err := routeFields(&currentCopy, &desiredRoute, prevService, svc.Name)
				if err != nil {
					plan.view.Valid = false
					plan.view.Conflicts = append(plan.view.Conflicts, model.ResourceChange{
						Kind: "route", Name: rt.Name, Action: "conflict", Reason: err.Error(),
					})
					continue
				}
				if len(fields) > 0 {
					plan.routes = append(plan.routes, deckRouteOp{
						action: "update", serviceName: svc.Name, route: desiredRoute, paths: rt.Paths, methods: rt.Methods,
					})
					plan.view.Updates = append(plan.view.Updates, model.ResourceChange{Kind: "route", Name: rt.Name, Action: "updated", Fields: fields})
				}
			} else {
				fields, err := routeFields(nil, &desiredRoute, "", svc.Name)
				if err != nil {
					plan.view.Valid = false
					plan.view.Conflicts = append(plan.view.Conflicts, model.ResourceChange{
						Kind: "route", Name: rt.Name, Action: "conflict", Reason: err.Error(),
					})
					continue
				}
				plan.routes = append(plan.routes, deckRouteOp{
					action: "create", serviceName: svc.Name, route: desiredRoute, paths: rt.Paths, methods: rt.Methods,
				})
				plan.view.Creates = append(plan.view.Creates, model.ResourceChange{Kind: "route", Name: rt.Name, Action: "added", Fields: fields})
			}
			for _, plugin := range rt.Plugins {
				appendDeckPlugin(&plan, existingPlugins, tenantID, env, svc.Name, rt.Name, plugin)
			}
		}
	}
	return plan
}

func appendDeckPlugin(plan *deckApply, existing map[string]model.Plugin, tenantID, env, serviceName, routeName string, plugin deckPlugin) {
	if stringsTrim(plugin.Name) == "" {
		plan.view.Valid = false
		plan.view.Conflicts = append(plan.view.Conflicts, model.ResourceChange{
			Kind: "plugin", Name: plugin.Name, Action: "conflict", Reason: "plugin name is required",
		})
		return
	}
	if isManagedPlugin(plugin.Name) {
		return
	}
	encoded, err := jsonMarshal(plugin.Config)
	if err != nil {
		plan.view.Valid = false
		plan.view.Conflicts = append(plan.view.Conflicts, model.ResourceChange{
			Kind: "plugin", Name: plugin.Name, Action: "conflict", Reason: "config must be a JSON object",
		})
		return
	}
	desired := model.Plugin{
		TenantID: tenantID, Name: plugin.Name, PluginName: plugin.Name, Config: encoded,
		Enabled: true, Source: "user", Environment: env, Status: "active",
	}
	key := plugin.Name + "|" + serviceName + "|" + routeName + "|" + plugin.Name
	label := plugin.Name + " @ " + serviceName
	if routeName != "" {
		label += "/" + routeName
	}
	if current, ok := existing[key]; ok {
		fields := pluginFields(&current, &desired)
		if len(fields) == 0 {
			return
		}
		desired.ID = current.ID
		desired.ServiceID = current.ServiceID
		desired.RouteID = current.RouteID
		plan.plugins = append(plan.plugins, deckPluginOp{
			action: "update", serviceName: serviceName, routeName: routeName, plugin: desired,
		})
		plan.view.Updates = append(plan.view.Updates, model.ResourceChange{Kind: "plugin", Name: label, Action: "updated", Fields: fields})
		return
	}
	plan.plugins = append(plan.plugins, deckPluginOp{
		action: "create", serviceName: serviceName, routeName: routeName, plugin: desired,
	})
	plan.view.Creates = append(plan.view.Creates, model.ResourceChange{Kind: "plugin", Name: label, Action: "added", Fields: pluginFields(nil, &desired)})
}

func (s *ConfigService) applyDeck(ctx context.Context, tenantID, env string, plan deckApply) error {
	snap, err := s.gateway.Snapshot(ctx, tenantID, env)
	if err != nil {
		return err
	}
	serviceIDs := map[string]string{}
	for _, svc := range snap.Services {
		serviceIDs[svc.Name] = svc.ID
	}
	routeIDs := map[string]string{}
	for _, rt := range snap.Routes {
		routeIDs[rt.Name] = rt.ID
	}
	for _, op := range plan.services {
		svc := op.service
		if op.action == "create" {
			svc.ID = ""
			svc.KongID = ""
			if err := s.gateway.CreateService(ctx, &svc); err != nil {
				return err
			}
			serviceIDs[svc.Name] = svc.ID
			continue
		}
		if err := s.gateway.UpdateService(ctx, &svc, tenantID); err != nil {
			return err
		}
	}
	for _, op := range plan.routes {
		serviceID := serviceIDs[op.serviceName]
		if serviceID == "" {
			return fmt.Errorf("%w: service %s is missing", ErrInvalid, op.serviceName)
		}
		if op.action == "create" {
			route := &model.Route{
				TenantID: tenantID, ServiceID: serviceID, Name: op.route.Name, Environment: env,
				StripPath: op.route.StripPath, Status: "active",
			}
			if err := s.gateway.CreateRoute(ctx, route, op.paths, op.methods); err != nil {
				return err
			}
			routeIDs[route.Name] = route.ID
			continue
		}
		paths, err := encodeList(op.paths)
		if err != nil {
			return err
		}
		methods, err := encodeList(op.methods)
		if err != nil {
			return err
		}
		incoming := &model.Route{
			ID: op.route.ID, ServiceID: serviceID, Name: op.route.Name, Paths: paths, Methods: methods,
			Environment: env, Status: "active",
		}
		strip := op.route.StripPath
		if err := s.gateway.UpdateRoute(ctx, incoming, tenantID, &strip); err != nil {
			return err
		}
	}
	for _, op := range plan.plugins {
		plugin := op.plugin
		plugin.TenantID = tenantID
		plugin.Environment = env
		plugin.ServiceID = serviceIDs[op.serviceName]
		plugin.RouteID = ""
		if op.routeName != "" {
			plugin.RouteID = routeIDs[op.routeName]
		}
		if op.action == "create" {
			plugin.ID = ""
			plugin.KongID = ""
			if err := s.gateway.CreatePlugin(ctx, &plugin); err != nil {
				return err
			}
			continue
		}
		enabled := true
		if err := s.gateway.UpdatePlugin(ctx, &plugin, tenantID, &enabled); err != nil {
			return err
		}
	}
	return nil
}

func stringsTrim(value string) string {
	return strings.TrimSpace(value)
}

func snapshotToDeck(snap model.Snapshot) (deckFile, error) {
	routesByService := map[string][]model.Route{}
	for _, route := range snap.Routes {
		routesByService[route.ServiceID] = append(routesByService[route.ServiceID], route)
	}
	pluginsByService := map[string][]model.Plugin{}
	pluginsByRoute := map[string][]model.Plugin{}
	for _, plugin := range snap.Plugins {
		if isManagedPlugin(plugin.PluginName) {
			continue
		}
		if plugin.RouteID != "" {
			pluginsByRoute[plugin.RouteID] = append(pluginsByRoute[plugin.RouteID], plugin)
			continue
		}
		pluginsByService[plugin.ServiceID] = append(pluginsByService[plugin.ServiceID], plugin)
	}
	file := deckFile{FormatVersion: "3.0"}
	for _, svc := range snap.Services {
		item := deckService{
			Name: svc.Name, Protocol: svc.Protocol, Host: svc.Host, Port: svc.Port, Path: svc.Path,
			Plugins: pluginsToDeck(pluginsByService[svc.ID]),
		}
		for _, route := range routesByService[svc.ID] {
			paths, err := decodeList(route.Paths)
			if err != nil {
				return deckFile{}, err
			}
			methods, err := decodeList(route.Methods)
			if err != nil {
				return deckFile{}, err
			}
			item.Routes = append(item.Routes, deckRoute{
				Name: route.Name, Paths: paths, Methods: methods, StripPath: route.StripPath,
				Plugins: pluginsToDeck(pluginsByRoute[route.ID]),
			})
		}
		file.Services = append(file.Services, item)
	}
	return file, nil
}

func pluginsToDeck(plugins []model.Plugin) []deckPlugin {
	out := make([]deckPlugin, 0, len(plugins))
	for _, plugin := range plugins {
		cfg, err := parseConfig(plugin.Config)
		if err != nil {
			cfg = map[string]any{}
		}
		out = append(out, deckPlugin{Name: plugin.PluginName, Config: cfg})
	}
	return out
}

func createDeckPlugin(ctx context.Context, gateway *GatewayService, tenantID, env, serviceID, routeID string, plugin deckPlugin) error {
	encoded, err := jsonMarshal(plugin.Config)
	if err != nil {
		return err
	}
	return gateway.CreatePlugin(ctx, &model.Plugin{
		TenantID: tenantID, Name: plugin.Name, PluginName: plugin.Name, ServiceID: serviceID,
		RouteID: routeID, Config: encoded, Enabled: true, Source: "user", Environment: env, Status: "active",
	})
}

func isManagedPlugin(name string) bool {
	switch name {
	case "key-auth", "jwt", "rate-limiting", "http-log", "acl":
		return true
	default:
		return false
	}
}
