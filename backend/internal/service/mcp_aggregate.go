package service

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

var mcpNamespacePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

func (s *MCPService) ListServerUpstreams(ctx context.Context, serverID, callerTenant string) ([]model.MCPServerUpstream, error) {
	server, err := s.GetServer(ctx, serverID, callerTenant)
	if err != nil {
		return nil, err
	}
	if err := s.ensurePrimaryBinding(ctx, server); err != nil {
		return nil, err
	}
	list, err := s.runtimeBindings(ctx, server)
	if err != nil {
		return nil, err
	}
	return s.decorateBindings(ctx, list)
}

func (s *MCPService) AttachUpstream(ctx context.Context, serverID, callerTenant string, req model.MCPAttachUpstreamRequest) (*model.MCPServerUpstream, error) {
	server, err := s.store.GetServer(ctx, serverID)
	if err != nil {
		return nil, err
	}
	if err := authorize(server.TenantID, callerTenant); err != nil {
		return nil, err
	}
	if err := s.ensurePrimaryBinding(ctx, server); err != nil {
		return nil, err
	}
	namespace := strings.ToLower(strings.TrimSpace(req.Namespace))
	if !mcpNamespacePattern.MatchString(namespace) {
		return nil, fmt.Errorf("%w: namespace must match %s", ErrInvalid, mcpNamespacePattern.String())
	}
	existing, err := s.store.ListServerUpstreams(ctx, server.ID)
	if err != nil {
		return nil, err
	}
	for _, binding := range existing {
		if binding.Namespace == namespace {
			return nil, fmt.Errorf("%w: namespace %s is already used on this Gateway Server", ErrInvalid, namespace)
		}
	}

	var upstream *model.MCPUpstream
	if strings.TrimSpace(req.UpstreamID) != "" {
		upstream, err = s.store.GetUpstream(ctx, req.UpstreamID)
		if err != nil {
			return nil, err
		}
		if upstream.TenantID != server.TenantID || upstream.Env != server.Env {
			return nil, fmt.Errorf("%w: upstream must belong to the same tenant and environment", ErrInvalid)
		}
		if upstream.Mode != server.Mode {
			return nil, fmt.Errorf("%w: upstream mode must match the Gateway Server", ErrInvalid)
		}
		n, err := s.store.CountServersByUpstream(ctx, upstream.ID)
		if err != nil {
			return nil, err
		}
		if n > 0 {
			return nil, fmt.Errorf("%w: upstream is already bound to a Gateway Server", ErrInvalid)
		}
	} else {
		name := strings.TrimSpace(req.Name)
		if name == "" {
			name = namespace
		}
		url := strings.TrimSpace(req.URL)
		if server.Mode == mcpModeRestAdapter {
			url = s.runtimeUpstream(server.ID)
		}
		if err := validateMCPUpstream(url, server.Mode); err != nil {
			return nil, err
		}
		upstream = &model.MCPUpstream{
			ID: uuid.NewString(), TenantID: server.TenantID, Env: server.Env,
			Name: name, Mode: server.Mode, URL: url, Status: "active",
		}
		if err := s.store.CreateUpstream(ctx, upstream); err != nil {
			return nil, err
		}
	}

	binding := &model.MCPServerUpstream{
		ID: uuid.NewString(), TenantID: server.TenantID, ServerID: server.ID,
		UpstreamID: upstream.ID, Namespace: namespace, Primary: false,
	}
	if err := s.store.CreateServerUpstream(ctx, binding); err != nil {
		if req.UpstreamID == "" {
			return nil, rolledBack(err, s.store.DeleteUpstream(ctx, upstream.ID))
		}
		return nil, err
	}
	if err := s.prefixToolsForAggregation(ctx, server); err != nil {
		_ = s.store.DeleteServerUpstream(ctx, binding.ID)
		if req.UpstreamID == "" {
			_ = s.store.DeleteUpstream(ctx, upstream.ID)
		}
		return nil, err
	}
	if LiveSync(server.Env) {
		if err := s.pushServer(ctx, server); err != nil {
			return nil, err
		}
	}
	binding.Upstream = upstream
	if err := recordChange(ctx, s.auditor, "mcp_server.attach_upstream", "mcp_server", server.ID, server.TenantID, nil, binding); err != nil {
		return binding, nil
	}
	return binding, nil
}

func (s *MCPService) DetachUpstream(ctx context.Context, serverID, bindingID, callerTenant string) error {
	server, err := s.store.GetServer(ctx, serverID)
	if err != nil {
		return err
	}
	if err := authorize(server.TenantID, callerTenant); err != nil {
		return err
	}
	binding, err := s.store.GetServerUpstream(ctx, bindingID)
	if err != nil {
		return err
	}
	if binding.ServerID != server.ID || binding.TenantID != server.TenantID {
		return ErrForbidden
	}
	if binding.Primary {
		return fmt.Errorf("%w: the primary upstream cannot be detached", ErrInvalid)
	}
	tools, err := s.store.ListTools(ctx, server.TenantID, server.ID)
	if err != nil {
		return err
	}
	for _, tool := range tools {
		if tool.UpstreamID == binding.UpstreamID {
			return fmt.Errorf("%w: detach tools from this upstream before removing it", ErrInvalid)
		}
	}
	if err := s.store.DeleteServerUpstream(ctx, binding.ID); err != nil {
		return err
	}
	if err := s.deleteUnusedUpstream(ctx, binding.UpstreamID); err != nil {
		return err
	}
	if LiveSync(server.Env) {
		if err := s.pushServer(ctx, server); err != nil {
			return err
		}
	}
	return recordChange(ctx, s.auditor, "mcp_server.detach_upstream", "mcp_server", server.ID, server.TenantID, binding, nil)
}

func (s *MCPService) ensurePrimaryBinding(ctx context.Context, server *model.MCPServer) error {
	if server == nil {
		return nil
	}
	if server.UpstreamID == "" {
		if _, err := s.ensureUpstream(ctx, server); err != nil {
			return err
		}
	}
	list, err := s.store.ListServerUpstreams(ctx, server.ID)
	if err != nil {
		return err
	}
	for _, binding := range list {
		if binding.UpstreamID == server.UpstreamID {
			return nil
		}
	}
	namespace := server.Slug
	if !mcpNamespacePattern.MatchString(namespace) {
		namespace = "primary"
	}
	for _, binding := range list {
		if binding.Namespace == namespace {
			namespace = "primary"
			break
		}
	}
	return s.store.CreateServerUpstream(ctx, &model.MCPServerUpstream{
		ID: uuid.NewString(), TenantID: server.TenantID, ServerID: server.ID,
		UpstreamID: server.UpstreamID, Namespace: namespace, Primary: true,
	})
}

func (s *MCPService) decorateBindings(ctx context.Context, list []model.MCPServerUpstream) ([]model.MCPServerUpstream, error) {
	out := make([]model.MCPServerUpstream, 0, len(list))
	for _, binding := range list {
		upstream, err := s.store.GetUpstream(ctx, binding.UpstreamID)
		if err != nil && err != repository.ErrNotFound {
			return nil, err
		}
		if err == nil {
			copy := *upstream
			binding.Upstream = &copy
		}
		out = append(out, binding)
	}
	return out, nil
}

func (s *MCPService) prefixToolsForAggregation(ctx context.Context, server *model.MCPServer) error {
	bindings, err := s.store.ListServerUpstreams(ctx, server.ID)
	if err != nil {
		return err
	}
	if len(bindings) < 2 {
		return nil
	}
	byUpstream := map[string]model.MCPServerUpstream{}
	for _, binding := range bindings {
		byUpstream[binding.UpstreamID] = binding
	}
	tools, err := s.store.ListTools(ctx, server.TenantID, server.ID)
	if err != nil {
		return err
	}
	published := map[string]string{}
	for i := range tools {
		tool := tools[i]
		if tool.SourceName == "" {
			tool.SourceName = tool.Name
		}
		if tool.UpstreamID == "" {
			tool.UpstreamID = server.UpstreamID
		}
		binding, ok := byUpstream[tool.UpstreamID]
		if !ok {
			return fmt.Errorf("%w: tool %s is not bound to an attached upstream", ErrInvalid, tool.Name)
		}
		name, err := publishedToolName(binding.Namespace, tool.SourceName, true)
		if err != nil {
			return err
		}
		if prev, exists := published[name]; exists {
			return fmt.Errorf("%w: tool name %s conflicts with %s", ErrInvalid, name, prev)
		}
		published[name] = tool.ID
		tool.Name = name
		if err := s.store.UpdateTool(ctx, &tool); err != nil {
			return err
		}
	}
	return nil
}

func publishedToolName(namespace, sourceName string, aggregated bool) (string, error) {
	sourceName = strings.TrimSpace(sourceName)
	if sourceName == "" {
		return "", fmt.Errorf("%w: tool name is required", ErrInvalid)
	}
	if !aggregated {
		if !mcpToolPattern.MatchString(sourceName) {
			return "", fmt.Errorf("%w: tool name must match %s", ErrInvalid, mcpToolPattern.String())
		}
		return sourceName, nil
	}
	prefix := namespace + "."
	if strings.HasPrefix(sourceName, prefix) {
		sourceName = strings.TrimPrefix(sourceName, prefix)
	}
	if !mcpToolPattern.MatchString(sourceName) {
		return "", fmt.Errorf("%w: tool name must match %s", ErrInvalid, mcpToolPattern.String())
	}
	name := prefix + sourceName
	if len(name) > 128 {
		return "", fmt.Errorf("%w: namespaced tool name cannot exceed 128 characters", ErrInvalid)
	}
	return name, nil
}

func (s *MCPService) serverAggregated(ctx context.Context, server *model.MCPServer) (bool, error) {
	if server == nil {
		return false, nil
	}
	n, err := s.store.CountServerUpstreams(ctx, server.ID)
	if err != nil {
		return false, err
	}
	if n == 0 {
		return false, nil
	}
	return n > 1, nil
}

func (s *MCPService) usesRuntime(ctx context.Context, server *model.MCPServer) (bool, error) {
	if server == nil {
		return false, nil
	}
	if server.Mode == mcpModeRestAdapter {
		return true, nil
	}
	return s.serverAggregated(ctx, server)
}

func (s *MCPService) runtimeBindings(ctx context.Context, server *model.MCPServer) ([]model.MCPServerUpstream, error) {
	if LiveSync(server.Env) || s.deployed == nil {
		return s.store.ListServerUpstreams(ctx, server.ID)
	}
	snap, ok, err := s.deployed.LatestSucceededSnapshot(ctx, server.TenantID, server.Env)
	if err != nil {
		return nil, err
	}
	if !ok || snap == nil {
		return []model.MCPServerUpstream{}, nil
	}
	out := make([]model.MCPServerUpstream, 0)
	for _, item := range snap.MCPServerUpstreams {
		if item.ServerID == server.ID {
			out = append(out, item)
		}
	}
	if len(out) == 0 {
		return s.store.ListServerUpstreams(ctx, server.ID)
	}
	return out, nil
}

func snapshotHasKind(snap model.Snapshot, kind string) bool {
	for _, item := range snap.ResourceKinds {
		if item == kind {
			return true
		}
	}
	return false
}
