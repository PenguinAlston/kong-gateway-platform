package service

import (
	"context"
	"fmt"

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

func (s *ConfigService) ImportYAML(ctx context.Context, tenantID, env, document string) error {
	if tenantID == "" {
		return fmt.Errorf("%w: tenant_id is required", ErrInvalid)
	}
	env, err := NormalizeEnv(env)
	if err != nil {
		return err
	}
	var file deckFile
	if err := yaml.Unmarshal([]byte(document), &file); err != nil {
		return fmt.Errorf("%w: deck yaml: %v", ErrInvalid, err)
	}
	for _, svc := range file.Services {
		created := &model.Service{
			TenantID: tenantID, Name: svc.Name, Protocol: svc.Protocol, Host: svc.Host,
			Port: svc.Port, Path: svc.Path, Environment: env, Status: "active",
		}
		if err := s.gateway.CreateService(ctx, created); err != nil {
			return err
		}
		for _, plugin := range svc.Plugins {
			if isManagedPlugin(plugin.Name) {
				continue
			}
			if err := createDeckPlugin(ctx, s.gateway, tenantID, env, created.ID, "", plugin); err != nil {
				return err
			}
		}
		for _, rt := range svc.Routes {
			route := &model.Route{
				TenantID: tenantID, ServiceID: created.ID, Name: rt.Name, Environment: env,
				StripPath: rt.StripPath, Status: "active",
			}
			if err := s.gateway.CreateRoute(ctx, route, rt.Paths, rt.Methods); err != nil {
				return err
			}
			for _, plugin := range rt.Plugins {
				if isManagedPlugin(plugin.Name) {
					continue
				}
				if err := createDeckPlugin(ctx, s.gateway, tenantID, env, created.ID, route.ID, plugin); err != nil {
					return err
				}
			}
		}
	}
	return nil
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
	case "key-auth", "jwt", "rate-limiting", "http-log":
		return true
	default:
		return false
	}
}
