package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type ServiceStore interface {
	Create(ctx context.Context, s *model.Service) error
	Update(ctx context.Context, s *model.Service) error
	Delete(ctx context.Context, id string) error
	GetByID(ctx context.Context, id string) (*model.Service, error)
	List(ctx context.Context, tenantID, env string) ([]model.Service, error)
	ListAll(ctx context.Context, env string) ([]model.Service, error)
}

type RouteStore interface {
	Create(ctx context.Context, rt *model.Route) error
	Update(ctx context.Context, rt *model.Route) error
	Delete(ctx context.Context, id string) error
	GetByID(ctx context.Context, id string) (*model.Route, error)
	List(ctx context.Context, tenantID, env string) ([]model.Route, error)
	ListAll(ctx context.Context, env string) ([]model.Route, error)
	ListByService(ctx context.Context, serviceID string) ([]model.Route, error)
	Count(ctx context.Context, tenantID string) (int, error)
}

type PluginStore interface {
	Create(ctx context.Context, p *model.Plugin) error
	Update(ctx context.Context, p *model.Plugin) error
	Delete(ctx context.Context, id string) error
	GetByID(ctx context.Context, id string) (*model.Plugin, error)
	List(ctx context.Context, tenantID, env string) ([]model.Plugin, error)
	ListAll(ctx context.Context, env string) ([]model.Plugin, error)
	ListByService(ctx context.Context, serviceID string) ([]model.Plugin, error)
	ListByRoute(ctx context.Context, routeID string) ([]model.Plugin, error)
}

type EnvironmentReplacer interface {
	Replace(ctx context.Context, tenantID, env string, services []model.Service, routes []model.Route, plugins []model.Plugin, upstreams []model.GatewayUpstream, targets []model.GatewayTarget) error
}

type KongGateway interface {
	GetService(ctx context.Context, id string) (*kong.Service, error)
	CreateService(ctx context.Context, body kong.Service) (*kong.Service, error)
	UpdateService(ctx context.Context, id string, body kong.Service) (*kong.Service, error)
	DeleteService(ctx context.Context, id string) error
	GetRoute(ctx context.Context, id string) (*kong.Route, error)
	CreateRoute(ctx context.Context, serviceID string, body kong.Route) (*kong.Route, error)
	UpdateRoute(ctx context.Context, id string, body kong.Route) (*kong.Route, error)
	DeleteRoute(ctx context.Context, id string) error
	GetPlugin(ctx context.Context, id string) (*kong.Plugin, error)
	CreatePlugin(ctx context.Context, body kong.Plugin) (*kong.Plugin, error)
	UpdatePlugin(ctx context.Context, id string, body kong.Plugin) (*kong.Plugin, error)
	DeletePlugin(ctx context.Context, id string) error
	ListServices(ctx context.Context) ([]kong.Service, error)
	ListRoutes(ctx context.Context) ([]kong.Route, error)
	ListPlugins(ctx context.Context) ([]kong.Plugin, error)
	GetUpstream(ctx context.Context, id string) (*kong.Upstream, error)
	CreateUpstream(ctx context.Context, body kong.Upstream) (*kong.Upstream, error)
	UpdateUpstream(ctx context.Context, id string, body kong.Upstream) (*kong.Upstream, error)
	DeleteUpstream(ctx context.Context, id string) error
	ListUpstreams(ctx context.Context) ([]kong.Upstream, error)
	GetTarget(ctx context.Context, upstreamID, targetID string) (*kong.Target, error)
	CreateTarget(ctx context.Context, upstreamID string, body kong.Target) (*kong.Target, error)
	DeleteTarget(ctx context.Context, upstreamID, targetID string) error
	ListTargets(ctx context.Context, upstreamID string) ([]kong.Target, error)
	ListUpstreamHealth(ctx context.Context, upstreamID string) ([]kong.UpstreamHealth, error)
}

// UpstreamStore persists Kong Upstream and Target rows.
type UpstreamStore interface {
	CreateUpstream(ctx context.Context, item *model.GatewayUpstream) error
	UpdateUpstream(ctx context.Context, item *model.GatewayUpstream) error
	DeleteUpstream(ctx context.Context, id string) error
	GetUpstream(ctx context.Context, id string) (*model.GatewayUpstream, error)
	ListUpstreams(ctx context.Context, tenantID, env string) ([]model.GatewayUpstream, error)
	ListAllUpstreams(ctx context.Context, env string) ([]model.GatewayUpstream, error)
	CountServicesByUpstream(ctx context.Context, upstreamID string) (int, error)
	CreateTarget(ctx context.Context, item *model.GatewayTarget) error
	UpdateTarget(ctx context.Context, item *model.GatewayTarget) error
	DeleteTarget(ctx context.Context, id string) error
	GetTarget(ctx context.Context, id string) (*model.GatewayTarget, error)
	ListTargets(ctx context.Context, tenantID, env string) ([]model.GatewayTarget, error)
	ListAllTargets(ctx context.Context, env string) ([]model.GatewayTarget, error)
	ListTargetsByUpstream(ctx context.Context, upstreamID string) ([]model.GatewayTarget, error)
}

type CredentialLookup interface {
	ActiveTypes(ctx context.Context, tenantID string) (map[string]bool, error)
}

type GatewayService struct {
	services    ServiceStore
	routes      RouteStore
	plugins     PluginStore
	catalog     EnvironmentReplacer
	kong        KongGateway
	mcp         *MCPService
	lookup      CredentialLookup
	tenants     TenantReader
	auditor     Auditor
	usageIngest string
	usageToken  string
	apps        PluginConsumerResolver
	upstreams   UpstreamStore
}

// PluginConsumerResolver looks up an App and ensures its Kong consumer exists.
type PluginConsumerResolver interface {
	PluginConsumerTenant(ctx context.Context, appID string) (string, error)
	ResolvePluginConsumer(ctx context.Context, appID, tenantID string) (kongConsumerID string, err error)
}

type TenantReader interface {
	GetByID(ctx context.Context, id string) (*model.Tenant, error)
}

func NewGatewayService(services ServiceStore, routes RouteStore, plugins PluginStore, catalog EnvironmentReplacer, kongClient KongGateway) *GatewayService {
	return &GatewayService{services: services, routes: routes, plugins: plugins, catalog: catalog, kong: kongClient}
}

func (s *GatewayService) SetCredentialLookup(lookup CredentialLookup) {
	s.lookup = lookup
}

func (s *GatewayService) SetApps(apps PluginConsumerResolver) {
	s.apps = apps
}

func (s *GatewayService) SetTenantReader(tenants TenantReader) {
	s.tenants = tenants
}

func (s *GatewayService) SetAuditor(auditor Auditor) {
	s.auditor = auditor
}

func (s *GatewayService) SetUsageIngest(endpoint, token string) {
	s.usageIngest = endpoint
	s.usageToken = token
}

func (s *GatewayService) SetMCP(mcp *MCPService) {
	s.mcp = mcp
}

func (s *GatewayService) SetUpstreams(store UpstreamStore) {
	s.upstreams = store
}

func (s *GatewayService) ManagesGatewayUpstreams() bool {
	return s.upstreams != nil
}

func (s *GatewayService) ManagesMCP() bool {
	return s.mcp != nil
}

func (s *GatewayService) ListServices(ctx context.Context, tenantID, env string) ([]model.Service, error) {
	if err := requireTenantID(tenantID); err != nil {
		return nil, err
	}
	env, err := optionalEnv(env)
	if err != nil {
		return nil, err
	}
	return s.services.List(ctx, tenantID, env)
}

func (s *GatewayService) ListAllServices(ctx context.Context, env string) ([]model.Service, error) {
	env, err := optionalEnv(env)
	if err != nil {
		return nil, err
	}
	return s.services.ListAll(ctx, env)
}

func (s *GatewayService) CreateService(ctx context.Context, svc *model.Service) error {
	if err := prepareService(svc); err != nil {
		return err
	}
	if err := s.services.Create(ctx, svc); err != nil {
		return err
	}
	if LiveSync(svc.Environment) {
		if err := s.pushService(ctx, svc); err != nil {
			return rolledBack(err, s.services.Delete(ctx, svc.ID))
		}
		if err := s.attachExistingAuth(ctx, svc); err != nil {
			if delErr := s.kong.DeleteService(ctx, svc.KongID); delErr != nil {
				return fmt.Errorf("%w; kong cleanup: %v", err, delErr)
			}
			return rolledBack(err, s.services.Delete(ctx, svc.ID))
		}
	} else if err := s.attachExistingAuth(ctx, svc); err != nil {
		return rolledBack(err, s.services.Delete(ctx, svc.ID))
	}
	return recordChange(ctx, s.auditor, "service.create", "service", svc.ID, svc.TenantID, nil, svc)
}

func (s *GatewayService) UpdateService(ctx context.Context, incoming *model.Service, callerTenant string) error {
	prev, err := s.services.GetByID(ctx, incoming.ID)
	if err != nil {
		return err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return err
	}
	next := mergeService(prev, incoming)
	if err := prepareService(next); err != nil {
		return err
	}
	if err := s.services.Update(ctx, next); err != nil {
		return err
	}
	if LiveSync(next.Environment) {
		if err := s.pushService(ctx, next); err != nil {
			return rolledBack(err, s.services.Update(ctx, prev))
		}
	}
	*incoming = *next
	return recordChange(ctx, s.auditor, "service.update", "service", next.ID, next.TenantID, prev, next)
}

func (s *GatewayService) DeleteService(ctx context.Context, id, callerTenant string) error {
	prev, err := s.services.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return err
	}
	routes, err := s.routes.ListByService(ctx, id)
	if err != nil {
		return err
	}
	plugins, err := s.plugins.ListByService(ctx, id)
	if err != nil {
		return err
	}
	if LiveSync(prev.Environment) {
		if prev.Status != statusKongDeleted {
			if err := s.markServiceTreeDeleting(ctx, prev, routes, plugins); err != nil {
				return err
			}
			if err := s.deleteServiceFromKong(ctx, prev, routes, plugins); err != nil {
				return rolledBack(err, s.restoreServiceTreeStatus(ctx, prev, routes, plugins))
			}
			if err := s.markServiceTreeStatus(ctx, prev, routes, plugins, statusKongDeleted); err != nil {
				return fmt.Errorf("%w; kong resource removed, retry delete to finish platform cleanup", err)
			}
		}
		if err := s.services.Delete(ctx, id); err != nil {
			return fmt.Errorf("%w; kong resource removed, retry delete to finish platform cleanup", err)
		}
	} else if err := s.services.Delete(ctx, id); err != nil {
		return err
	}
	return recordChange(ctx, s.auditor, "service.delete", "service", prev.ID, prev.TenantID, prev, nil)
}

func (s *GatewayService) ListRoutes(ctx context.Context, tenantID, env string) ([]model.Route, error) {
	if err := requireTenantID(tenantID); err != nil {
		return nil, err
	}
	env, err := optionalEnv(env)
	if err != nil {
		return nil, err
	}
	return s.routes.List(ctx, tenantID, env)
}

func (s *GatewayService) ListAllRoutes(ctx context.Context, env string) ([]model.Route, error) {
	env, err := optionalEnv(env)
	if err != nil {
		return nil, err
	}
	return s.routes.ListAll(ctx, env)
}

func (s *GatewayService) CreateRoute(ctx context.Context, rt *model.Route, paths, methods []string) error {
	svc, err := s.services.GetByID(ctx, rt.ServiceID)
	if err != nil {
		return err
	}
	if rt.TenantID == "" {
		rt.TenantID = svc.TenantID
	}
	if svc.TenantID != rt.TenantID {
		return ErrForbidden
	}
	if rt.Environment == "" {
		rt.Environment = svc.Environment
	}
	if err := prepareRoute(rt, paths, methods); err != nil {
		return err
	}
	if rt.Environment != svc.Environment {
		return fmt.Errorf("%w: route environment must match its service", ErrInvalid)
	}
	if err := s.enforceRouteQuota(ctx, rt.TenantID); err != nil {
		return err
	}
	if err := s.routes.Create(ctx, rt); err != nil {
		return err
	}
	if LiveSync(rt.Environment) {
		if err := s.pushRoute(ctx, rt); err != nil {
			return rolledBack(err, s.routes.Delete(ctx, rt.ID))
		}
		if err := s.applyRouteControls(ctx, rt); err != nil {
			return s.rollbackRoute(ctx, rt, err)
		}
	} else if err := s.applyRouteControls(ctx, rt); err != nil {
		return rolledBack(err, s.routes.Delete(ctx, rt.ID))
	}
	return recordChange(ctx, s.auditor, "route.create", "route", rt.ID, rt.TenantID, nil, rt)
}

func (s *GatewayService) UpdateRoute(ctx context.Context, incoming *model.Route, callerTenant string, stripPath *bool) error {
	prev, err := s.routes.GetByID(ctx, incoming.ID)
	if err != nil {
		return err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return err
	}
	next := mergeRoute(prev, incoming)
	if stripPath != nil {
		next.StripPath = *stripPath
	}
	svc, err := s.services.GetByID(ctx, next.ServiceID)
	if err != nil {
		return err
	}
	if svc.TenantID != next.TenantID || svc.Environment != next.Environment {
		return fmt.Errorf("%w: route must stay on a service in the same tenant and environment", ErrInvalid)
	}
	paths, err := decodeList(next.Paths)
	if err != nil {
		return err
	}
	methods, err := decodeList(next.Methods)
	if err != nil {
		return err
	}
	if err := prepareRoute(next, paths, methods); err != nil {
		return err
	}
	if err := s.routes.Update(ctx, next); err != nil {
		return err
	}
	if LiveSync(next.Environment) {
		if err := s.pushRoute(ctx, next); err != nil {
			return rolledBack(err, s.routes.Update(ctx, prev))
		}
	}
	*incoming = *next
	return recordChange(ctx, s.auditor, "route.update", "route", next.ID, next.TenantID, prev, next)
}

func (s *GatewayService) DeleteRoute(ctx context.Context, id, callerTenant string) error {
	prev, err := s.routes.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return err
	}
	plugins, err := s.plugins.ListByRoute(ctx, id)
	if err != nil {
		return err
	}
	if LiveSync(prev.Environment) {
		if prev.Status != statusKongDeleted {
			if err := s.markRouteDeleting(ctx, prev, plugins); err != nil {
				return err
			}
			if err := s.deleteRouteFromKong(ctx, prev, plugins); err != nil {
				return rolledBack(err, s.restoreRouteStatus(ctx, prev, plugins))
			}
			if err := s.markRouteStatus(ctx, prev, plugins, statusKongDeleted); err != nil {
				return fmt.Errorf("%w; kong resource removed, retry delete to finish platform cleanup", err)
			}
		}
		if err := s.routes.Delete(ctx, id); err != nil {
			return fmt.Errorf("%w; kong resource removed, retry delete to finish platform cleanup", err)
		}
	} else if err := s.routes.Delete(ctx, id); err != nil {
		return err
	}
	return recordChange(ctx, s.auditor, "route.delete", "route", prev.ID, prev.TenantID, prev, nil)
}

func (s *GatewayService) ListPlugins(ctx context.Context, tenantID, env string) ([]model.Plugin, error) {
	if err := requireTenantID(tenantID); err != nil {
		return nil, err
	}
	env, err := optionalEnv(env)
	if err != nil {
		return nil, err
	}
	return s.plugins.List(ctx, tenantID, env)
}

func (s *GatewayService) ListAllPlugins(ctx context.Context, env string) ([]model.Plugin, error) {
	env, err := optionalEnv(env)
	if err != nil {
		return nil, err
	}
	return s.plugins.ListAll(ctx, env)
}

func (s *GatewayService) CreatePlugin(ctx context.Context, p *model.Plugin) error {
	return s.createPlugin(ctx, p, false)
}

func (s *GatewayService) createPlugin(ctx context.Context, p *model.Plugin, forceLive bool) error {
	if err := s.preparePlugin(ctx, p); err != nil {
		return err
	}
	if err := s.plugins.Create(ctx, p); err != nil {
		return err
	}
	if forceLive || LiveSync(p.Environment) {
		if err := s.pushPlugin(ctx, p); err != nil {
			return rolledBack(err, s.plugins.Delete(ctx, p.ID))
		}
	}
	return recordChange(ctx, s.auditor, "plugin.create", "plugin", p.ID, p.TenantID, nil, p)
}

func (s *GatewayService) UpdatePlugin(ctx context.Context, incoming *model.Plugin, callerTenant string, enabled *bool) error {
	prev, err := s.plugins.GetByID(ctx, incoming.ID)
	if err != nil {
		return err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return err
	}
	next := mergePlugin(prev, incoming)
	if enabled != nil {
		next.Enabled = *enabled
	}
	if err := s.preparePlugin(ctx, next); err != nil {
		return err
	}
	if err := s.plugins.Update(ctx, next); err != nil {
		return err
	}
	if LiveSync(next.Environment) {
		if err := s.pushPlugin(ctx, next); err != nil {
			return rolledBack(err, s.plugins.Update(ctx, prev))
		}
	}
	*incoming = *next
	return recordChange(ctx, s.auditor, "plugin.update", "plugin", next.ID, next.TenantID, prev, next)
}

func (s *GatewayService) DeletePlugin(ctx context.Context, id, callerTenant string) error {
	prev, err := s.plugins.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return err
	}
	if LiveSync(prev.Environment) {
		previousStatus := prev.Status
		if prev.Status != statusKongDeleted {
			if prev.Status != statusDeleting {
				marked := *prev
				marked.Status = statusDeleting
				if err := s.plugins.Update(ctx, &marked); err != nil {
					return err
				}
			}
			if prev.KongID != "" {
				if err := s.ensureKongPluginOwned(ctx, prev.ID, prev.TenantID, prev.KongID); err != nil {
					restored := *prev
					restored.Status = previousStatus
					return rolledBack(err, s.plugins.Update(ctx, &restored))
				}
				if err := s.kong.DeletePlugin(ctx, prev.KongID); err != nil {
					restored := *prev
					restored.Status = previousStatus
					return rolledBack(err, s.plugins.Update(ctx, &restored))
				}
			}
			marked := *prev
			marked.Status = statusKongDeleted
			if err := s.plugins.Update(ctx, &marked); err != nil {
				return fmt.Errorf("%w; kong resource removed, retry delete to finish platform cleanup", err)
			}
		}
		if err := s.plugins.Delete(ctx, id); err != nil {
			return fmt.Errorf("%w; kong resource removed, retry delete to finish platform cleanup", err)
		}
	} else if err := s.plugins.Delete(ctx, id); err != nil {
		return err
	}
	return recordChange(ctx, s.auditor, "plugin.delete", "plugin", prev.ID, prev.TenantID, prev, nil)
}

func (s *GatewayService) Snapshot(ctx context.Context, tenantID, env string) (model.Snapshot, error) {
	services, err := s.services.List(ctx, tenantID, env)
	if err != nil {
		return model.Snapshot{}, err
	}
	routes, err := s.routes.List(ctx, tenantID, env)
	if err != nil {
		return model.Snapshot{}, err
	}
	plugins, err := s.plugins.List(ctx, tenantID, env)
	if err != nil {
		return model.Snapshot{}, err
	}
	snap := model.Snapshot{
		Environment:   env,
		ResourceKinds: append([]string(nil), model.LegacySnapshotResourceKinds...),
		Services:      services,
		Routes:        routes,
		Plugins:       plugins,
	}
	if s.upstreams != nil {
		gatewayUpstreams, err := s.upstreams.ListUpstreams(ctx, tenantID, env)
		if err != nil {
			return model.Snapshot{}, err
		}
		gatewayTargets, err := s.upstreams.ListTargets(ctx, tenantID, env)
		if err != nil {
			return model.Snapshot{}, err
		}
		snap.GatewayUpstreams = gatewayUpstreams
		snap.GatewayTargets = gatewayTargets
		snap.ResourceKinds = append(snap.ResourceKinds, "gateway_upstreams", "gateway_targets")
	}
	if s.mcp == nil {
		if s.upstreams != nil {
			snap.ResourceKinds = snapshotKinds(true, false)
		}
		return snap, nil
	}
	upstreams, servers, tools, err := s.mcp.Snapshot(ctx, tenantID, env)
	if err != nil {
		return model.Snapshot{}, err
	}
	snap.ResourceKinds = append([]string(nil), model.SnapshotResourceKinds...)
	snap.MCPUpstreams = upstreams
	snap.MCPServers = servers
	snap.MCPTools = tools
	resources, prompts, bindings, err := s.mcp.SnapshotCatalog(ctx, tenantID, env)
	if err != nil {
		return model.Snapshot{}, err
	}
	snap.MCPResources = resources
	snap.MCPPrompts = prompts
	snap.MCPServerUpstreams = bindings
	return snap, nil
}

func snapshotKinds(upstreams, mcp bool) []string {
	kinds := append([]string(nil), model.LegacySnapshotResourceKinds...)
	if upstreams {
		kinds = append(kinds, "gateway_upstreams", "gateway_targets")
	}
	if mcp {
		kinds = append(kinds, "mcp_upstreams", "mcp_servers", "mcp_tools", "mcp_resources", "mcp_prompts", "mcp_server_upstreams")
	}
	return kinds
}

func (s *GatewayService) Replace(ctx context.Context, tenantID, env string, snap model.Snapshot) error {
	var preservedTools []model.MCPTool
	if s.mcp != nil && !model.SnapshotManagesMCP(snap) {
		_, _, tools, err := s.mcp.Snapshot(ctx, tenantID, env)
		if err != nil {
			return err
		}
		preservedTools = tools
	}
	upstreams := snap.GatewayUpstreams
	targets := snap.GatewayTargets
	if s.upstreams != nil && !model.SnapshotManagesGatewayUpstreams(snap) {
		currentUpstreams, err := s.upstreams.ListUpstreams(ctx, tenantID, env)
		if err != nil {
			return err
		}
		currentTargets, err := s.upstreams.ListTargets(ctx, tenantID, env)
		if err != nil {
			return err
		}
		upstreams = currentUpstreams
		targets = currentTargets
	}
	if err := s.catalog.Replace(ctx, tenantID, env, snap.Services, snap.Routes, snap.Plugins, upstreams, targets); err != nil {
		return err
	}
	if s.mcp == nil {
		return nil
	}
	if !model.SnapshotManagesMCP(snap) {
		return s.mcp.RestoreToolLinks(ctx, preservedTools)
	}
	return s.mcp.ReplaceEnvironment(ctx, tenantID, env, snap)
}

// RefreshKongIDs copies current platform Kong identifiers onto a revision snapshot.
func (s *GatewayService) RefreshKongIDs(ctx context.Context, snap model.Snapshot) (model.Snapshot, error) {
	for i := range snap.Services {
		current, err := s.services.GetByID(ctx, snap.Services[i].ID)
		if err != nil {
			return snap, err
		}
		snap.Services[i].KongID = current.KongID
	}
	for i := range snap.Routes {
		current, err := s.routes.GetByID(ctx, snap.Routes[i].ID)
		if err != nil {
			return snap, err
		}
		snap.Routes[i].KongID = current.KongID
	}
	for i := range snap.Plugins {
		current, err := s.plugins.GetByID(ctx, snap.Plugins[i].ID)
		if err != nil {
			return snap, err
		}
		snap.Plugins[i].KongID = current.KongID
	}
	if s.upstreams != nil && model.SnapshotManagesGatewayUpstreams(snap) {
		for i := range snap.GatewayUpstreams {
			current, err := s.upstreams.GetUpstream(ctx, snap.GatewayUpstreams[i].ID)
			if err != nil {
				return snap, err
			}
			snap.GatewayUpstreams[i].KongID = current.KongID
		}
		for i := range snap.GatewayTargets {
			current, err := s.upstreams.GetTarget(ctx, snap.GatewayTargets[i].ID)
			if err != nil {
				return snap, err
			}
			snap.GatewayTargets[i].KongID = current.KongID
		}
	}
	if s.mcp == nil || !model.SnapshotManagesMCP(snap) {
		return snap, nil
	}
	for i := range snap.MCPServers {
		current, err := s.mcp.store.GetServer(ctx, snap.MCPServers[i].ID)
		if err != nil {
			return snap, err
		}
		snap.MCPServers[i].KongServiceID = current.KongServiceID
		snap.MCPServers[i].KongRouteID = current.KongRouteID
		snap.MCPServers[i].KongAuthPluginID = current.KongAuthPluginID
		snap.MCPServers[i].KongRatePluginID = current.KongRatePluginID
		snap.MCPServers[i].KongTransformPluginID = current.KongTransformPluginID
		snap.MCPServers[i].KongLogPluginID = current.KongLogPluginID
	}
	return snap, nil
}

func (s *GatewayService) Reconcile(ctx context.Context, snap model.Snapshot) error {
	if s.upstreams != nil && model.SnapshotManagesGatewayUpstreams(snap) {
		if err := s.reconcileGatewayUpstreams(ctx, snap); err != nil {
			return err
		}
	}
	for i := range snap.Services {
		if err := s.pushService(ctx, &snap.Services[i]); err != nil {
			return err
		}
	}
	for i := range snap.Routes {
		if err := s.pushRoute(ctx, &snap.Routes[i]); err != nil {
			return err
		}
	}
	for i := range snap.Plugins {
		if err := s.pushPlugin(ctx, &snap.Plugins[i]); err != nil {
			return err
		}
	}
	if s.mcp == nil || !model.SnapshotManagesMCP(snap) {
		return nil
	}
	return s.mcp.Reconcile(ctx, snap)
}

func (s *GatewayService) DeleteExtras(ctx context.Context, previous, desired model.Snapshot) error {
	keepServices := idsOf(len(desired.Services), func(i int) string { return desired.Services[i].KongID })
	keepRoutes := idsOf(len(desired.Routes), func(i int) string { return desired.Routes[i].KongID })
	keepPlugins := idsOf(len(desired.Plugins), func(i int) string { return desired.Plugins[i].KongID })
	for _, plugin := range previous.Plugins {
		if plugin.KongID != "" && !keepPlugins[plugin.KongID] {
			if err := s.ensureKongPluginOwned(ctx, plugin.ID, plugin.TenantID, plugin.KongID); err != nil {
				return err
			}
			if err := s.kong.DeletePlugin(ctx, plugin.KongID); err != nil {
				return err
			}
		}
	}
	for _, route := range previous.Routes {
		if route.KongID != "" && !keepRoutes[route.KongID] {
			if err := s.ensureKongRouteOwned(ctx, route.ID, route.TenantID, route.KongID); err != nil {
				return err
			}
			if err := s.kong.DeleteRoute(ctx, route.KongID); err != nil {
				return err
			}
		}
	}
	for _, svc := range previous.Services {
		if svc.KongID != "" && !keepServices[svc.KongID] {
			if err := s.ensureKongServiceOwned(ctx, svc.ID, svc.TenantID, svc.KongID); err != nil {
				return err
			}
			if err := s.kong.DeleteService(ctx, svc.KongID); err != nil {
				return err
			}
		}
	}
	if s.upstreams != nil && model.SnapshotManagesGatewayUpstreams(desired) {
		if err := s.deleteGatewayUpstreamExtras(ctx, previous, desired); err != nil {
			return err
		}
	}
	if s.mcp == nil || !model.SnapshotManagesMCP(desired) {
		return nil
	}
	return s.mcp.DeleteExtras(ctx, previous, desired)
}

func (s *GatewayService) pushService(ctx context.Context, svc *model.Service) error {
	host, err := s.kongServiceHost(ctx, svc)
	if err != nil {
		return err
	}
	if svc.ConnectTimeout == 0 {
		svc.ConnectTimeout = defaultKongTimeoutMs
	}
	if svc.WriteTimeout == 0 {
		svc.WriteTimeout = defaultKongTimeoutMs
	}
	if svc.ReadTimeout == 0 {
		svc.ReadTimeout = defaultKongTimeoutMs
	}
	if svc.Retries == 0 {
		svc.Retries = defaultKongRetries
	}
	body := kong.Service{
		Name:           KongObjectName(svc.TenantID, svc.Environment, svc.Name),
		Protocol:       svc.Protocol,
		Host:           host,
		Port:           svc.Port,
		Path:           svc.Path,
		ConnectTimeout: svc.ConnectTimeout,
		WriteTimeout:   svc.WriteTimeout,
		ReadTimeout:    svc.ReadTimeout,
		Retries:        svc.Retries,
		Tags:           ownershipTags(svc.TenantID, svc.Environment, svc.ID, svc.UpdatedAt),
	}
	if svc.KongID == "" {
		created, err := s.kong.CreateService(ctx, body)
		if err != nil {
			return err
		}
		svc.KongID = created.ID
		if err := s.services.Update(ctx, svc); err != nil {
			if delErr := s.kong.DeleteService(ctx, created.ID); delErr != nil {
				return fmt.Errorf("save service kong id: %w; kong cleanup: %v", err, delErr)
			}
			svc.KongID = ""
			return err
		}
		return nil
	}
	if err := s.ensureKongServiceOwned(ctx, svc.ID, svc.TenantID, svc.KongID); err != nil {
		return err
	}
	if _, err := s.kong.UpdateService(ctx, svc.KongID, body); err != nil {
		if kong.NotFound(err) {
			svc.KongID = ""
			if saveErr := s.services.Update(ctx, svc); saveErr != nil {
				return saveErr
			}
			return s.pushService(ctx, svc)
		}
		return err
	}
	return nil
}

func (s *GatewayService) pushRoute(ctx context.Context, rt *model.Route) error {
	svc, err := s.services.GetByID(ctx, rt.ServiceID)
	if err != nil {
		return err
	}
	if svc.KongID == "" {
		return fmt.Errorf("%w: service is not synced to kong", ErrInvalid)
	}
	paths, err := decodeList(rt.Paths)
	if err != nil {
		return err
	}
	methods, err := decodeList(rt.Methods)
	if err != nil {
		return err
	}
	body := kong.Route{
		Name:      KongObjectName(rt.TenantID, rt.Environment, rt.Name),
		Paths:     paths,
		Methods:   methods,
		StripPath: boolPtr(rt.StripPath),
		Service:   &kong.Ref{ID: svc.KongID},
		Tags:      ownershipTags(rt.TenantID, rt.Environment, rt.ID, rt.UpdatedAt),
	}
	if rt.KongID == "" {
		created, err := s.kong.CreateRoute(ctx, svc.KongID, body)
		if err != nil {
			return err
		}
		rt.KongID = created.ID
		if err := s.routes.Update(ctx, rt); err != nil {
			if delErr := s.kong.DeleteRoute(ctx, created.ID); delErr != nil {
				return fmt.Errorf("save route kong id: %w; kong cleanup: %v", err, delErr)
			}
			rt.KongID = ""
			return err
		}
		return nil
	}
	if err := s.ensureKongRouteOwned(ctx, rt.ID, rt.TenantID, rt.KongID); err != nil {
		return err
	}
	if _, err := s.kong.UpdateRoute(ctx, rt.KongID, body); err != nil {
		if kong.NotFound(err) {
			rt.KongID = ""
			if saveErr := s.routes.Update(ctx, rt); saveErr != nil {
				return saveErr
			}
			return s.pushRoute(ctx, rt)
		}
		return err
	}
	return nil
}

func (s *GatewayService) pushPlugin(ctx context.Context, p *model.Plugin) error {
	cfg, err := parseConfig(p.Config)
	if err != nil {
		return err
	}
	body := kong.Plugin{
		Name:    p.PluginName,
		Config:  cfg,
		Enabled: boolPtr(p.Enabled),
		Tags:    ownershipTags(p.TenantID, p.Environment, p.ID, p.UpdatedAt),
	}
	if p.ServiceID != "" {
		svc, err := s.services.GetByID(ctx, p.ServiceID)
		if err != nil {
			return err
		}
		if svc.KongID == "" {
			return fmt.Errorf("%w: service is not synced to kong", ErrInvalid)
		}
		body.Service = &kong.Ref{ID: svc.KongID}
	}
	if p.RouteID != "" {
		rt, err := s.routes.GetByID(ctx, p.RouteID)
		if err != nil {
			return err
		}
		if rt.KongID == "" {
			return fmt.Errorf("%w: route is not synced to kong", ErrInvalid)
		}
		body.Route = &kong.Ref{ID: rt.KongID}
	}
	if p.ConsumerID != "" {
		if s.apps == nil {
			return fmt.Errorf("%w: consumer apps are required", ErrInvalid)
		}
		consumerID, err := s.apps.ResolvePluginConsumer(ctx, p.ConsumerID, p.TenantID)
		if err != nil {
			return err
		}
		body.Consumer = &kong.Ref{ID: consumerID}
	}
	if p.KongID == "" {
		created, err := s.kong.CreatePlugin(ctx, body)
		if err != nil {
			return err
		}
		p.KongID = created.ID
		if err := s.plugins.Update(ctx, p); err != nil {
			if delErr := s.kong.DeletePlugin(ctx, created.ID); delErr != nil {
				return fmt.Errorf("save plugin kong id: %w; kong cleanup: %v", err, delErr)
			}
			p.KongID = ""
			return err
		}
		return nil
	}
	if err := s.ensureKongPluginOwned(ctx, p.ID, p.TenantID, p.KongID); err != nil {
		return err
	}
	if _, err := s.kong.UpdatePlugin(ctx, p.KongID, body); err != nil {
		if kong.NotFound(err) {
			p.KongID = ""
			if saveErr := s.plugins.Update(ctx, p); saveErr != nil {
				return saveErr
			}
			return s.pushPlugin(ctx, p)
		}
		return err
	}
	return nil
}

func (s *GatewayService) deleteServiceFromKong(ctx context.Context, svc *model.Service, routes []model.Route, plugins []model.Plugin) error {
	if svc.KongID != "" {
		if err := s.ensureKongServiceOwned(ctx, svc.ID, svc.TenantID, svc.KongID); err != nil {
			return err
		}
		return s.kong.DeleteService(ctx, svc.KongID)
	}
	for _, plugin := range plugins {
		if plugin.KongID == "" {
			continue
		}
		if err := s.ensureKongPluginOwned(ctx, plugin.ID, plugin.TenantID, plugin.KongID); err != nil {
			return err
		}
		if err := s.kong.DeletePlugin(ctx, plugin.KongID); err != nil {
			return err
		}
	}
	for _, route := range routes {
		if route.KongID == "" {
			continue
		}
		if err := s.ensureKongRouteOwned(ctx, route.ID, route.TenantID, route.KongID); err != nil {
			return err
		}
		if err := s.kong.DeleteRoute(ctx, route.KongID); err != nil {
			return err
		}
	}
	return nil
}

func (s *GatewayService) deleteRouteFromKong(ctx context.Context, rt *model.Route, plugins []model.Plugin) error {
	if rt.KongID != "" {
		if err := s.ensureKongRouteOwned(ctx, rt.ID, rt.TenantID, rt.KongID); err != nil {
			return err
		}
		return s.kong.DeleteRoute(ctx, rt.KongID)
	}
	for _, plugin := range plugins {
		if plugin.KongID == "" {
			continue
		}
		if err := s.ensureKongPluginOwned(ctx, plugin.ID, plugin.TenantID, plugin.KongID); err != nil {
			return err
		}
		if err := s.kong.DeletePlugin(ctx, plugin.KongID); err != nil {
			return err
		}
	}
	return nil
}

const (
	statusDeleting    = "deleting"
	statusKongDeleted = "kong_deleted"
)

func (s *GatewayService) markServiceTreeDeleting(ctx context.Context, svc *model.Service, routes []model.Route, plugins []model.Plugin) error {
	if svc.Status != statusDeleting {
		marked := *svc
		marked.Status = statusDeleting
		if err := s.services.Update(ctx, &marked); err != nil {
			return err
		}
	}
	for i := range routes {
		if routes[i].Status == statusDeleting {
			continue
		}
		marked := routes[i]
		marked.Status = statusDeleting
		if err := s.routes.Update(ctx, &marked); err != nil {
			return err
		}
	}
	for i := range plugins {
		if plugins[i].Status == statusDeleting {
			continue
		}
		marked := plugins[i]
		marked.Status = statusDeleting
		if err := s.plugins.Update(ctx, &marked); err != nil {
			return err
		}
	}
	return nil
}

func (s *GatewayService) markRouteDeleting(ctx context.Context, rt *model.Route, plugins []model.Plugin) error {
	if rt.Status != statusDeleting {
		marked := *rt
		marked.Status = statusDeleting
		if err := s.routes.Update(ctx, &marked); err != nil {
			return err
		}
	}
	for i := range plugins {
		if plugins[i].Status == statusDeleting {
			continue
		}
		marked := plugins[i]
		marked.Status = statusDeleting
		if err := s.plugins.Update(ctx, &marked); err != nil {
			return err
		}
	}
	return nil
}

func (s *GatewayService) markServiceTreeStatus(ctx context.Context, svc *model.Service, routes []model.Route, plugins []model.Plugin, status string) error {
	marked := *svc
	marked.Status = status
	if err := s.services.Update(ctx, &marked); err != nil {
		return err
	}
	for i := range routes {
		item := routes[i]
		item.Status = status
		if err := s.routes.Update(ctx, &item); err != nil {
			return err
		}
	}
	for i := range plugins {
		item := plugins[i]
		item.Status = status
		if err := s.plugins.Update(ctx, &item); err != nil {
			return err
		}
	}
	return nil
}

func (s *GatewayService) markRouteStatus(ctx context.Context, rt *model.Route, plugins []model.Plugin, status string) error {
	marked := *rt
	marked.Status = status
	if err := s.routes.Update(ctx, &marked); err != nil {
		return err
	}
	for i := range plugins {
		item := plugins[i]
		item.Status = status
		if err := s.plugins.Update(ctx, &item); err != nil {
			return err
		}
	}
	return nil
}

func (s *GatewayService) restoreServiceTreeStatus(ctx context.Context, svc *model.Service, routes []model.Route, plugins []model.Plugin) error {
	if err := s.services.Update(ctx, svc); err != nil {
		return err
	}
	for i := range routes {
		if err := s.routes.Update(ctx, &routes[i]); err != nil {
			return err
		}
	}
	for i := range plugins {
		if err := s.plugins.Update(ctx, &plugins[i]); err != nil {
			return err
		}
	}
	return nil
}

func (s *GatewayService) restoreRouteStatus(ctx context.Context, rt *model.Route, plugins []model.Plugin) error {
	if err := s.routes.Update(ctx, rt); err != nil {
		return err
	}
	for i := range plugins {
		if err := s.plugins.Update(ctx, &plugins[i]); err != nil {
			return err
		}
	}
	return nil
}

func (s *GatewayService) preparePlugin(ctx context.Context, p *model.Plugin) error {
	p.Name = strings.TrimSpace(p.Name)
	p.PluginName = strings.TrimSpace(p.PluginName)
	if p.Name == "" || p.PluginName == "" {
		return fmt.Errorf("%w: name and plugin_name are required", ErrInvalid)
	}
	p.ConsumerID = strings.TrimSpace(p.ConsumerID)
	scope := pluginScope(p)
	if scope == "" {
		return fmt.Errorf("%w: plugin must target a service, route, consumer, or global scope", ErrInvalid)
	}
	if _, err := parseConfig(p.Config); err != nil {
		return err
	}
	if p.Config == "" {
		p.Config = "{}"
	}
	if p.Source == "" {
		p.Source = "user"
	}
	if p.Status == "" {
		p.Status = "active"
	}
	if scope == pluginScopeGlobal {
		if ActorFrom(ctx).Role != "platform_admin" {
			return ErrForbidden
		}
		if p.TenantID == "" {
			return fmt.Errorf("%w: tenant_id is required", ErrInvalid)
		}
		normalized, err := NormalizeEnv(p.Environment)
		if err != nil {
			return err
		}
		p.Environment = normalized
		p.ServiceID = ""
		p.RouteID = ""
		p.ConsumerID = ""
		return nil
	}
	if p.ConsumerID != "" {
		if s.apps == nil {
			return fmt.Errorf("%w: consumer apps are required", ErrInvalid)
		}
		appTenant, err := s.apps.PluginConsumerTenant(ctx, p.ConsumerID)
		if err != nil {
			return err
		}
		if p.TenantID == "" {
			p.TenantID = appTenant
		}
		if appTenant != p.TenantID {
			return ErrForbidden
		}
	}
	var env string
	if p.ServiceID != "" {
		svc, err := s.services.GetByID(ctx, p.ServiceID)
		if err != nil {
			return err
		}
		if p.TenantID == "" {
			p.TenantID = svc.TenantID
		}
		if svc.TenantID != p.TenantID {
			return ErrForbidden
		}
		env = svc.Environment
	}
	if p.RouteID != "" {
		rt, err := s.routes.GetByID(ctx, p.RouteID)
		if err != nil {
			return err
		}
		if p.TenantID == "" {
			p.TenantID = rt.TenantID
		}
		if rt.TenantID != p.TenantID {
			return ErrForbidden
		}
		if env != "" && env != rt.Environment {
			return fmt.Errorf("%w: service and route environments differ", ErrInvalid)
		}
		env = rt.Environment
		if p.ServiceID == "" {
			p.ServiceID = rt.ServiceID
		}
	}
	if env == "" && p.ConsumerID != "" {
		normalized, err := NormalizeEnv(p.Environment)
		if err != nil {
			return err
		}
		p.Environment = normalized
		return nil
	}
	if p.Environment == "" {
		p.Environment = env
	}
	normalized, err := NormalizeEnv(p.Environment)
	if err != nil {
		return err
	}
	if env != "" && normalized != env {
		return fmt.Errorf("%w: plugin environment must match its target", ErrInvalid)
	}
	p.Environment = normalized
	return nil
}

func pluginScope(p *model.Plugin) string {
	if p == nil {
		return ""
	}
	if strings.TrimSpace(p.ConsumerID) != "" {
		return pluginScopeConsumer
	}
	if strings.TrimSpace(p.RouteID) != "" {
		return pluginScopeRoute
	}
	if strings.TrimSpace(p.ServiceID) != "" {
		return pluginScopeService
	}
	if strings.TrimSpace(p.ServiceID) == "" && strings.TrimSpace(p.RouteID) == "" && strings.TrimSpace(p.ConsumerID) == "" {
		return pluginScopeGlobal
	}
	return ""
}

const (
	pluginScopeGlobal   = "global"
	pluginScopeService  = "service"
	pluginScopeRoute    = "route"
	pluginScopeConsumer = "consumer"
)

func prepareService(svc *model.Service) error {
	svc.Name = strings.TrimSpace(svc.Name)
	svc.Host = strings.TrimSpace(svc.Host)
	if svc.Name == "" || svc.Host == "" || svc.TenantID == "" {
		return fmt.Errorf("%w: name, host, and tenant_id are required", ErrInvalid)
	}
	env, err := NormalizeEnv(svc.Environment)
	if err != nil {
		return err
	}
	svc.Environment = env
	if svc.Protocol == "" {
		svc.Protocol = "http"
	}
	if svc.Protocol != "http" && svc.Protocol != "https" {
		return fmt.Errorf("%w: protocol must be http or https", ErrInvalid)
	}
	if svc.Port == 0 {
		svc.Port = 80
	}
	if svc.Port < 1 || svc.Port > 65535 {
		return fmt.Errorf("%w: invalid port", ErrInvalid)
	}
	if svc.Path == "" {
		svc.Path = "/"
	}
	if svc.Status == "" {
		svc.Status = "active"
	}
	if err := prepareFailoverTimeouts(&svc.ConnectTimeout, &svc.WriteTimeout, &svc.ReadTimeout, &svc.Retries); err != nil {
		return err
	}
	return nil
}

func prepareRoute(rt *model.Route, paths, methods []string) error {
	rt.Name = strings.TrimSpace(rt.Name)
	if rt.Name == "" || rt.TenantID == "" || rt.ServiceID == "" {
		return fmt.Errorf("%w: name, tenant_id, and service_id are required", ErrInvalid)
	}
	if len(paths) == 0 {
		return fmt.Errorf("%w: at least one path is required", ErrInvalid)
	}
	env, err := NormalizeEnv(rt.Environment)
	if err != nil {
		return err
	}
	rt.Environment = env
	encodedPaths, err := encodeList(paths)
	if err != nil {
		return err
	}
	encodedMethods, err := encodeList(methods)
	if err != nil {
		return err
	}
	rt.Paths = encodedPaths
	rt.Methods = encodedMethods
	if rt.Status == "" {
		rt.Status = "active"
	}
	return nil
}

func mergeService(prev, incoming *model.Service) *model.Service {
	next := *prev
	if incoming.Name != "" {
		next.Name = incoming.Name
	}
	if incoming.Protocol != "" {
		next.Protocol = incoming.Protocol
	}
	if incoming.Host != "" {
		next.Host = incoming.Host
	}
	if incoming.Port != 0 {
		next.Port = incoming.Port
	}
	if incoming.Path != "" {
		next.Path = incoming.Path
	}
	if incoming.Status != "" {
		next.Status = incoming.Status
	}
	if incoming.Environment != "" {
		next.Environment = incoming.Environment
	}
	if incoming.ConnectTimeout != 0 {
		next.ConnectTimeout = incoming.ConnectTimeout
	}
	if incoming.WriteTimeout != 0 {
		next.WriteTimeout = incoming.WriteTimeout
	}
	if incoming.ReadTimeout != 0 {
		next.ReadTimeout = incoming.ReadTimeout
	}
	if incoming.Retries != 0 {
		next.Retries = incoming.Retries
	}
	return &next
}

func mergeRoute(prev, incoming *model.Route) *model.Route {
	next := *prev
	if incoming.ServiceID != "" {
		next.ServiceID = incoming.ServiceID
	}
	if incoming.Name != "" {
		next.Name = incoming.Name
	}
	if incoming.Paths != "" {
		next.Paths = incoming.Paths
	}
	if incoming.Methods != "" {
		next.Methods = incoming.Methods
	}
	if incoming.Status != "" {
		next.Status = incoming.Status
	}
	if incoming.Environment != "" {
		next.Environment = incoming.Environment
	}
	return &next
}

func mergePlugin(prev, incoming *model.Plugin) *model.Plugin {
	next := *prev
	if incoming.Name != "" {
		next.Name = incoming.Name
	}
	if incoming.PluginName != "" {
		next.PluginName = incoming.PluginName
	}
	if incoming.ServiceID != "" {
		next.ServiceID = incoming.ServiceID
	}
	if incoming.RouteID != "" {
		next.RouteID = incoming.RouteID
	}
	if incoming.ConsumerID != "" {
		next.ConsumerID = incoming.ConsumerID
	}
	if incoming.Config != "" {
		next.Config = incoming.Config
	}
	if incoming.Source != "" {
		next.Source = incoming.Source
	}
	if incoming.Environment != "" {
		next.Environment = incoming.Environment
	}
	if incoming.Status != "" {
		next.Status = incoming.Status
	}
	return &next
}

func optionalEnv(env string) (string, error) {
	if env == "" {
		return "", nil
	}
	return NormalizeEnv(env)
}

func (s *GatewayService) EnsureTenantPlugins(ctx context.Context, tenantID, typ string) error {
	pluginName, err := pluginNameForCredential(typ)
	if err != nil {
		return err
	}
	services, err := s.services.List(ctx, tenantID, "")
	if err != nil {
		return err
	}
	for _, svc := range services {
		if err := s.EnsureSystemPlugin(ctx, tenantID, svc.ID, pluginName); err != nil {
			return err
		}
	}
	return nil
}

func (s *GatewayService) EnsureSystemPlugin(ctx context.Context, tenantID, serviceID, pluginName string) error {
	existing, err := s.plugins.ListByService(ctx, serviceID)
	if err != nil {
		return err
	}
	for _, plugin := range existing {
		if plugin.PluginName == pluginName && plugin.Status != "deleted" {
			return nil
		}
	}
	svc, err := s.services.GetByID(ctx, serviceID)
	if err != nil {
		return err
	}
	forceLive := LiveSync(svc.Environment) || svc.KongID != ""
	return s.createPlugin(ctx, &model.Plugin{
		TenantID:   tenantID,
		Name:       pluginName,
		PluginName: pluginName,
		ServiceID:  serviceID,
		Config:     "{}",
		Enabled:    true,
		Source:     "system",
		Status:     "active",
	}, forceLive)
}

func (s *GatewayService) attachExistingAuth(ctx context.Context, svc *model.Service) error {
	if s.lookup == nil {
		return nil
	}
	types, err := s.lookup.ActiveTypes(ctx, svc.TenantID)
	if err != nil {
		return err
	}
	for typ := range types {
		pluginName, err := pluginNameForCredential(typ)
		if err != nil {
			return err
		}
		if err := s.EnsureSystemPlugin(ctx, svc.TenantID, svc.ID, pluginName); err != nil {
			return err
		}
	}
	return nil
}

const (
	systemACLPluginName  = "acl"
	systemACLPluginLabel = "subscription-acl"
)

func aclPluginConfig(groups []string) (string, error) {
	if groups == nil {
		groups = []string{}
	}
	raw, err := json.Marshal(map[string]any{
		"allow":              groups,
		"hide_groups_header": true,
	})
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// SyncRouteACL writes the Kong OSS ACL plugin for a route. An empty group list
// removes the system ACL plugin so key-auth stays tenant-wide on that route.
func (s *GatewayService) SyncRouteACL(ctx context.Context, tenantID, routeID string, groups []string) error {
	rt, err := s.routes.GetByID(ctx, routeID)
	if err != nil {
		return err
	}
	if rt.TenantID != tenantID {
		return ErrForbidden
	}
	existing, err := s.plugins.ListByRoute(ctx, routeID)
	if err != nil {
		return err
	}
	var current *model.Plugin
	for i := range existing {
		if existing[i].PluginName == systemACLPluginName && existing[i].Source == "system" && existing[i].Status != "deleted" {
			current = &existing[i]
			break
		}
	}
	forceLive := LiveSync(rt.Environment) || rt.KongID != ""
	if len(groups) == 0 {
		if current == nil {
			return nil
		}
		if forceLive && current.KongID != "" {
			if err := s.kong.DeletePlugin(ctx, current.KongID); err != nil && !kong.NotFound(err) {
				return err
			}
		}
		return s.plugins.Delete(ctx, current.ID)
	}
	cfg, err := aclPluginConfig(groups)
	if err != nil {
		return err
	}
	if current == nil {
		return s.createPlugin(ctx, &model.Plugin{
			TenantID:    tenantID,
			Name:        systemACLPluginLabel,
			PluginName:  systemACLPluginName,
			RouteID:     routeID,
			Config:      cfg,
			Enabled:     true,
			Source:      "system",
			Environment: rt.Environment,
			Status:      "active",
		}, forceLive)
	}
	if current.Config == cfg && current.Enabled {
		if forceLive && current.KongID == "" && rt.KongID != "" {
			return s.pushPlugin(ctx, current)
		}
		return nil
	}
	prev := *current
	current.Config = cfg
	current.Enabled = true
	if err := s.plugins.Update(ctx, current); err != nil {
		return err
	}
	if forceLive {
		if err := s.pushPlugin(ctx, current); err != nil {
			return rolledBack(err, s.plugins.Update(ctx, &prev))
		}
	}
	return nil
}

func pluginNameForCredential(typ string) (string, error) {
	switch typ {
	case "api_key", "key-auth":
		return "key-auth", nil
	case "jwt":
		return "jwt", nil
	default:
		return "", fmt.Errorf("%w: unsupported credential type %s", ErrInvalid, typ)
	}
}

func idsOf(n int, id func(int) string) map[string]bool {
	out := make(map[string]bool, n)
	for i := 0; i < n; i++ {
		if value := id(i); value != "" {
			out[value] = true
		}
	}
	return out
}
