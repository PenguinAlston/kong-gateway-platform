package service

import (
	"context"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

func (m *memMCP) CreateResource(ctx context.Context, item *model.MCPResource) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if item.ID == "" {
		item.ID = "res-" + item.Name
	}
	m.resources = append(m.resources, *item)
	return nil
}

func (m *memMCP) UpdateResource(ctx context.Context, item *model.MCPResource) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.resources {
		if m.resources[i].ID == item.ID {
			m.resources[i] = *item
			return nil
		}
	}
	return repository.ErrNotFound
}

func (m *memMCP) DeleteResource(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := m.resources[:0]
	found := false
	for _, item := range m.resources {
		if item.ID == id {
			found = true
			continue
		}
		next = append(next, item)
	}
	if !found {
		return repository.ErrNotFound
	}
	m.resources = next
	return nil
}

func (m *memMCP) GetResource(ctx context.Context, id string) (*model.MCPResource, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, item := range m.resources {
		if item.ID == id {
			copy := item
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (m *memMCP) ListResources(ctx context.Context, tenantID, serverID string) ([]model.MCPResource, error) {
	if tenantID == "" {
		return nil, repository.ErrTenantRequired
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.MCPResource, 0)
	for _, item := range m.resources {
		if item.TenantID == tenantID && item.ServerID == serverID {
			out = append(out, item)
		}
	}
	return out, nil
}

func (m *memMCP) ListResourcesByTenantEnv(ctx context.Context, tenantID, env string) ([]model.MCPResource, error) {
	if tenantID == "" {
		return nil, repository.ErrTenantRequired
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	serverEnv := map[string]string{}
	for _, server := range m.servers {
		serverEnv[server.ID] = server.Env
	}
	out := make([]model.MCPResource, 0)
	for _, item := range m.resources {
		if item.TenantID != tenantID {
			continue
		}
		if env != "" && serverEnv[item.ServerID] != env {
			continue
		}
		out = append(out, item)
	}
	return out, nil
}

func (m *memMCP) ListEnabledResources(ctx context.Context, serverID string) ([]model.MCPResource, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.MCPResource, 0)
	for _, item := range m.resources {
		if item.ServerID == serverID && item.Enabled {
			out = append(out, item)
		}
	}
	return out, nil
}

func (m *memMCP) GetResourceByURI(ctx context.Context, serverID, uri string) (*model.MCPResource, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, item := range m.resources {
		if item.ServerID == serverID && item.URI == uri {
			copy := item
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (m *memMCP) CreatePrompt(ctx context.Context, item *model.MCPPrompt) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if item.ID == "" {
		item.ID = "prm-" + item.Name
	}
	m.prompts = append(m.prompts, *item)
	return nil
}

func (m *memMCP) UpdatePrompt(ctx context.Context, item *model.MCPPrompt) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.prompts {
		if m.prompts[i].ID == item.ID {
			m.prompts[i] = *item
			return nil
		}
	}
	return repository.ErrNotFound
}

func (m *memMCP) DeletePrompt(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := m.prompts[:0]
	found := false
	for _, item := range m.prompts {
		if item.ID == id {
			found = true
			continue
		}
		next = append(next, item)
	}
	if !found {
		return repository.ErrNotFound
	}
	m.prompts = next
	return nil
}

func (m *memMCP) GetPrompt(ctx context.Context, id string) (*model.MCPPrompt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, item := range m.prompts {
		if item.ID == id {
			copy := item
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (m *memMCP) ListPrompts(ctx context.Context, tenantID, serverID string) ([]model.MCPPrompt, error) {
	if tenantID == "" {
		return nil, repository.ErrTenantRequired
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.MCPPrompt, 0)
	for _, item := range m.prompts {
		if item.TenantID == tenantID && item.ServerID == serverID {
			out = append(out, item)
		}
	}
	return out, nil
}

func (m *memMCP) ListPromptsByTenantEnv(ctx context.Context, tenantID, env string) ([]model.MCPPrompt, error) {
	if tenantID == "" {
		return nil, repository.ErrTenantRequired
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	serverEnv := map[string]string{}
	for _, server := range m.servers {
		serverEnv[server.ID] = server.Env
	}
	out := make([]model.MCPPrompt, 0)
	for _, item := range m.prompts {
		if item.TenantID != tenantID {
			continue
		}
		if env != "" && serverEnv[item.ServerID] != env {
			continue
		}
		out = append(out, item)
	}
	return out, nil
}

func (m *memMCP) ListEnabledPrompts(ctx context.Context, serverID string) ([]model.MCPPrompt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.MCPPrompt, 0)
	for _, item := range m.prompts {
		if item.ServerID == serverID && item.Enabled {
			out = append(out, item)
		}
	}
	return out, nil
}

func (m *memMCP) GetPromptByName(ctx context.Context, serverID, name string) (*model.MCPPrompt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, item := range m.prompts {
		if item.ServerID == serverID && item.Name == name {
			copy := item
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (m *memMCP) CreateServerUpstream(ctx context.Context, item *model.MCPServerUpstream) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if item.ID == "" {
		item.ID = "bind-" + item.Namespace
	}
	m.bindings = append(m.bindings, *item)
	return nil
}

func (m *memMCP) DeleteServerUpstream(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := m.bindings[:0]
	found := false
	for _, item := range m.bindings {
		if item.ID == id {
			found = true
			continue
		}
		next = append(next, item)
	}
	if !found {
		return repository.ErrNotFound
	}
	m.bindings = next
	return nil
}

func (m *memMCP) GetServerUpstream(ctx context.Context, id string) (*model.MCPServerUpstream, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, item := range m.bindings {
		if item.ID == id {
			copy := item
			return &copy, nil
		}
	}
	return nil, repository.ErrNotFound
}

func (m *memMCP) ListServerUpstreams(ctx context.Context, serverID string) ([]model.MCPServerUpstream, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]model.MCPServerUpstream, 0)
	for _, item := range m.bindings {
		if item.ServerID == serverID {
			out = append(out, item)
		}
	}
	return out, nil
}

func (m *memMCP) ListServerUpstreamsByTenantEnv(ctx context.Context, tenantID, env string) ([]model.MCPServerUpstream, error) {
	if tenantID == "" {
		return nil, repository.ErrTenantRequired
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	serverEnv := map[string]string{}
	for _, server := range m.servers {
		serverEnv[server.ID] = server.Env
	}
	out := make([]model.MCPServerUpstream, 0)
	for _, item := range m.bindings {
		if item.TenantID != tenantID {
			continue
		}
		if env != "" && serverEnv[item.ServerID] != env {
			continue
		}
		out = append(out, item)
	}
	return out, nil
}

func (m *memMCP) CountServerUpstreams(ctx context.Context, serverID string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, item := range m.bindings {
		if item.ServerID == serverID {
			n++
		}
	}
	return n, nil
}
