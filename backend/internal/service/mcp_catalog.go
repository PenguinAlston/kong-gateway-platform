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

var (
	mcpResourceURIPattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*://[^\s]+$`)
	mcpPromptArgPattern   = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,64}$`)
)

func (s *MCPService) ListResources(ctx context.Context, serverID, callerTenant string) ([]model.MCPResource, error) {
	server, err := s.GetServer(ctx, serverID, callerTenant)
	if err != nil {
		return nil, err
	}
	if callerTenant == "" {
		callerTenant = server.TenantID
	}
	return s.store.ListResources(ctx, callerTenant, server.ID)
}

func (s *MCPService) CreateResource(ctx context.Context, item *model.MCPResource, callerTenant string) error {
	server, err := s.requireRestAdapterServer(ctx, item.ServerID, callerTenant)
	if err != nil {
		return err
	}
	item.TenantID = server.TenantID
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	if err := prepareResource(item); err != nil {
		return err
	}
	if err := s.store.CreateResource(ctx, item); err != nil {
		return err
	}
	return recordChange(ctx, s.auditor, "mcp_resource.create", "mcp_resource", item.ID, item.TenantID, nil, item)
}

func (s *MCPService) UpdateResource(ctx context.Context, incoming *model.MCPResource, callerTenant string) error {
	prev, err := s.store.GetResource(ctx, incoming.ID)
	if err != nil {
		return err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return err
	}
	if incoming.ServerID != "" && incoming.ServerID != prev.ServerID {
		return fmt.Errorf("%w: resource cannot move to another MCP server", ErrInvalid)
	}
	next := mergeMCPResource(prev, incoming)
	if err := prepareResource(next); err != nil {
		return err
	}
	if err := s.store.UpdateResource(ctx, next); err != nil {
		return err
	}
	*incoming = *next
	return recordChange(ctx, s.auditor, "mcp_resource.update", "mcp_resource", next.ID, next.TenantID, prev, next)
}

func (s *MCPService) DeleteResource(ctx context.Context, serverID, resourceID, callerTenant string) error {
	prev, err := s.store.GetResource(ctx, resourceID)
	if err != nil {
		return err
	}
	if prev.ServerID != serverID {
		return ErrForbidden
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return err
	}
	if err := s.store.DeleteResource(ctx, resourceID); err != nil {
		return err
	}
	return recordChange(ctx, s.auditor, "mcp_resource.delete", "mcp_resource", prev.ID, prev.TenantID, prev, nil)
}

func (s *MCPService) ListPrompts(ctx context.Context, serverID, callerTenant string) ([]model.MCPPrompt, error) {
	server, err := s.GetServer(ctx, serverID, callerTenant)
	if err != nil {
		return nil, err
	}
	if callerTenant == "" {
		callerTenant = server.TenantID
	}
	return s.store.ListPrompts(ctx, callerTenant, server.ID)
}

func (s *MCPService) CreatePrompt(ctx context.Context, item *model.MCPPrompt, callerTenant string) error {
	server, err := s.requireRestAdapterServer(ctx, item.ServerID, callerTenant)
	if err != nil {
		return err
	}
	item.TenantID = server.TenantID
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	if err := preparePrompt(item); err != nil {
		return err
	}
	if err := s.store.CreatePrompt(ctx, item); err != nil {
		return err
	}
	return recordChange(ctx, s.auditor, "mcp_prompt.create", "mcp_prompt", item.ID, item.TenantID, nil, item)
}

func (s *MCPService) UpdatePrompt(ctx context.Context, incoming *model.MCPPrompt, callerTenant string) error {
	prev, err := s.store.GetPrompt(ctx, incoming.ID)
	if err != nil {
		return err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return err
	}
	if incoming.ServerID != "" && incoming.ServerID != prev.ServerID {
		return fmt.Errorf("%w: prompt cannot move to another MCP server", ErrInvalid)
	}
	next := mergeMCPPrompt(prev, incoming)
	if err := preparePrompt(next); err != nil {
		return err
	}
	if err := s.store.UpdatePrompt(ctx, next); err != nil {
		return err
	}
	*incoming = *next
	return recordChange(ctx, s.auditor, "mcp_prompt.update", "mcp_prompt", next.ID, next.TenantID, prev, next)
}

func (s *MCPService) DeletePrompt(ctx context.Context, serverID, promptID, callerTenant string) error {
	prev, err := s.store.GetPrompt(ctx, promptID)
	if err != nil {
		return err
	}
	if prev.ServerID != serverID {
		return ErrForbidden
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return err
	}
	if err := s.store.DeletePrompt(ctx, promptID); err != nil {
		return err
	}
	return recordChange(ctx, s.auditor, "mcp_prompt.delete", "mcp_prompt", prev.ID, prev.TenantID, prev, nil)
}

func (s *MCPService) requireRestAdapterServer(ctx context.Context, serverID, callerTenant string) (*model.MCPServer, error) {
	server, err := s.store.GetServer(ctx, serverID)
	if err != nil {
		return nil, err
	}
	if err := authorize(server.TenantID, callerTenant); err != nil {
		return nil, err
	}
	if server.Mode != mcpModeRestAdapter {
		return nil, fmt.Errorf("%w: resources and prompts can only be attached to a rest_adapter MCP server", ErrInvalid)
	}
	return server, nil
}

func prepareResource(item *model.MCPResource) error {
	item.Name = strings.TrimSpace(item.Name)
	item.URI = strings.TrimSpace(item.URI)
	item.Description = strings.TrimSpace(item.Description)
	item.MIMEType = strings.TrimSpace(item.MIMEType)
	if item.Name == "" {
		return fmt.Errorf("%w: resource name is required", ErrInvalid)
	}
	if item.URI == "" {
		item.URI = "mcp://resource/" + item.Name
	}
	if !mcpResourceURIPattern.MatchString(item.URI) {
		return fmt.Errorf("%w: resource uri must be an absolute URI", ErrInvalid)
	}
	if item.MIMEType == "" {
		item.MIMEType = "text/plain"
	}
	if len(item.Content) > 64*1024 {
		return fmt.Errorf("%w: resource content cannot exceed 64KiB", ErrInvalid)
	}
	return nil
}

func preparePrompt(item *model.MCPPrompt) error {
	item.Name = strings.TrimSpace(item.Name)
	item.Description = strings.TrimSpace(item.Description)
	item.Template = strings.TrimSpace(item.Template)
	if !mcpToolPattern.MatchString(item.Name) {
		return fmt.Errorf("%w: prompt name must match %s", ErrInvalid, mcpToolPattern.String())
	}
	if item.Template == "" {
		return fmt.Errorf("%w: prompt template is required", ErrInvalid)
	}
	if len(item.Template) > 16*1024 {
		return fmt.Errorf("%w: prompt template cannot exceed 16KiB", ErrInvalid)
	}
	seen := map[string]bool{}
	cleaned := make([]model.MCPPromptArgument, 0, len(item.Arguments))
	for _, arg := range item.Arguments {
		arg.Name = strings.TrimSpace(arg.Name)
		arg.Description = strings.TrimSpace(arg.Description)
		if !mcpPromptArgPattern.MatchString(arg.Name) {
			return fmt.Errorf("%w: prompt argument name must match %s", ErrInvalid, mcpPromptArgPattern.String())
		}
		if seen[arg.Name] {
			return fmt.Errorf("%w: duplicate prompt argument %s", ErrInvalid, arg.Name)
		}
		seen[arg.Name] = true
		cleaned = append(cleaned, arg)
	}
	item.Arguments = cleaned
	return nil
}

func mergeMCPResource(prev, incoming *model.MCPResource) *model.MCPResource {
	next := *prev
	if incoming.Name != "" {
		next.Name = incoming.Name
	}
	if incoming.URI != "" {
		next.URI = incoming.URI
	}
	next.Description = incoming.Description
	if incoming.MIMEType != "" {
		next.MIMEType = incoming.MIMEType
	}
	next.Content = incoming.Content
	next.Enabled = incoming.Enabled
	return &next
}

func mergeMCPPrompt(prev, incoming *model.MCPPrompt) *model.MCPPrompt {
	next := *prev
	if incoming.Name != "" {
		next.Name = incoming.Name
	}
	next.Description = incoming.Description
	if incoming.Arguments != nil {
		next.Arguments = incoming.Arguments
	}
	if incoming.Template != "" {
		next.Template = incoming.Template
	}
	next.Enabled = incoming.Enabled
	return &next
}

func (s *MCPService) runtimeResources(ctx context.Context, server *model.MCPServer) ([]model.MCPResource, error) {
	if LiveSync(server.Env) || s.deployed == nil {
		return s.store.ListEnabledResources(ctx, server.ID)
	}
	snap, ok, err := s.deployed.LatestSucceededSnapshot(ctx, server.TenantID, server.Env)
	if err != nil {
		return nil, err
	}
	if !ok || snap == nil {
		return []model.MCPResource{}, nil
	}
	out := make([]model.MCPResource, 0)
	for _, item := range snap.MCPResources {
		if item.ServerID == server.ID && item.Enabled {
			out = append(out, item)
		}
	}
	return out, nil
}

func (s *MCPService) runtimeResourceByURI(ctx context.Context, server *model.MCPServer, uri string) (*model.MCPResource, error) {
	if LiveSync(server.Env) || s.deployed == nil {
		item, err := s.store.GetResourceByURI(ctx, server.ID, uri)
		if err != nil {
			return nil, err
		}
		if !item.Enabled {
			return nil, repository.ErrNotFound
		}
		return item, nil
	}
	items, err := s.runtimeResources(ctx, server)
	if err != nil {
		return nil, err
	}
	for i := range items {
		if items[i].URI == uri {
			copy := items[i]
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (s *MCPService) runtimePrompts(ctx context.Context, server *model.MCPServer) ([]model.MCPPrompt, error) {
	if LiveSync(server.Env) || s.deployed == nil {
		return s.store.ListEnabledPrompts(ctx, server.ID)
	}
	snap, ok, err := s.deployed.LatestSucceededSnapshot(ctx, server.TenantID, server.Env)
	if err != nil {
		return nil, err
	}
	if !ok || snap == nil {
		return []model.MCPPrompt{}, nil
	}
	out := make([]model.MCPPrompt, 0)
	for _, item := range snap.MCPPrompts {
		if item.ServerID == server.ID && item.Enabled {
			out = append(out, item)
		}
	}
	return out, nil
}

func (s *MCPService) runtimePromptByName(ctx context.Context, server *model.MCPServer, name string) (*model.MCPPrompt, error) {
	if LiveSync(server.Env) || s.deployed == nil {
		item, err := s.store.GetPromptByName(ctx, server.ID, name)
		if err != nil {
			return nil, err
		}
		if !item.Enabled {
			return nil, repository.ErrNotFound
		}
		return item, nil
	}
	items, err := s.runtimePrompts(ctx, server)
	if err != nil {
		return nil, err
	}
	for i := range items {
		if items[i].Name == name {
			copy := items[i]
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}
