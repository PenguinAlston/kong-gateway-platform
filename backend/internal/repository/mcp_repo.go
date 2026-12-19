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

type MCPRepo struct {
	db *DB
}

func NewMCPRepo(db *DB) *MCPRepo {
	return &MCPRepo{db: db}
}

func (r *MCPRepo) CreateServer(ctx context.Context, s *model.MCPServer) error {
	if s.ID == "" {
		s.ID = uuid.NewString()
	}
	if s.CreatedAt.IsZero() {
		s.CreatedAt = time.Now().UTC()
	}
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO mcp_servers (
			id, tenant_id, env, name, slug, description, mode, transport, upstream_url, gateway_path,
			auth_type, rate_limit_rpm, read_timeout_ms, write_timeout_ms, connect_timeout_ms,
			kong_service_id, kong_route_id, kong_auth_plugin_id, kong_rate_plugin_id, kong_transform_plugin_id,
			status, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22)`,
		s.ID, s.TenantID, s.Env, s.Name, s.Slug, s.Description, s.Mode, s.Transport, s.UpstreamURL, s.GatewayPath,
		s.AuthType, s.RateLimitRPM, s.ReadTimeoutMs, s.WriteTimeoutMs, s.ConnectTimeoutMs,
		s.KongServiceID, s.KongRouteID, s.KongAuthPluginID, s.KongRatePluginID, s.KongTransformPluginID,
		s.Status, s.CreatedAt)
	return err
}

func (r *MCPRepo) UpdateServer(ctx context.Context, s *model.MCPServer) error {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE mcp_servers SET
			env=$2, name=$3, slug=$4, description=$5, mode=$6, transport=$7, upstream_url=$8, gateway_path=$9,
			auth_type=$10, rate_limit_rpm=$11, read_timeout_ms=$12, write_timeout_ms=$13, connect_timeout_ms=$14,
			kong_service_id=$15, kong_route_id=$16, kong_auth_plugin_id=$17, kong_rate_plugin_id=$18,
			kong_transform_plugin_id=$19, status=$20
		WHERE id=$1`,
		s.ID, s.Env, s.Name, s.Slug, s.Description, s.Mode, s.Transport, s.UpstreamURL, s.GatewayPath,
		s.AuthType, s.RateLimitRPM, s.ReadTimeoutMs, s.WriteTimeoutMs, s.ConnectTimeoutMs,
		s.KongServiceID, s.KongRouteID, s.KongAuthPluginID, s.KongRatePluginID, s.KongTransformPluginID, s.Status)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *MCPRepo) DeleteServer(ctx context.Context, id string) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM mcp_servers WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *MCPRepo) GetServer(ctx context.Context, id string) (*model.MCPServer, error) {
	row := r.db.Pool.QueryRow(ctx, mcpServerSelect+` WHERE id = $1`, id)
	s, err := scanMCPServer(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return s, nil
}

func (r *MCPRepo) ListServers(ctx context.Context, tenantID, env string) ([]model.MCPServer, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	return r.listServers(ctx, tenantID, env, false)
}

func (r *MCPRepo) ListAllServers(ctx context.Context, env string) ([]model.MCPServer, error) {
	return r.listServers(ctx, "", env, true)
}

func (r *MCPRepo) listServers(ctx context.Context, tenantID, env string, allTenants bool) ([]model.MCPServer, error) {
	rows, err := r.db.Pool.Query(ctx, mcpServerSelect+`
		WHERE ($3 OR tenant_id = $1) AND ($2 = '' OR env = $2)
		ORDER BY created_at DESC`, tenantID, env, allTenants)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.MCPServer, 0)
	for rows.Next() {
		s, err := scanMCPServer(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func (r *MCPRepo) CreateTool(ctx context.Context, t *model.MCPTool) error {
	if t.ID == "" {
		t.ID = uuid.NewString()
	}
	if t.CreatedAt.IsZero() {
		t.CreatedAt = time.Now().UTC()
	}
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO mcp_tools (
			id, tenant_id, server_id, service_id, route_id, name, description, http_method, path_template,
			input_schema, param_mapping, timeout_ms, enabled, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
		t.ID, t.TenantID, t.ServerID, nullable(t.ServiceID), nullable(t.RouteID), t.Name, t.Description,
		t.HTTPMethod, t.PathTemplate, jsonOrEmpty(t.InputSchema, `{"type":"object","properties":{}}`),
		jsonOrEmpty(t.ParamMapping, `{}`), t.TimeoutMs, t.Enabled, t.CreatedAt)
	return err
}

func (r *MCPRepo) UpdateTool(ctx context.Context, t *model.MCPTool) error {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE mcp_tools SET
			service_id=$2, route_id=$3, name=$4, description=$5, http_method=$6, path_template=$7,
			input_schema=$8, param_mapping=$9, timeout_ms=$10, enabled=$11
		WHERE id=$1`,
		t.ID, nullable(t.ServiceID), nullable(t.RouteID), t.Name, t.Description, t.HTTPMethod, t.PathTemplate,
		jsonOrEmpty(t.InputSchema, `{"type":"object","properties":{}}`), jsonOrEmpty(t.ParamMapping, `{}`),
		t.TimeoutMs, t.Enabled)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *MCPRepo) DeleteTool(ctx context.Context, id string) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM mcp_tools WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *MCPRepo) GetTool(ctx context.Context, id string) (*model.MCPTool, error) {
	row := r.db.Pool.QueryRow(ctx, mcpToolSelect+` WHERE id = $1`, id)
	t, err := scanMCPTool(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return t, nil
}

func (r *MCPRepo) ListTools(ctx context.Context, tenantID, serverID string) ([]model.MCPTool, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	rows, err := r.db.Pool.Query(ctx, mcpToolSelect+`
		WHERE tenant_id = $1 AND server_id = $2
		ORDER BY created_at DESC`, tenantID, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMCPTools(rows)
}

func (r *MCPRepo) ListEnabledTools(ctx context.Context, serverID string) ([]model.MCPTool, error) {
	rows, err := r.db.Pool.Query(ctx, mcpToolSelect+`
		WHERE server_id = $1 AND enabled = TRUE
		ORDER BY name ASC`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMCPTools(rows)
}

func (r *MCPRepo) GetToolByName(ctx context.Context, serverID, name string) (*model.MCPTool, error) {
	row := r.db.Pool.QueryRow(ctx, mcpToolSelect+` WHERE server_id = $1 AND name = $2`, serverID, name)
	t, err := scanMCPTool(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return t, nil
}

const mcpServerSelect = `
	SELECT id, tenant_id, env, name, slug, description, mode, transport, upstream_url, gateway_path,
		auth_type, rate_limit_rpm, read_timeout_ms, write_timeout_ms, connect_timeout_ms,
		kong_service_id, kong_route_id, kong_auth_plugin_id, kong_rate_plugin_id, kong_transform_plugin_id,
		status, created_at, updated_at
	FROM mcp_servers`

const mcpToolSelect = `
	SELECT id, tenant_id, server_id, service_id, route_id, name, description, http_method, path_template,
		input_schema, param_mapping, timeout_ms, enabled, created_at, updated_at
	FROM mcp_tools`

func scanMCPServer(row rowScanner) (*model.MCPServer, error) {
	var s model.MCPServer
	if err := row.Scan(
		&s.ID, &s.TenantID, &s.Env, &s.Name, &s.Slug, &s.Description, &s.Mode, &s.Transport, &s.UpstreamURL, &s.GatewayPath,
		&s.AuthType, &s.RateLimitRPM, &s.ReadTimeoutMs, &s.WriteTimeoutMs, &s.ConnectTimeoutMs,
		&s.KongServiceID, &s.KongRouteID, &s.KongAuthPluginID, &s.KongRatePluginID, &s.KongTransformPluginID,
		&s.Status, &s.CreatedAt, &s.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &s, nil
}

func scanMCPTools(rows pgx.Rows) ([]model.MCPTool, error) {
	list := make([]model.MCPTool, 0)
	for rows.Next() {
		t, err := scanMCPTool(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func scanMCPTool(row rowScanner) (*model.MCPTool, error) {
	var t model.MCPTool
	var serviceID, routeID *string
	var schema, mapping []byte
	if err := row.Scan(
		&t.ID, &t.TenantID, &t.ServerID, &serviceID, &routeID, &t.Name, &t.Description, &t.HTTPMethod, &t.PathTemplate,
		&schema, &mapping, &t.TimeoutMs, &t.Enabled, &t.CreatedAt, &t.UpdatedAt,
	); err != nil {
		return nil, err
	}
	t.ServiceID = deref(serviceID)
	t.RouteID = deref(routeID)
	t.InputSchema = json.RawMessage(schema)
	t.ParamMapping = json.RawMessage(mapping)
	return &t, nil
}

func jsonOrEmpty(raw json.RawMessage, fallback string) []byte {
	if len(raw) == 0 {
		return []byte(fallback)
	}
	return raw
}
