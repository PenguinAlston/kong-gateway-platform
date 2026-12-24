package service

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

func emptyPreview() model.PreviewDiff {
	return model.PreviewDiff{
		Added:             []model.ResourceChange{},
		Updated:           []model.ResourceChange{},
		Deleted:           []model.ResourceChange{},
		Skipped:           []model.ResourceChange{},
		Plugins:           []model.ResourceChange{},
		UpstreamOverrides: []model.ResourceChange{},
	}
}

func emptyDeckPlan() model.DeckPlan {
	return model.DeckPlan{
		Valid:     true,
		Creates:   []model.ResourceChange{},
		Updates:   []model.ResourceChange{},
		Conflicts: []model.ResourceChange{},
	}
}

func bucket(diff *model.PreviewDiff, item model.ResourceChange) {
	switch item.Action {
	case "added":
		diff.Added = append(diff.Added, item)
	case "updated":
		diff.Updated = append(diff.Updated, item)
	case "deleted":
		diff.Deleted = append(diff.Deleted, item)
	default:
		item.Action = "skipped"
		diff.Skipped = append(diff.Skipped, item)
	}
	if item.Kind == "plugin" {
		diff.Plugins = append(diff.Plugins, item)
	}
	if item.Kind == "upstream" {
		diff.UpstreamOverrides = append(diff.UpstreamOverrides, item)
	}
}

func fieldsOf(pairs ...fieldPair) []model.FieldChange {
	out := make([]model.FieldChange, 0)
	for _, pair := range pairs {
		if sameValue(pair.before, pair.after) {
			continue
		}
		out = append(out, model.FieldChange{Field: pair.field, Before: pair.before, After: pair.after})
	}
	return out
}

type fieldPair struct {
	field  string
	before any
	after  any
}

func sameValue(a, b any) bool {
	ab, errA := json.Marshal(a)
	bb, errB := json.Marshal(b)
	if errA != nil || errB != nil {
		return fmt.Sprint(a) == fmt.Sprint(b)
	}
	return string(ab) == string(bb)
}

func canonicalConfig(raw string) any {
	cfg, err := parseConfig(raw)
	if err != nil {
		return raw
	}
	return cfg
}

func serviceNames(snap model.Snapshot) map[string]string {
	out := make(map[string]string, len(snap.Services))
	for _, svc := range snap.Services {
		out[svc.ID] = svc.Name
	}
	return out
}

func routeNames(snap model.Snapshot) map[string]string {
	out := make(map[string]string, len(snap.Routes))
	for _, rt := range snap.Routes {
		out[rt.ID] = rt.Name
	}
	return out
}

func pluginIdentity(p model.Plugin, services, routes map[string]string) string {
	routeName := ""
	if p.RouteID != "" {
		routeName = routes[p.RouteID]
	}
	return p.PluginName + "|" + services[p.ServiceID] + "|" + routeName + "|" + p.ConsumerID + "|" + p.Name
}

func serviceFields(before, after *model.Service) []model.FieldChange {
	var bName, bProto, bHost, bPath, bStatus any
	var bPort any
	var aName, aProto, aHost, aPath, aStatus any
	var aPort any
	if before != nil {
		bName, bProto, bHost, bPort, bPath, bStatus = before.Name, before.Protocol, before.Host, before.Port, before.Path, before.Status
	}
	if after != nil {
		aName, aProto, aHost, aPort, aPath, aStatus = after.Name, after.Protocol, after.Host, after.Port, after.Path, after.Status
	}
	return fieldsOf(
		fieldPair{"name", bName, aName},
		fieldPair{"protocol", bProto, aProto},
		fieldPair{"host", bHost, aHost},
		fieldPair{"port", bPort, aPort},
		fieldPair{"path", bPath, aPath},
		fieldPair{"status", bStatus, aStatus},
		fieldPair{"upstream_id", upstreamIDOf(before), upstreamIDOf(after)},
	)
}

func upstreamIDOf(svc *model.Service) any {
	if svc == nil {
		return nil
	}
	return svc.UpstreamID
}

func routeFields(before, after *model.Route, beforeService, afterService string) ([]model.FieldChange, error) {
	bPaths, bMethods, err := listFields(before)
	if err != nil {
		return nil, err
	}
	aPaths, aMethods, err := listFields(after)
	if err != nil {
		return nil, err
	}
	var bName, bStrip, bStatus any
	var aName, aStrip, aStatus any
	if before != nil {
		bName, bStrip, bStatus = before.Name, before.StripPath, before.Status
	}
	if after != nil {
		aName, aStrip, aStatus = after.Name, after.StripPath, after.Status
	}
	return fieldsOf(
		fieldPair{"name", bName, aName},
		fieldPair{"service", beforeService, afterService},
		fieldPair{"paths", bPaths, aPaths},
		fieldPair{"methods", bMethods, aMethods},
		fieldPair{"strip_path", bStrip, aStrip},
		fieldPair{"status", bStatus, aStatus},
	), nil
}

func listFields(rt *model.Route) (any, any, error) {
	if rt == nil {
		return nil, nil, nil
	}
	paths, err := decodeList(rt.Paths)
	if err != nil {
		return nil, nil, err
	}
	methods, err := decodeList(rt.Methods)
	if err != nil {
		return nil, nil, err
	}
	return paths, methods, nil
}

func pluginFields(before, after *model.Plugin) []model.FieldChange {
	var bName, bPlugin, bConfig, bEnabled, bSource any
	var aName, aPlugin, aConfig, aEnabled, aSource any
	if before != nil {
		bName, bPlugin, bConfig, bEnabled, bSource = before.Name, before.PluginName, canonicalConfig(before.Config), before.Enabled, before.Source
	}
	if after != nil {
		aName, aPlugin, aConfig, aEnabled, aSource = after.Name, after.PluginName, canonicalConfig(after.Config), after.Enabled, after.Source
	}
	return fieldsOf(
		fieldPair{"name", bName, aName},
		fieldPair{"plugin_name", bPlugin, aPlugin},
		fieldPair{"config", bConfig, aConfig},
		fieldPair{"enabled", bEnabled, aEnabled},
		fieldPair{"source", bSource, aSource},
	)
}

// DiffCatalog compares baseline (before) with the desired catalog (after).
// Resources only in after are added. Resources only in before are deleted.
func DiffCatalog(before *model.Snapshot, after model.Snapshot) (model.PreviewDiff, error) {
	diff := emptyPreview()
	if before == nil {
		before = &model.Snapshot{}
	}
	if err := diffServices(&diff, before.Services, after.Services); err != nil {
		return model.PreviewDiff{}, err
	}
	beforeServices := serviceNames(*before)
	afterServices := serviceNames(after)
	if err := diffRoutes(&diff, before.Routes, after.Routes, beforeServices, afterServices); err != nil {
		return model.PreviewDiff{}, err
	}
	if err := diffPlugins(&diff, *before, after); err != nil {
		return model.PreviewDiff{}, err
	}
	if model.SnapshotManagesGatewayUpstreams(after) {
		diffGatewayUpstreams(&diff, before.GatewayUpstreams, after.GatewayUpstreams)
		diffGatewayTargets(&diff, before.GatewayTargets, after.GatewayTargets)
	}
	if model.SnapshotManagesMCP(after) {
		diffMCP(&diff, *before, after)
	}
	return diff, nil
}

func diffGatewayUpstreams(diff *model.PreviewDiff, before, after []model.GatewayUpstream) {
	pairs, onlyBefore, onlyAfter := pairResources(len(before), len(after),
		func(i int) string { return before[i].ID },
		func(i int) string { return before[i].Name },
		func(i int) string { return after[i].ID },
		func(i int) string { return after[i].Name },
	)
	for _, idx := range onlyAfter {
		item := after[idx]
		bucket(diff, model.ResourceChange{Kind: "gateway_upstream", Name: item.Name, Action: "added", Fields: gatewayUpstreamFields(nil, &item)})
	}
	for _, idx := range onlyBefore {
		item := before[idx]
		bucket(diff, model.ResourceChange{Kind: "gateway_upstream", Name: item.Name, Action: "deleted", Fields: gatewayUpstreamFields(&item, nil)})
	}
	for _, pair := range pairs {
		prev := before[pair.before]
		next := after[pair.after]
		fields := gatewayUpstreamFields(&prev, &next)
		action := "skipped"
		if len(fields) > 0 {
			action = "updated"
		}
		bucket(diff, model.ResourceChange{Kind: "gateway_upstream", Name: next.Name, Action: action, Fields: fields})
	}
}

func diffGatewayTargets(diff *model.PreviewDiff, before, after []model.GatewayTarget) {
	pairs, onlyBefore, onlyAfter := pairResources(len(before), len(after),
		func(i int) string { return before[i].ID },
		func(i int) string { return before[i].Target },
		func(i int) string { return after[i].ID },
		func(i int) string { return after[i].Target },
	)
	for _, idx := range onlyAfter {
		item := after[idx]
		bucket(diff, model.ResourceChange{Kind: "gateway_target", Name: item.Target, Action: "added", Fields: gatewayTargetFields(nil, &item)})
	}
	for _, idx := range onlyBefore {
		item := before[idx]
		bucket(diff, model.ResourceChange{Kind: "gateway_target", Name: item.Target, Action: "deleted", Fields: gatewayTargetFields(&item, nil)})
	}
	for _, pair := range pairs {
		prev := before[pair.before]
		next := after[pair.after]
		fields := gatewayTargetFields(&prev, &next)
		action := "skipped"
		if len(fields) > 0 {
			action = "updated"
		}
		bucket(diff, model.ResourceChange{Kind: "gateway_target", Name: next.Target, Action: action, Fields: fields})
	}
}

func gatewayUpstreamFields(before, after *model.GatewayUpstream) []model.FieldChange {
	var bName, bAlgo, bHash, bStatus any
	var bSlots any
	var aName, aAlgo, aHash, aStatus any
	var aSlots any
	if before != nil {
		bName, bAlgo, bSlots, bHash, bStatus = before.Name, before.Algorithm, before.Slots, before.HashOn, before.Status
	}
	if after != nil {
		aName, aAlgo, aSlots, aHash, aStatus = after.Name, after.Algorithm, after.Slots, after.HashOn, after.Status
	}
	var bHealth, aHealth any
	if before != nil {
		bHealth = before.HealthCheck.ActiveEnabled
	}
	if after != nil {
		aHealth = after.HealthCheck.ActiveEnabled
	}
	return fieldsOf(
		fieldPair{"name", bName, aName},
		fieldPair{"algorithm", bAlgo, aAlgo},
		fieldPair{"slots", bSlots, aSlots},
		fieldPair{"hash_on", bHash, aHash},
		fieldPair{"status", bStatus, aStatus},
		fieldPair{"active_health_check", bHealth, aHealth},
	)
}

func gatewayTargetFields(before, after *model.GatewayTarget) []model.FieldChange {
	var bTarget, bUpstream, bStatus any
	var bWeight any
	var aTarget, aUpstream, aStatus any
	var aWeight any
	if before != nil {
		bTarget, bWeight, bUpstream, bStatus = before.Target, before.Weight, before.UpstreamID, before.Status
	}
	if after != nil {
		aTarget, aWeight, aUpstream, aStatus = after.Target, after.Weight, after.UpstreamID, after.Status
	}
	return fieldsOf(
		fieldPair{"target", bTarget, aTarget},
		fieldPair{"weight", bWeight, aWeight},
		fieldPair{"upstream_id", bUpstream, aUpstream},
		fieldPair{"status", bStatus, aStatus},
	)
}

func diffMCP(diff *model.PreviewDiff, before, after model.Snapshot) {
	diffMCPUpstreams(diff, before.MCPUpstreams, after.MCPUpstreams)
	diffMCPServers(diff, before.MCPServers, after.MCPServers)
	diffMCPTools(diff, before, after)
}

func diffMCPUpstreams(diff *model.PreviewDiff, before, after []model.MCPUpstream) {
	pairs, onlyBefore, onlyAfter := pairResources(len(before), len(after),
		func(i int) string { return before[i].ID },
		func(i int) string { return before[i].Name },
		func(i int) string { return after[i].ID },
		func(i int) string { return after[i].Name },
	)
	for _, idx := range onlyAfter {
		item := after[idx]
		bucket(diff, model.ResourceChange{Kind: "mcp_upstream", Name: item.Name, Action: "added", Fields: mcpUpstreamFields(nil, &item)})
	}
	for _, idx := range onlyBefore {
		item := before[idx]
		bucket(diff, model.ResourceChange{Kind: "mcp_upstream", Name: item.Name, Action: "deleted", Fields: mcpUpstreamFields(&item, nil)})
	}
	for _, pair := range pairs {
		prev := before[pair.before]
		next := after[pair.after]
		fields := mcpUpstreamFields(&prev, &next)
		action := "skipped"
		if len(fields) > 0 {
			action = "updated"
		}
		bucket(diff, model.ResourceChange{Kind: "mcp_upstream", Name: next.Name, Action: action, Fields: fields})
	}
}

func diffMCPServers(diff *model.PreviewDiff, before, after []model.MCPServer) {
	pairs, onlyBefore, onlyAfter := pairResources(len(before), len(after),
		func(i int) string { return before[i].ID },
		func(i int) string { return before[i].Slug },
		func(i int) string { return after[i].ID },
		func(i int) string { return after[i].Slug },
	)
	for _, idx := range onlyAfter {
		item := after[idx]
		bucket(diff, model.ResourceChange{Kind: "mcp_server", Name: item.Slug, Action: "added", Fields: mcpServerFields(nil, &item)})
	}
	for _, idx := range onlyBefore {
		item := before[idx]
		bucket(diff, model.ResourceChange{Kind: "mcp_server", Name: item.Slug, Action: "deleted", Fields: mcpServerFields(&item, nil)})
	}
	for _, pair := range pairs {
		prev := before[pair.before]
		next := after[pair.after]
		fields := mcpServerFields(&prev, &next)
		action := "skipped"
		if len(fields) > 0 {
			action = "updated"
		}
		bucket(diff, model.ResourceChange{Kind: "mcp_server", Name: next.Slug, Action: action, Fields: fields})
	}
}

func diffMCPTools(diff *model.PreviewDiff, beforeSnap, afterSnap model.Snapshot) {
	beforeServers := mcpServerSlugs(beforeSnap)
	afterServers := mcpServerSlugs(afterSnap)
	before, after := beforeSnap.MCPTools, afterSnap.MCPTools
	pairs, onlyBefore, onlyAfter := pairResources(len(before), len(after),
		func(i int) string { return before[i].ID },
		func(i int) string { return mcpToolIdentity(before[i], beforeServers) },
		func(i int) string { return after[i].ID },
		func(i int) string { return mcpToolIdentity(after[i], afterServers) },
	)
	label := func(tool model.MCPTool, servers map[string]string) string {
		slug := servers[tool.ServerID]
		if slug == "" {
			return tool.Name
		}
		return slug + "/" + tool.Name
	}
	for _, idx := range onlyAfter {
		item := after[idx]
		bucket(diff, model.ResourceChange{Kind: "mcp_tool", Name: label(item, afterServers), Action: "added", Fields: mcpToolFields(nil, &item)})
	}
	for _, idx := range onlyBefore {
		item := before[idx]
		bucket(diff, model.ResourceChange{Kind: "mcp_tool", Name: label(item, beforeServers), Action: "deleted", Fields: mcpToolFields(&item, nil)})
	}
	for _, pair := range pairs {
		prev := before[pair.before]
		next := after[pair.after]
		fields := mcpToolFields(&prev, &next)
		action := "skipped"
		if len(fields) > 0 {
			action = "updated"
		}
		bucket(diff, model.ResourceChange{Kind: "mcp_tool", Name: label(next, afterServers), Action: action, Fields: fields})
	}
}

func mcpServerSlugs(snap model.Snapshot) map[string]string {
	out := make(map[string]string, len(snap.MCPServers))
	for _, server := range snap.MCPServers {
		out[server.ID] = server.Slug
	}
	return out
}

func mcpToolIdentity(tool model.MCPTool, servers map[string]string) string {
	return servers[tool.ServerID] + "|" + tool.Name
}

func mcpUpstreamFields(before, after *model.MCPUpstream) []model.FieldChange {
	var bName, bMode, bURL, bStatus any
	var aName, aMode, aURL, aStatus any
	if before != nil {
		bName, bMode, bURL, bStatus = before.Name, before.Mode, before.URL, before.Status
	}
	if after != nil {
		aName, aMode, aURL, aStatus = after.Name, after.Mode, after.URL, after.Status
	}
	return fieldsOf(
		fieldPair{"name", bName, aName},
		fieldPair{"mode", bMode, aMode},
		fieldPair{"url", bURL, aURL},
		fieldPair{"status", bStatus, aStatus},
	)
}

func mcpServerFields(before, after *model.MCPServer) []model.FieldChange {
	var bName, bSlug, bDesc, bMode, bTransport, bURL, bPath, bAuth, bStatus any
	var aName, aSlug, aDesc, aMode, aTransport, aURL, aPath, aAuth, aStatus any
	var bRPM, aRPM any
	if before != nil {
		bName, bSlug, bDesc, bMode, bTransport, bURL, bPath, bAuth, bStatus = before.Name, before.Slug, before.Description, before.Mode, before.Transport, before.UpstreamURL, before.GatewayPath, before.AuthType, before.Status
		bRPM = before.RateLimitRPM
	}
	if after != nil {
		aName, aSlug, aDesc, aMode, aTransport, aURL, aPath, aAuth, aStatus = after.Name, after.Slug, after.Description, after.Mode, after.Transport, after.UpstreamURL, after.GatewayPath, after.AuthType, after.Status
		aRPM = after.RateLimitRPM
	}
	return fieldsOf(
		fieldPair{"name", bName, aName},
		fieldPair{"slug", bSlug, aSlug},
		fieldPair{"description", bDesc, aDesc},
		fieldPair{"mode", bMode, aMode},
		fieldPair{"transport", bTransport, aTransport},
		fieldPair{"upstream_url", bURL, aURL},
		fieldPair{"gateway_path", bPath, aPath},
		fieldPair{"auth_type", bAuth, aAuth},
		fieldPair{"rate_limit_rpm", bRPM, aRPM},
		fieldPair{"status", bStatus, aStatus},
	)
}

func mcpToolFields(before, after *model.MCPTool) []model.FieldChange {
	var bName, bDesc, bMethod, bPath, bEnabled, bTimeout any
	var aName, aDesc, aMethod, aPath, aEnabled, aTimeout any
	if before != nil {
		bName, bDesc, bMethod, bPath, bEnabled, bTimeout = before.Name, before.Description, before.HTTPMethod, before.PathTemplate, before.Enabled, before.TimeoutMs
	}
	if after != nil {
		aName, aDesc, aMethod, aPath, aEnabled, aTimeout = after.Name, after.Description, after.HTTPMethod, after.PathTemplate, after.Enabled, after.TimeoutMs
	}
	return fieldsOf(
		fieldPair{"name", bName, aName},
		fieldPair{"description", bDesc, aDesc},
		fieldPair{"http_method", bMethod, aMethod},
		fieldPair{"path_template", bPath, aPath},
		fieldPair{"enabled", bEnabled, aEnabled},
		fieldPair{"timeout_ms", bTimeout, aTimeout},
	)
}

func diffServices(diff *model.PreviewDiff, before, after []model.Service) error {
	pairs, onlyBefore, onlyAfter := pairResources(len(before), len(after),
		func(i int) string { return before[i].ID },
		func(i int) string { return before[i].Name },
		func(i int) string { return after[i].ID },
		func(i int) string { return after[i].Name },
	)
	for _, idx := range onlyAfter {
		svc := after[idx]
		bucket(diff, model.ResourceChange{Kind: "service", Name: svc.Name, Action: "added", Fields: serviceFields(nil, &svc)})
	}
	for _, idx := range onlyBefore {
		svc := before[idx]
		bucket(diff, model.ResourceChange{Kind: "service", Name: svc.Name, Action: "deleted", Fields: serviceFields(&svc, nil)})
	}
	for _, pair := range pairs {
		prev := before[pair.before]
		next := after[pair.after]
		fields := serviceFields(&prev, &next)
		action := "skipped"
		if len(fields) > 0 {
			action = "updated"
		}
		bucket(diff, model.ResourceChange{Kind: "service", Name: next.Name, Action: action, Fields: fields})
	}
	return nil
}

func diffRoutes(diff *model.PreviewDiff, before, after []model.Route, beforeServices, afterServices map[string]string) error {
	pairs, onlyBefore, onlyAfter := pairResources(len(before), len(after),
		func(i int) string { return before[i].ID },
		func(i int) string { return before[i].Name },
		func(i int) string { return after[i].ID },
		func(i int) string { return after[i].Name },
	)
	emit := func(action string, prev, next *model.Route) error {
		name := ""
		bService, aService := "", ""
		if prev != nil {
			name = prev.Name
			bService = beforeServices[prev.ServiceID]
		}
		if next != nil {
			name = next.Name
			aService = afterServices[next.ServiceID]
		}
		fields, err := routeFields(prev, next, bService, aService)
		if err != nil {
			return err
		}
		if action == "" {
			action = "skipped"
			if len(fields) > 0 {
				action = "updated"
			}
		}
		bucket(diff, model.ResourceChange{Kind: "route", Name: name, Action: action, Fields: fields})
		return nil
	}
	for _, idx := range onlyAfter {
		rt := after[idx]
		if err := emit("added", nil, &rt); err != nil {
			return err
		}
	}
	for _, idx := range onlyBefore {
		rt := before[idx]
		if err := emit("deleted", &rt, nil); err != nil {
			return err
		}
	}
	for _, pair := range pairs {
		prev := before[pair.before]
		next := after[pair.after]
		if err := emit("", &prev, &next); err != nil {
			return err
		}
	}
	return nil
}

func diffPlugins(diff *model.PreviewDiff, beforeSnap, afterSnap model.Snapshot) error {
	beforeServices, beforeRoutes := serviceNames(beforeSnap), routeNames(beforeSnap)
	afterServices, afterRoutes := serviceNames(afterSnap), routeNames(afterSnap)
	before, after := beforeSnap.Plugins, afterSnap.Plugins
	pairs, onlyBefore, onlyAfter := pairResources(len(before), len(after),
		func(i int) string { return before[i].ID },
		func(i int) string { return pluginIdentity(before[i], beforeServices, beforeRoutes) },
		func(i int) string { return after[i].ID },
		func(i int) string { return pluginIdentity(after[i], afterServices, afterRoutes) },
	)
	label := func(p model.Plugin, services, routes map[string]string) string {
		target := services[p.ServiceID]
		if p.RouteID != "" {
			if routeName := routes[p.RouteID]; routeName != "" {
				target = strings.TrimSuffix(target+"/"+routeName, "/")
			}
		}
		if p.ConsumerID != "" {
			if target == "" {
				target = "consumer:" + p.ConsumerID
			} else {
				target = target + " consumer:" + p.ConsumerID
			}
		}
		if target == "" {
			target = "global"
		}
		return p.PluginName + " @ " + target
	}
	for _, idx := range onlyAfter {
		p := after[idx]
		bucket(diff, model.ResourceChange{Kind: "plugin", Name: label(p, afterServices, afterRoutes), Action: "added", Fields: pluginFields(nil, &p)})
	}
	for _, idx := range onlyBefore {
		p := before[idx]
		bucket(diff, model.ResourceChange{Kind: "plugin", Name: label(p, beforeServices, beforeRoutes), Action: "deleted", Fields: pluginFields(&p, nil)})
	}
	for _, pair := range pairs {
		prev := before[pair.before]
		next := after[pair.after]
		fields := pluginFields(&prev, &next)
		action := "skipped"
		if len(fields) > 0 {
			action = "updated"
		}
		bucket(diff, model.ResourceChange{Kind: "plugin", Name: label(next, afterServices, afterRoutes), Action: action, Fields: fields})
	}
	return nil
}

type indexPair struct {
	before int
	after  int
}

func pairResources(nBefore, nAfter int, beforeID, beforeKey, afterID, afterKey func(int) string) ([]indexPair, []int, []int) {
	usedBefore := map[int]bool{}
	usedAfter := map[int]bool{}
	pairs := make([]indexPair, 0)
	match := func(useID bool) {
		for a := 0; a < nAfter; a++ {
			if usedAfter[a] {
				continue
			}
			want := afterKey(a)
			if useID {
				want = afterID(a)
			}
			if want == "" {
				continue
			}
			for b := 0; b < nBefore; b++ {
				if usedBefore[b] {
					continue
				}
				got := beforeKey(b)
				if useID {
					got = beforeID(b)
				}
				if got == want {
					usedBefore[b] = true
					usedAfter[a] = true
					pairs = append(pairs, indexPair{before: b, after: a})
					break
				}
			}
		}
	}
	match(true)
	match(false)
	onlyBefore := make([]int, 0)
	onlyAfter := make([]int, 0)
	for i := 0; i < nBefore; i++ {
		if !usedBefore[i] {
			onlyBefore = append(onlyBefore, i)
		}
	}
	for i := 0; i < nAfter; i++ {
		if !usedAfter[i] {
			onlyAfter = append(onlyAfter, i)
		}
	}
	return pairs, onlyBefore, onlyAfter
}
