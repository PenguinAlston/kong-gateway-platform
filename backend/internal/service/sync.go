package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type syncRouteOp struct {
	serviceName string
	route       model.Route
	paths       []string
	methods     []string
}

type syncPluginOp struct {
	serviceName string
	routeName   string
	plugin      model.Plugin
}

type syncPlan struct {
	view           model.PreviewDiff
	createServices []model.Service
	updateServices []model.Service
	createRoutes   []syncRouteOp
	updateRoutes   []syncRouteOp
	createPlugins  []syncPluginOp
	updatePlugins  []syncPluginOp
}

func (s *GatewayService) PreviewSync(ctx context.Context, tenantID, from, to string, overrides []model.UpstreamOverride) (model.PreviewDiff, error) {
	plan, err := s.planSync(ctx, tenantID, from, to, overrides)
	if err != nil {
		return model.PreviewDiff{}, err
	}
	return plan.view, nil
}

func (s *GatewayService) SyncEnvironment(ctx context.Context, tenantID, from, to string, overrides []model.UpstreamOverride) (model.PreviewDiff, error) {
	if tenantID == "" {
		return model.PreviewDiff{}, fmt.Errorf("%w: tenant_id is required", ErrInvalid)
	}
	plan, err := s.planSync(ctx, tenantID, from, to, overrides)
	if err != nil {
		return model.PreviewDiff{}, err
	}
	target, err := s.Snapshot(ctx, tenantID, to)
	if err != nil {
		return model.PreviewDiff{}, err
	}
	serviceIDs := map[string]string{}
	for _, svc := range target.Services {
		serviceIDs[svc.Name] = svc.ID
	}
	routeIDs := map[string]string{}
	for _, rt := range target.Routes {
		routeIDs[rt.Name] = rt.ID
	}
	for _, svc := range plan.createServices {
		created := svc
		created.ID = ""
		created.KongID = ""
		if err := s.CreateService(ctx, &created); err != nil {
			return model.PreviewDiff{}, err
		}
		serviceIDs[created.Name] = created.ID
	}
	for i := range plan.updateServices {
		incoming := plan.updateServices[i]
		if err := s.UpdateService(ctx, &incoming, tenantID); err != nil {
			return model.PreviewDiff{}, err
		}
	}
	for _, op := range plan.createRoutes {
		serviceID := serviceIDs[op.serviceName]
		if serviceID == "" {
			return model.PreviewDiff{}, fmt.Errorf("%w: target service %s is missing", ErrInvalid, op.serviceName)
		}
		created := &model.Route{
			TenantID: tenantID, ServiceID: serviceID, Name: op.route.Name,
			Environment: to, StripPath: op.route.StripPath, Status: "active",
		}
		if err := s.CreateRoute(ctx, created, op.paths, op.methods); err != nil {
			return model.PreviewDiff{}, err
		}
		routeIDs[created.Name] = created.ID
	}
	for _, op := range plan.updateRoutes {
		serviceID := serviceIDs[op.serviceName]
		if serviceID == "" {
			return model.PreviewDiff{}, fmt.Errorf("%w: target service %s is missing", ErrInvalid, op.serviceName)
		}
		paths, err := encodeList(op.paths)
		if err != nil {
			return model.PreviewDiff{}, err
		}
		methods, err := encodeList(op.methods)
		if err != nil {
			return model.PreviewDiff{}, err
		}
		incoming := &model.Route{
			ID: op.route.ID, ServiceID: serviceID, Name: op.route.Name,
			Paths: paths, Methods: methods, Environment: to, Status: op.route.Status,
		}
		strip := op.route.StripPath
		if err := s.UpdateRoute(ctx, incoming, tenantID, &strip); err != nil {
			return model.PreviewDiff{}, err
		}
	}
	for _, op := range plan.createPlugins {
		plugin := op.plugin
		plugin.ID = ""
		plugin.KongID = ""
		plugin.TenantID = tenantID
		plugin.Environment = to
		plugin.ServiceID = serviceIDs[op.serviceName]
		plugin.RouteID = ""
		if op.routeName != "" {
			plugin.RouteID = routeIDs[op.routeName]
		}
		if err := s.upsertPlugin(ctx, &plugin, tenantID); err != nil {
			return model.PreviewDiff{}, err
		}
	}
	for _, op := range plan.updatePlugins {
		plugin := op.plugin
		plugin.TenantID = tenantID
		plugin.Environment = to
		if plugin.ServiceID == "" {
			plugin.ServiceID = serviceIDs[op.serviceName]
		}
		if op.routeName != "" && plugin.RouteID == "" {
			plugin.RouteID = routeIDs[op.routeName]
		}
		enabled := plugin.Enabled
		if err := s.UpdatePlugin(ctx, &plugin, tenantID, &enabled); err != nil {
			return model.PreviewDiff{}, err
		}
	}
	if err := recordChange(ctx, s.auditor, "environment.sync", "environment", to, tenantID, map[string]string{"from": from}, plan.view); err != nil {
		return model.PreviewDiff{}, err
	}
	return plan.view, nil
}

func (s *GatewayService) planSync(ctx context.Context, tenantID, from, to string, overrides []model.UpstreamOverride) (syncPlan, error) {
	if tenantID == "" {
		return syncPlan{}, fmt.Errorf("%w: tenant_id is required", ErrInvalid)
	}
	var err error
	from, err = NormalizeEnv(from)
	if err != nil {
		return syncPlan{}, err
	}
	to, err = NormalizeEnv(to)
	if err != nil {
		return syncPlan{}, err
	}
	if from == to {
		return syncPlan{}, fmt.Errorf("%w: source and target environments must differ", ErrInvalid)
	}
	source, err := s.Snapshot(ctx, tenantID, from)
	if err != nil {
		return syncPlan{}, err
	}
	target, err := s.Snapshot(ctx, tenantID, to)
	if err != nil {
		return syncPlan{}, err
	}
	return buildSyncPlan(tenantID, to, source, target, overrides)
}

func (s *GatewayService) upsertPlugin(ctx context.Context, plugin *model.Plugin, callerTenant string) error {
	var existing []model.Plugin
	var err error
	if plugin.RouteID != "" {
		existing, err = s.plugins.ListByRoute(ctx, plugin.RouteID)
	} else {
		existing, err = s.plugins.ListByService(ctx, plugin.ServiceID)
	}
	if err != nil {
		return err
	}
	for i := range existing {
		if existing[i].PluginName != plugin.PluginName || existing[i].RouteID != plugin.RouteID {
			continue
		}
		plugin.ID = existing[i].ID
		plugin.KongID = existing[i].KongID
		enabled := plugin.Enabled
		return s.UpdatePlugin(ctx, plugin, callerTenant, &enabled)
	}
	return s.CreatePlugin(ctx, plugin)
}

func (s *GatewayService) ServiceImpact(ctx context.Context, id, callerTenant string) (model.DeleteImpact, error) {
	svc, err := s.services.GetByID(ctx, id)
	if err != nil {
		return model.DeleteImpact{}, err
	}
	if err := authorizeRead(ctx, svc.TenantID, callerTenant); err != nil {
		return model.DeleteImpact{}, err
	}
	routes, err := s.routes.ListByService(ctx, id)
	if err != nil {
		return model.DeleteImpact{}, err
	}
	plugins, err := s.plugins.ListByService(ctx, id)
	if err != nil {
		return model.DeleteImpact{}, err
	}
	return model.DeleteImpact{
		ServiceID: svc.ID, ServiceName: svc.Name, RouteCount: len(routes), PluginCount: len(plugins),
	}, nil
}

func (s *GatewayService) GetService(ctx context.Context, id, callerTenant string) (*model.Service, error) {
	svc, err := s.services.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := authorizeRead(ctx, svc.TenantID, callerTenant); err != nil {
		return nil, err
	}
	return svc, nil
}

func buildSyncPlan(tenantID, to string, source, target model.Snapshot, overrides []model.UpstreamOverride) (syncPlan, error) {
	plan := syncPlan{view: emptyPreview()}
	sourceServices := map[string]model.Service{}
	for _, svc := range source.Services {
		sourceServices[svc.ID] = svc
	}
	targetServices := map[string]model.Service{}
	for _, svc := range target.Services {
		targetServices[svc.Name] = svc
	}
	seenServices := map[string]bool{}
	for _, src := range source.Services {
		seenServices[src.Name] = true
		dst, exists := targetServices[src.Name]
		var dstPtr *model.Service
		if exists {
			dstPtr = &dst
		}
		host, port, mode := resolveUpstream(src, dstPtr, overrides)
		desired := src
		desired.TenantID = tenantID
		desired.Environment = to
		desired.Host = host
		desired.Port = port
		desired.KongID = ""
		if exists {
			desired.ID = dst.ID
			desired.KongID = dst.KongID
			fields := serviceFields(&dst, &desired)
			action := "skipped"
			if len(fields) > 0 {
				action = "updated"
				plan.updateServices = append(plan.updateServices, desired)
			}
			bucket(&plan.view, model.ResourceChange{Kind: "service", Name: src.Name, Action: action, Fields: fields})
		} else {
			desired.ID = ""
			plan.createServices = append(plan.createServices, desired)
			bucket(&plan.view, model.ResourceChange{Kind: "service", Name: src.Name, Action: "added", Fields: serviceFields(nil, &desired)})
		}
		noteUpstream(&plan, src, host, port, mode)
	}
	for _, dst := range target.Services {
		if seenServices[dst.Name] {
			continue
		}
		bucket(&plan.view, model.ResourceChange{Kind: "service", Name: dst.Name, Action: "skipped", Reason: "only in target; left unchanged"})
	}

	targetRoutes := map[string]model.Route{}
	for _, rt := range target.Routes {
		targetRoutes[rt.Name] = rt
	}
	seenRoutes := map[string]bool{}
	for _, src := range source.Routes {
		seenRoutes[src.Name] = true
		parent, ok := sourceServices[src.ServiceID]
		if !ok {
			bucket(&plan.view, model.ResourceChange{Kind: "route", Name: src.Name, Action: "skipped", Reason: "source service missing"})
			continue
		}
		paths, err := decodeList(src.Paths)
		if err != nil {
			return syncPlan{}, err
		}
		methods, err := decodeList(src.Methods)
		if err != nil {
			return syncPlan{}, err
		}
		dst, exists := targetRoutes[src.Name]
		desired := src
		desired.TenantID = tenantID
		desired.Environment = to
		desired.KongID = ""
		var prev *model.Route
		var prevService string
		if exists {
			prev = &dst
			if owner, ok := targetServicesByID(target)[dst.ServiceID]; ok {
				prevService = owner.Name
			}
			desired.ID = dst.ID
			desired.KongID = dst.KongID
		}
		fields, err := routeFields(prev, &desired, prevService, parent.Name)
		if err != nil {
			return syncPlan{}, err
		}
		op := syncRouteOp{serviceName: parent.Name, route: desired, paths: paths, methods: methods}
		if !exists {
			desired.ID = ""
			op.route = desired
			plan.createRoutes = append(plan.createRoutes, op)
			bucket(&plan.view, model.ResourceChange{Kind: "route", Name: src.Name, Action: "added", Fields: fields})
			continue
		}
		action := "skipped"
		if len(fields) > 0 || prevService != parent.Name {
			action = "updated"
			if len(fields) == 0 {
				fields = fieldsOf(fieldPair{"service", prevService, parent.Name})
			}
			plan.updateRoutes = append(plan.updateRoutes, op)
		}
		bucket(&plan.view, model.ResourceChange{Kind: "route", Name: src.Name, Action: action, Fields: fields})
	}
	for _, dst := range target.Routes {
		if seenRoutes[dst.Name] {
			continue
		}
		bucket(&plan.view, model.ResourceChange{Kind: "route", Name: dst.Name, Action: "skipped", Reason: "only in target; left unchanged"})
	}

	sourceRouteNames := routeNames(source)
	targetRouteNames := routeNames(target)
	sourceServiceNames := serviceNames(source)
	targetPlugins := map[string]model.Plugin{}
	for _, plugin := range target.Plugins {
		targetPlugins[pluginIdentity(plugin, serviceNames(target), targetRouteNames)] = plugin
	}
	seenPlugins := map[string]bool{}
	for _, src := range source.Plugins {
		serviceName := sourceServiceNames[src.ServiceID]
		routeName := ""
		if src.RouteID != "" {
			routeName = sourceRouteNames[src.RouteID]
		}
		key := pluginIdentity(src, sourceServiceNames, sourceRouteNames)
		seenPlugins[key] = true
		if serviceName == "" {
			bucket(&plan.view, model.ResourceChange{Kind: "plugin", Name: src.PluginName, Action: "skipped", Reason: "source service missing"})
			continue
		}
		dst, exists := targetPlugins[key]
		desired := src
		desired.TenantID = tenantID
		desired.Environment = to
		desired.KongID = ""
		var prev *model.Plugin
		if exists {
			prev = &dst
			desired.ID = dst.ID
			desired.KongID = dst.KongID
			desired.ServiceID = dst.ServiceID
			desired.RouteID = dst.RouteID
		} else {
			desired.ID = ""
			desired.ServiceID = ""
			desired.RouteID = ""
		}
		fields := pluginFields(prev, &desired)
		op := syncPluginOp{serviceName: serviceName, routeName: routeName, plugin: desired}
		label := src.PluginName + " @ " + serviceName
		if routeName != "" {
			label += "/" + routeName
		}
		if !exists {
			plan.createPlugins = append(plan.createPlugins, op)
			bucket(&plan.view, model.ResourceChange{Kind: "plugin", Name: label, Action: "added", Fields: fields})
			continue
		}
		action := "skipped"
		if len(fields) > 0 {
			action = "updated"
			plan.updatePlugins = append(plan.updatePlugins, op)
		}
		bucket(&plan.view, model.ResourceChange{Kind: "plugin", Name: label, Action: action, Fields: fields})
	}
	for _, dst := range target.Plugins {
		key := pluginIdentity(dst, serviceNames(target), targetRouteNames)
		if seenPlugins[key] {
			continue
		}
		bucket(&plan.view, model.ResourceChange{
			Kind: "plugin", Name: dst.PluginName, Action: "skipped", Reason: "only in target; left unchanged",
		})
	}
	return plan, nil
}

func targetServicesByID(snap model.Snapshot) map[string]model.Service {
	out := make(map[string]model.Service, len(snap.Services))
	for _, svc := range snap.Services {
		out[svc.ID] = svc
	}
	return out
}

func resolveUpstream(src model.Service, dst *model.Service, overrides []model.UpstreamOverride) (host string, port int, mode string) {
	if dst == nil {
		host, port, mode = src.Host, src.Port, "copied"
	} else {
		host, port, mode = dst.Host, dst.Port, "kept"
	}
	var chosen *model.UpstreamOverride
	for i := range overrides {
		if overrides[i].Service == src.Name {
			chosen = &overrides[i]
			break
		}
	}
	if chosen == nil {
		return host, port, mode
	}
	if strings.TrimSpace(chosen.Host) != "" {
		host = strings.TrimSpace(chosen.Host)
		mode = "overridden"
	}
	if chosen.Port > 0 {
		port = chosen.Port
		mode = "overridden"
	}
	return host, port, mode
}

func noteUpstream(plan *syncPlan, src model.Service, host string, port int, mode string) {
	if mode == "kept" && src.Host == host && src.Port == port {
		return
	}
	reason := "copied from source"
	action := "added"
	switch mode {
	case "overridden":
		reason = "target upstream override"
		action = "updated"
	case "kept":
		reason = "kept target upstream; source host/port was not copied"
		action = "skipped"
	}
	plan.view.UpstreamOverrides = append(plan.view.UpstreamOverrides, model.ResourceChange{
		Kind:   "upstream",
		Name:   src.Name,
		Action: action,
		Reason: reason,
		Fields: []model.FieldChange{
			{Field: "host", Before: src.Host, After: host},
			{Field: "port", Before: src.Port, After: port},
		},
	})
}
