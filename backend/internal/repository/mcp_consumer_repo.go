package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

// MCPConsumerRepo persists MCP client identities and tool grants.
type MCPConsumerRepo struct {
	db *DB
}

func NewMCPConsumerRepo(db *DB) *MCPConsumerRepo {
	return &MCPConsumerRepo{db: db}
}

func (r *MCPConsumerRepo) Create(ctx context.Context, item *model.MCPConsumer) error {
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	if item.CreatedAt.IsZero() {
		item.CreatedAt = now
	}
	if item.UpdatedAt.IsZero() {
		item.UpdatedAt = item.CreatedAt
	}
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO mcp_consumers (id, tenant_id, app_id, name, slug, description, status, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		item.ID, item.TenantID, item.AppID, item.Name, item.Slug, item.Description, item.Status, item.CreatedAt, item.UpdatedAt)
	return err
}

func (r *MCPConsumerRepo) Update(ctx context.Context, item *model.MCPConsumer) error {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE mcp_consumers
		SET name=$2, slug=$3, description=$4, status=$5, app_id=$6
		WHERE id=$1`,
		item.ID, item.Name, item.Slug, item.Description, item.Status, item.AppID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *MCPConsumerRepo) Delete(ctx context.Context, id string) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM mcp_consumers WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *MCPConsumerRepo) GetByID(ctx context.Context, id string) (*model.MCPConsumer, error) {
	row := r.db.Pool.QueryRow(ctx, mcpConsumerSelect+` WHERE c.id = $1`, id)
	item, err := scanMCPConsumer(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return item, nil
}

func (r *MCPConsumerRepo) GetByAppID(ctx context.Context, appID string) (*model.MCPConsumer, error) {
	row := r.db.Pool.QueryRow(ctx, mcpConsumerSelect+` WHERE c.app_id = $1`, appID)
	item, err := scanMCPConsumer(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return item, nil
}

func (r *MCPConsumerRepo) List(ctx context.Context, tenantID string) ([]model.MCPConsumer, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	return r.list(ctx, tenantID, false)
}

func (r *MCPConsumerRepo) ListAll(ctx context.Context) ([]model.MCPConsumer, error) {
	return r.list(ctx, "", true)
}

func (r *MCPConsumerRepo) list(ctx context.Context, tenantID string, allTenants bool) ([]model.MCPConsumer, error) {
	rows, err := r.db.Pool.Query(ctx, mcpConsumerSelect+`
		WHERE ($2 OR c.tenant_id = $1)
		ORDER BY c.created_at DESC`, tenantID, allTenants)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.MCPConsumer, 0)
	for rows.Next() {
		item, err := scanMCPConsumer(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func (r *MCPConsumerRepo) ListGrants(ctx context.Context, tenantID, consumerID, serverID string) ([]model.MCPToolGrant, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	rows, err := r.db.Pool.Query(ctx, mcpGrantSelect+`
		WHERE g.tenant_id = $1 AND ($2 = '' OR g.consumer_id = $2) AND ($3 = '' OR g.server_id = $3)
		ORDER BY t.name ASC, g.created_at ASC`, tenantID, consumerID, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMCPGrants(rows)
}

func (r *MCPConsumerRepo) ListGrantsByConsumerServer(ctx context.Context, consumerID, serverID string) ([]model.MCPToolGrant, error) {
	rows, err := r.db.Pool.Query(ctx, mcpGrantSelect+`
		WHERE g.consumer_id = $1 AND g.server_id = $2
		ORDER BY t.name ASC`, consumerID, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMCPGrants(rows)
}

func (r *MCPConsumerRepo) ReplaceGrants(ctx context.Context, tenantID, consumerID, serverID string, grants []model.MCPToolGrant) (err error) {
	if err := requireTenant(tenantID); err != nil {
		return err
	}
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
			err = rbErr
		}
	}()
	if _, err = tx.Exec(ctx, `
		DELETE FROM mcp_tool_grants
		WHERE tenant_id = $1 AND consumer_id = $2 AND server_id = $3`, tenantID, consumerID, serverID); err != nil {
		return err
	}
	now := time.Now().UTC()
	for i := range grants {
		item := grants[i]
		if item.ID == "" {
			item.ID = uuid.NewString()
		}
		if item.CreatedAt.IsZero() {
			item.CreatedAt = now
		}
		if _, err = tx.Exec(ctx, `
			INSERT INTO mcp_tool_grants (id, tenant_id, consumer_id, server_id, tool_id, created_at)
			VALUES ($1,$2,$3,$4,$5,$6)`,
			item.ID, tenantID, consumerID, serverID, item.ToolID, item.CreatedAt); err != nil {
			return err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	committed = true
	return nil
}

const mcpConsumerSelect = `
	SELECT c.id, c.tenant_id, c.app_id, COALESCE(a.name, ''), c.name, c.slug, c.description, c.status,
		COALESCE(a.kong_username, ''), c.created_at, c.updated_at
	FROM mcp_consumers c
	LEFT JOIN consumer_apps a ON a.id = c.app_id`

const mcpGrantSelect = `
	SELECT g.id, g.tenant_id, g.consumer_id, COALESCE(c.name, ''), g.server_id, g.tool_id, COALESCE(t.name, ''), g.created_at
	FROM mcp_tool_grants g
	LEFT JOIN mcp_consumers c ON c.id = g.consumer_id
	LEFT JOIN mcp_tools t ON t.id = g.tool_id`

func scanMCPConsumer(row rowScanner) (*model.MCPConsumer, error) {
	var item model.MCPConsumer
	if err := row.Scan(
		&item.ID, &item.TenantID, &item.AppID, &item.AppName, &item.Name, &item.Slug, &item.Description, &item.Status,
		&item.KongUsername, &item.CreatedAt, &item.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &item, nil
}

func scanMCPGrants(rows pgx.Rows) ([]model.MCPToolGrant, error) {
	list := make([]model.MCPToolGrant, 0)
	for rows.Next() {
		var item model.MCPToolGrant
		if err := rows.Scan(
			&item.ID, &item.TenantID, &item.ConsumerID, &item.ConsumerName, &item.ServerID, &item.ToolID, &item.ToolName, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}
