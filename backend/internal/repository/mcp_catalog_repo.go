package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

func (r *MCPRepo) CreateResource(ctx context.Context, item *model.MCPResource) error {
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	if item.CreatedAt.IsZero() {
		item.CreatedAt = time.Now().UTC()
	}
	if item.MIMEType == "" {
		item.MIMEType = "text/plain"
	}
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO mcp_resources (id, tenant_id, server_id, name, uri, description, mime_type, content, enabled, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		item.ID, item.TenantID, item.ServerID, item.Name, item.URI, item.Description, item.MIMEType, item.Content, item.Enabled, item.CreatedAt)
	return err
}

func (r *MCPRepo) UpdateResource(ctx context.Context, item *model.MCPResource) error {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE mcp_resources SET name=$2, uri=$3, description=$4, mime_type=$5, content=$6, enabled=$7
		WHERE id=$1`,
		item.ID, item.Name, item.URI, item.Description, item.MIMEType, item.Content, item.Enabled)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *MCPRepo) DeleteResource(ctx context.Context, id string) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM mcp_resources WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *MCPRepo) GetResource(ctx context.Context, id string) (*model.MCPResource, error) {
	row := r.db.Pool.QueryRow(ctx, mcpResourceSelect+` WHERE id = $1`, id)
	item, err := scanMCPResource(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return item, nil
}

func (r *MCPRepo) ListResources(ctx context.Context, tenantID, serverID string) ([]model.MCPResource, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	rows, err := r.db.Pool.Query(ctx, mcpResourceSelect+`
		WHERE tenant_id = $1 AND server_id = $2
		ORDER BY created_at DESC`, tenantID, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMCPResources(rows)
}

func (r *MCPRepo) ListResourcesByTenantEnv(ctx context.Context, tenantID, env string) ([]model.MCPResource, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT r.id, r.tenant_id, r.server_id, r.name, r.uri, r.description, r.mime_type, r.content, r.enabled, r.created_at, r.updated_at
		FROM mcp_resources r
		JOIN mcp_servers s ON s.id = r.server_id
		WHERE r.tenant_id = $1 AND ($2 = '' OR s.env = $2)
		ORDER BY r.created_at DESC`, tenantID, env)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMCPResources(rows)
}

func (r *MCPRepo) ListEnabledResources(ctx context.Context, serverID string) ([]model.MCPResource, error) {
	rows, err := r.db.Pool.Query(ctx, mcpResourceSelect+`
		WHERE server_id = $1 AND enabled = TRUE
		ORDER BY name ASC`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMCPResources(rows)
}

func (r *MCPRepo) GetResourceByURI(ctx context.Context, serverID, uri string) (*model.MCPResource, error) {
	row := r.db.Pool.QueryRow(ctx, mcpResourceSelect+` WHERE server_id = $1 AND uri = $2`, serverID, uri)
	item, err := scanMCPResource(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return item, nil
}

func (r *MCPRepo) CreatePrompt(ctx context.Context, item *model.MCPPrompt) error {
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	if item.CreatedAt.IsZero() {
		item.CreatedAt = time.Now().UTC()
	}
	args, err := marshalPromptArguments(item.Arguments)
	if err != nil {
		return err
	}
	_, err = r.db.Pool.Exec(ctx, `
		INSERT INTO mcp_prompts (id, tenant_id, server_id, name, description, arguments, template, enabled, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		item.ID, item.TenantID, item.ServerID, item.Name, item.Description, args, item.Template, item.Enabled, item.CreatedAt)
	return err
}

func (r *MCPRepo) UpdatePrompt(ctx context.Context, item *model.MCPPrompt) error {
	args, err := marshalPromptArguments(item.Arguments)
	if err != nil {
		return err
	}
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE mcp_prompts SET name=$2, description=$3, arguments=$4, template=$5, enabled=$6
		WHERE id=$1`,
		item.ID, item.Name, item.Description, args, item.Template, item.Enabled)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *MCPRepo) DeletePrompt(ctx context.Context, id string) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM mcp_prompts WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *MCPRepo) GetPrompt(ctx context.Context, id string) (*model.MCPPrompt, error) {
	row := r.db.Pool.QueryRow(ctx, mcpPromptSelect+` WHERE id = $1`, id)
	item, err := scanMCPPrompt(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return item, nil
}

func (r *MCPRepo) ListPrompts(ctx context.Context, tenantID, serverID string) ([]model.MCPPrompt, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	rows, err := r.db.Pool.Query(ctx, mcpPromptSelect+`
		WHERE tenant_id = $1 AND server_id = $2
		ORDER BY created_at DESC`, tenantID, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMCPPrompts(rows)
}

func (r *MCPRepo) ListPromptsByTenantEnv(ctx context.Context, tenantID, env string) ([]model.MCPPrompt, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT p.id, p.tenant_id, p.server_id, p.name, p.description, p.arguments, p.template, p.enabled, p.created_at, p.updated_at
		FROM mcp_prompts p
		JOIN mcp_servers s ON s.id = p.server_id
		WHERE p.tenant_id = $1 AND ($2 = '' OR s.env = $2)
		ORDER BY p.created_at DESC`, tenantID, env)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMCPPrompts(rows)
}

func (r *MCPRepo) ListEnabledPrompts(ctx context.Context, serverID string) ([]model.MCPPrompt, error) {
	rows, err := r.db.Pool.Query(ctx, mcpPromptSelect+`
		WHERE server_id = $1 AND enabled = TRUE
		ORDER BY name ASC`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMCPPrompts(rows)
}

func (r *MCPRepo) GetPromptByName(ctx context.Context, serverID, name string) (*model.MCPPrompt, error) {
	row := r.db.Pool.QueryRow(ctx, mcpPromptSelect+` WHERE server_id = $1 AND name = $2`, serverID, name)
	item, err := scanMCPPrompt(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return item, nil
}

func (r *MCPRepo) CreateServerUpstream(ctx context.Context, item *model.MCPServerUpstream) error {
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	if item.CreatedAt.IsZero() {
		item.CreatedAt = time.Now().UTC()
	}
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO mcp_server_upstreams (id, tenant_id, server_id, upstream_id, namespace, is_primary, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		item.ID, item.TenantID, item.ServerID, item.UpstreamID, item.Namespace, item.Primary, item.CreatedAt)
	return err
}

func (r *MCPRepo) DeleteServerUpstream(ctx context.Context, id string) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM mcp_server_upstreams WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *MCPRepo) GetServerUpstream(ctx context.Context, id string) (*model.MCPServerUpstream, error) {
	row := r.db.Pool.QueryRow(ctx, mcpServerUpstreamSelect+` WHERE id = $1`, id)
	item, err := scanMCPServerUpstream(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return item, nil
}

func (r *MCPRepo) ListServerUpstreams(ctx context.Context, serverID string) ([]model.MCPServerUpstream, error) {
	rows, err := r.db.Pool.Query(ctx, mcpServerUpstreamSelect+`
		WHERE server_id = $1
		ORDER BY is_primary DESC, created_at ASC`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMCPServerUpstreams(rows)
}

func (r *MCPRepo) ListServerUpstreamsByTenantEnv(ctx context.Context, tenantID, env string) ([]model.MCPServerUpstream, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT b.id, b.tenant_id, b.server_id, b.upstream_id, b.namespace, b.is_primary, b.created_at
		FROM mcp_server_upstreams b
		JOIN mcp_servers s ON s.id = b.server_id
		WHERE b.tenant_id = $1 AND ($2 = '' OR s.env = $2)
		ORDER BY b.created_at ASC`, tenantID, env)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMCPServerUpstreams(rows)
}

func (r *MCPRepo) CountServerUpstreams(ctx context.Context, serverID string) (int, error) {
	var n int
	err := r.db.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM mcp_server_upstreams WHERE server_id = $1`, serverID).Scan(&n)
	return n, err
}

const mcpResourceSelect = `
	SELECT id, tenant_id, server_id, name, uri, description, mime_type, content, enabled, created_at, updated_at
	FROM mcp_resources`

const mcpPromptSelect = `
	SELECT id, tenant_id, server_id, name, description, arguments, template, enabled, created_at, updated_at
	FROM mcp_prompts`

const mcpServerUpstreamSelect = `
	SELECT id, tenant_id, server_id, upstream_id, namespace, is_primary, created_at
	FROM mcp_server_upstreams`

func scanMCPResources(rows pgx.Rows) ([]model.MCPResource, error) {
	list := make([]model.MCPResource, 0)
	for rows.Next() {
		item, err := scanMCPResource(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *item)
	}
	return list, rows.Err()
}

func scanMCPResource(row rowScanner) (*model.MCPResource, error) {
	var item model.MCPResource
	if err := row.Scan(
		&item.ID, &item.TenantID, &item.ServerID, &item.Name, &item.URI, &item.Description,
		&item.MIMEType, &item.Content, &item.Enabled, &item.CreatedAt, &item.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &item, nil
}

func scanMCPPrompts(rows pgx.Rows) ([]model.MCPPrompt, error) {
	list := make([]model.MCPPrompt, 0)
	for rows.Next() {
		item, err := scanMCPPrompt(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *item)
	}
	return list, rows.Err()
}

func scanMCPPrompt(row rowScanner) (*model.MCPPrompt, error) {
	var item model.MCPPrompt
	var raw []byte
	if err := row.Scan(
		&item.ID, &item.TenantID, &item.ServerID, &item.Name, &item.Description, &raw,
		&item.Template, &item.Enabled, &item.CreatedAt, &item.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &item.Arguments); err != nil {
			return nil, err
		}
	}
	if item.Arguments == nil {
		item.Arguments = []model.MCPPromptArgument{}
	}
	return &item, nil
}

func scanMCPServerUpstreams(rows pgx.Rows) ([]model.MCPServerUpstream, error) {
	list := make([]model.MCPServerUpstream, 0)
	for rows.Next() {
		item, err := scanMCPServerUpstream(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *item)
	}
	return list, rows.Err()
}

func scanMCPServerUpstream(row rowScanner) (*model.MCPServerUpstream, error) {
	var item model.MCPServerUpstream
	if err := row.Scan(
		&item.ID, &item.TenantID, &item.ServerID, &item.UpstreamID, &item.Namespace, &item.Primary, &item.CreatedAt,
	); err != nil {
		return nil, err
	}
	return &item, nil
}

func marshalPromptArguments(args []model.MCPPromptArgument) ([]byte, error) {
	if args == nil {
		return []byte("[]"), nil
	}
	return json.Marshal(args)
}
