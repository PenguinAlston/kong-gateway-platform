package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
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
			id, tenant_id, env, name, slug, description, mode, transport, upstream_id, upstream_url, gateway_path,
			auth_type, rate_limit_rpm, read_timeout_ms, write_timeout_ms, connect_timeout_ms,
			kong_service_id, kong_route_id, kong_auth_plugin_id, kong_rate_plugin_id, kong_transform_plugin_id,
			kong_log_plugin_id, tool_auth_mode, status, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25)`,
		s.ID, s.TenantID, s.Env, s.Name, s.Slug, s.Description, s.Mode, s.Transport, nullable(s.UpstreamID), s.UpstreamURL, s.GatewayPath,
		s.AuthType, s.RateLimitRPM, s.ReadTimeoutMs, s.WriteTimeoutMs, s.ConnectTimeoutMs,
		s.KongServiceID, s.KongRouteID, s.KongAuthPluginID, s.KongRatePluginID, s.KongTransformPluginID,
		s.KongLogPluginID, mcpToolAuthMode(s.ToolAuthMode), s.Status, s.CreatedAt)
	return err
}

func (r *MCPRepo) UpdateServer(ctx context.Context, s *model.MCPServer) error {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE mcp_servers SET
			env=$2, name=$3, slug=$4, description=$5, mode=$6, transport=$7, upstream_id=$8, upstream_url=$9, gateway_path=$10,
			auth_type=$11, rate_limit_rpm=$12, read_timeout_ms=$13, write_timeout_ms=$14, connect_timeout_ms=$15,
			kong_service_id=$16, kong_route_id=$17, kong_auth_plugin_id=$18, kong_rate_plugin_id=$19,
			kong_transform_plugin_id=$20, kong_log_plugin_id=$21, tool_auth_mode=$22, status=$23
		WHERE id=$1`,
		s.ID, s.Env, s.Name, s.Slug, s.Description, s.Mode, s.Transport, nullable(s.UpstreamID), s.UpstreamURL, s.GatewayPath,
		s.AuthType, s.RateLimitRPM, s.ReadTimeoutMs, s.WriteTimeoutMs, s.ConnectTimeoutMs,
		s.KongServiceID, s.KongRouteID, s.KongAuthPluginID, s.KongRatePluginID, s.KongTransformPluginID,
		s.KongLogPluginID, mcpToolAuthMode(s.ToolAuthMode), s.Status)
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

// GetServerByKongRouteID finds the MCP Gateway Server that owns a Kong route.
func (r *MCPRepo) GetServerByKongRouteID(ctx context.Context, kongRouteID string) (*model.MCPServer, error) {
	if strings.TrimSpace(kongRouteID) == "" {
		return nil, ErrNotFound
	}
	row := r.db.Pool.QueryRow(ctx, mcpServerSelect+` WHERE kong_route_id = $1`, kongRouteID)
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

func (r *MCPRepo) CreateUpstream(ctx context.Context, u *model.MCPUpstream) error {
	if u.ID == "" {
		u.ID = uuid.NewString()
	}
	if u.CreatedAt.IsZero() {
		u.CreatedAt = time.Now().UTC()
	}
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO mcp_upstreams (id, tenant_id, env, name, mode, url, status, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		u.ID, u.TenantID, u.Env, u.Name, u.Mode, u.URL, u.Status, u.CreatedAt)
	return err
}

func (r *MCPRepo) UpdateUpstream(ctx context.Context, u *model.MCPUpstream) error {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE mcp_upstreams SET env=$2, name=$3, mode=$4, url=$5, status=$6
		WHERE id=$1`,
		u.ID, u.Env, u.Name, u.Mode, u.URL, u.Status)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *MCPRepo) DeleteUpstream(ctx context.Context, id string) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM mcp_upstreams WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *MCPRepo) GetUpstream(ctx context.Context, id string) (*model.MCPUpstream, error) {
	row := r.db.Pool.QueryRow(ctx, mcpUpstreamSelect+` WHERE id = $1`, id)
	u, err := scanMCPUpstream(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return u, nil
}

func (r *MCPRepo) ListUpstreams(ctx context.Context, tenantID, env string) ([]model.MCPUpstream, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	return r.listUpstreams(ctx, tenantID, env, false)
}

func (r *MCPRepo) ListAllUpstreams(ctx context.Context, env string) ([]model.MCPUpstream, error) {
	return r.listUpstreams(ctx, "", env, true)
}

func (r *MCPRepo) listUpstreams(ctx context.Context, tenantID, env string, allTenants bool) ([]model.MCPUpstream, error) {
	rows, err := r.db.Pool.Query(ctx, mcpUpstreamSelect+`
		WHERE ($3 OR tenant_id = $1) AND ($2 = '' OR env = $2)
		ORDER BY created_at DESC`, tenantID, env, allTenants)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.MCPUpstream, 0)
	for rows.Next() {
		u, err := scanMCPUpstream(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *u)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func (r *MCPRepo) CountServersByUpstream(ctx context.Context, upstreamID string) (int, error) {
	var n int
	err := r.db.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM (
			SELECT id FROM mcp_servers WHERE upstream_id = $1
			UNION
			SELECT server_id FROM mcp_server_upstreams WHERE upstream_id = $1
		) refs`, upstreamID).Scan(&n)
	return n, err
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
			id, tenant_id, server_id, upstream_id, service_id, route_id, name, source_name, description, http_method, path_template,
			input_schema, param_mapping, timeout_ms, enabled, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`,
		t.ID, t.TenantID, t.ServerID, nullable(t.UpstreamID), nullable(t.ServiceID), nullable(t.RouteID), t.Name, toolSourceName(t), t.Description,
		t.HTTPMethod, t.PathTemplate, jsonOrEmpty(t.InputSchema, `{"type":"object","properties":{}}`),
		jsonOrEmpty(t.ParamMapping, `{}`), t.TimeoutMs, t.Enabled, t.CreatedAt)
	return err
}

func (r *MCPRepo) UpdateTool(ctx context.Context, t *model.MCPTool) error {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE mcp_tools SET
			upstream_id=$2, service_id=$3, route_id=$4, name=$5, source_name=$6, description=$7, http_method=$8, path_template=$9,
			input_schema=$10, param_mapping=$11, timeout_ms=$12, enabled=$13
		WHERE id=$1`,
		t.ID, nullable(t.UpstreamID), nullable(t.ServiceID), nullable(t.RouteID), t.Name, toolSourceName(t), t.Description, t.HTTPMethod, t.PathTemplate,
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

func (r *MCPRepo) ListToolsByTenantEnv(ctx context.Context, tenantID, env string) ([]model.MCPTool, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT t.id, t.tenant_id, t.server_id, t.upstream_id, t.service_id, t.route_id, t.name, t.source_name, t.description, t.http_method, t.path_template,
			t.input_schema, t.param_mapping, t.timeout_ms, t.enabled, t.created_at, t.updated_at
		FROM mcp_tools t
		JOIN mcp_servers s ON s.id = t.server_id
		WHERE t.tenant_id = $1 AND ($2 = '' OR s.env = $2)
		ORDER BY t.created_at DESC`, tenantID, env)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMCPTools(rows)
}

func (r *MCPRepo) ReplaceEnvironment(ctx context.Context, tenantID, env string, upstreams []model.MCPUpstream, servers []model.MCPServer, tools []model.MCPTool, resources []model.MCPResource, prompts []model.MCPPrompt, bindings []model.MCPServerUpstream) (err error) {
	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if committed {
			return
		}
		if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) && err != nil {
			err = fmt.Errorf("%w; rollback: %v", err, rbErr)
		}
	}()

	savedGrants, err := listEnvToolGrants(ctx, tx, tenantID, env)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `
		DELETE FROM mcp_tools
		WHERE tenant_id = $1 AND server_id IN (SELECT id FROM mcp_servers WHERE tenant_id = $1 AND env = $2)`, tenantID, env); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `
		DELETE FROM mcp_resources
		WHERE tenant_id = $1 AND server_id IN (SELECT id FROM mcp_servers WHERE tenant_id = $1 AND env = $2)`, tenantID, env); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `
		DELETE FROM mcp_prompts
		WHERE tenant_id = $1 AND server_id IN (SELECT id FROM mcp_servers WHERE tenant_id = $1 AND env = $2)`, tenantID, env); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `
		DELETE FROM mcp_server_upstreams
		WHERE tenant_id = $1 AND server_id IN (SELECT id FROM mcp_servers WHERE tenant_id = $1 AND env = $2)`, tenantID, env); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM mcp_servers WHERE tenant_id = $1 AND env = $2`, tenantID, env); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM mcp_upstreams WHERE tenant_id = $1 AND env = $2`, tenantID, env); err != nil {
		return err
	}

	now := time.Now().UTC()
	for i := range upstreams {
		u := upstreams[i]
		if u.CreatedAt.IsZero() {
			u.CreatedAt = now
		}
		if u.Status == "" {
			u.Status = "active"
		}
		if _, err = tx.Exec(ctx, `
			INSERT INTO mcp_upstreams (id, tenant_id, env, name, mode, url, status, created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
			u.ID, tenantID, env, u.Name, u.Mode, u.URL, u.Status, u.CreatedAt); err != nil {
			return err
		}
	}
	for i := range servers {
		s := servers[i]
		if s.CreatedAt.IsZero() {
			s.CreatedAt = now
		}
		if s.Status == "" {
			s.Status = "active"
		}
		if _, err = tx.Exec(ctx, `
			INSERT INTO mcp_servers (
				id, tenant_id, env, name, slug, description, mode, transport, upstream_id, upstream_url, gateway_path,
				auth_type, rate_limit_rpm, read_timeout_ms, write_timeout_ms, connect_timeout_ms,
				kong_service_id, kong_route_id, kong_auth_plugin_id, kong_rate_plugin_id, kong_transform_plugin_id,
				kong_log_plugin_id, tool_auth_mode, status, created_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25)`,
			s.ID, tenantID, env, s.Name, s.Slug, s.Description, s.Mode, s.Transport, nullable(s.UpstreamID), s.UpstreamURL, s.GatewayPath,
			s.AuthType, s.RateLimitRPM, s.ReadTimeoutMs, s.WriteTimeoutMs, s.ConnectTimeoutMs,
			s.KongServiceID, s.KongRouteID, s.KongAuthPluginID, s.KongRatePluginID, s.KongTransformPluginID,
			s.KongLogPluginID, mcpToolAuthMode(s.ToolAuthMode), s.Status, s.CreatedAt); err != nil {
			return err
		}
	}
	for i := range tools {
		t := tools[i]
		if t.CreatedAt.IsZero() {
			t.CreatedAt = now
		}
		if _, err = tx.Exec(ctx, `
			INSERT INTO mcp_tools (
				id, tenant_id, server_id, upstream_id, service_id, route_id, name, source_name, description, http_method, path_template,
				input_schema, param_mapping, timeout_ms, enabled, created_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`,
			t.ID, tenantID, t.ServerID, nullable(t.UpstreamID), nullable(t.ServiceID), nullable(t.RouteID), t.Name, toolSourceName(&t), t.Description,
			t.HTTPMethod, t.PathTemplate, jsonOrEmpty(t.InputSchema, `{"type":"object","properties":{}}`),
			jsonOrEmpty(t.ParamMapping, `{}`), t.TimeoutMs, t.Enabled, t.CreatedAt); err != nil {
			return err
		}
	}
	for i := range resources {
		item := resources[i]
		if item.CreatedAt.IsZero() {
			item.CreatedAt = now
		}
		if item.MIMEType == "" {
			item.MIMEType = "text/plain"
		}
		if _, err = tx.Exec(ctx, `
			INSERT INTO mcp_resources (
				id, tenant_id, server_id, name, uri, description, mime_type, content, enabled, created_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
			item.ID, tenantID, item.ServerID, item.Name, item.URI, item.Description, item.MIMEType, item.Content, item.Enabled, item.CreatedAt); err != nil {
			return err
		}
	}
	for i := range prompts {
		item := prompts[i]
		if item.CreatedAt.IsZero() {
			item.CreatedAt = now
		}
		args, marshalErr := json.Marshal(item.Arguments)
		if marshalErr != nil {
			return marshalErr
		}
		if len(item.Arguments) == 0 {
			args = []byte("[]")
		}
		if _, err = tx.Exec(ctx, `
			INSERT INTO mcp_prompts (
				id, tenant_id, server_id, name, description, arguments, template, enabled, created_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			item.ID, tenantID, item.ServerID, item.Name, item.Description, args, item.Template, item.Enabled, item.CreatedAt); err != nil {
			return err
		}
	}
	for i := range bindings {
		item := bindings[i]
		if item.CreatedAt.IsZero() {
			item.CreatedAt = now
		}
		if _, err = tx.Exec(ctx, `
			INSERT INTO mcp_server_upstreams (
				id, tenant_id, server_id, upstream_id, namespace, is_primary, created_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			item.ID, tenantID, item.ServerID, item.UpstreamID, item.Namespace, item.Primary, item.CreatedAt); err != nil {
			return err
		}
	}
	if err = restoreEnvToolGrants(ctx, tx, tenantID, savedGrants); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	committed = true
	return nil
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
	SELECT id, tenant_id, env, name, slug, description, mode, transport, upstream_id, upstream_url, gateway_path,
		auth_type, rate_limit_rpm, read_timeout_ms, write_timeout_ms, connect_timeout_ms,
		kong_service_id, kong_route_id, kong_auth_plugin_id, kong_rate_plugin_id, kong_transform_plugin_id,
		kong_log_plugin_id, tool_auth_mode, status, created_at, updated_at
	FROM mcp_servers`

const mcpUpstreamSelect = `
	SELECT id, tenant_id, env, name, mode, url, status, created_at, updated_at
	FROM mcp_upstreams`

const mcpToolSelect = `
	SELECT id, tenant_id, server_id, upstream_id, service_id, route_id, name, source_name, description, http_method, path_template,
		input_schema, param_mapping, timeout_ms, enabled, created_at, updated_at
	FROM mcp_tools`

func scanMCPServer(row rowScanner) (*model.MCPServer, error) {
	var s model.MCPServer
	var upstreamID *string
	if err := row.Scan(
		&s.ID, &s.TenantID, &s.Env, &s.Name, &s.Slug, &s.Description, &s.Mode, &s.Transport, &upstreamID, &s.UpstreamURL, &s.GatewayPath,
		&s.AuthType, &s.RateLimitRPM, &s.ReadTimeoutMs, &s.WriteTimeoutMs, &s.ConnectTimeoutMs,
		&s.KongServiceID, &s.KongRouteID, &s.KongAuthPluginID, &s.KongRatePluginID, &s.KongTransformPluginID,
		&s.KongLogPluginID, &s.ToolAuthMode, &s.Status, &s.CreatedAt, &s.UpdatedAt,
	); err != nil {
		return nil, err
	}
	s.UpstreamID = deref(upstreamID)
	s.ToolAuthMode = mcpToolAuthMode(s.ToolAuthMode)
	return &s, nil
}

func mcpToolAuthMode(mode string) string {
	if mode == "deny" {
		return "deny"
	}
	return "allow"
}

func scanMCPUpstream(row rowScanner) (*model.MCPUpstream, error) {
	var u model.MCPUpstream
	if err := row.Scan(
		&u.ID, &u.TenantID, &u.Env, &u.Name, &u.Mode, &u.URL, &u.Status, &u.CreatedAt, &u.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &u, nil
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
	var upstreamID, serviceID, routeID *string
	var schema, mapping []byte
	if err := row.Scan(
		&t.ID, &t.TenantID, &t.ServerID, &upstreamID, &serviceID, &routeID, &t.Name, &t.SourceName, &t.Description, &t.HTTPMethod, &t.PathTemplate,
		&schema, &mapping, &t.TimeoutMs, &t.Enabled, &t.CreatedAt, &t.UpdatedAt,
	); err != nil {
		return nil, err
	}
	t.UpstreamID = deref(upstreamID)
	t.ServiceID = deref(serviceID)
	t.RouteID = deref(routeID)
	if t.SourceName == "" {
		t.SourceName = t.Name
	}
	t.InputSchema = json.RawMessage(schema)
	t.ParamMapping = json.RawMessage(mapping)
	return &t, nil
}

func toolSourceName(t *model.MCPTool) string {
	if t == nil {
		return ""
	}
	if strings.TrimSpace(t.SourceName) != "" {
		return t.SourceName
	}
	return t.Name
}

func jsonOrEmpty(raw json.RawMessage, fallback string) []byte {
	if len(raw) == 0 {
		return []byte(fallback)
	}
	return raw
}

func listEnvToolGrants(ctx context.Context, tx pgx.Tx, tenantID, env string) ([]model.MCPToolGrant, error) {
	rows, err := tx.Query(ctx, `
		SELECT g.id, g.tenant_id, g.consumer_id, g.server_id, g.tool_id, g.created_at
		FROM mcp_tool_grants g
		JOIN mcp_servers s ON s.id = g.server_id
		WHERE g.tenant_id = $1 AND s.env = $2`, tenantID, env)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.MCPToolGrant, 0)
	for rows.Next() {
		var item model.MCPToolGrant
		if err := rows.Scan(&item.ID, &item.TenantID, &item.ConsumerID, &item.ServerID, &item.ToolID, &item.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func restoreEnvToolGrants(ctx context.Context, tx pgx.Tx, tenantID string, grants []model.MCPToolGrant) error {
	for _, grant := range grants {
		if _, err := tx.Exec(ctx, `
			INSERT INTO mcp_tool_grants (id, tenant_id, consumer_id, server_id, tool_id, created_at)
			SELECT $1, $2, $3, $4, $5, $6
			WHERE EXISTS (SELECT 1 FROM mcp_consumers WHERE id = $3 AND tenant_id = $2)
			  AND EXISTS (SELECT 1 FROM mcp_servers WHERE id = $4 AND tenant_id = $2)
			  AND EXISTS (SELECT 1 FROM mcp_tools WHERE id = $5 AND tenant_id = $2)
			ON CONFLICT (consumer_id, tool_id) DO NOTHING`,
			grant.ID, tenantID, grant.ConsumerID, grant.ServerID, grant.ToolID, grant.CreatedAt); err != nil {
			return err
		}
	}
	return nil
}
