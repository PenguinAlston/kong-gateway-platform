package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type PluginRepo struct {
	db *DB
}

func NewPluginRepo(db *DB) *PluginRepo {
	return &PluginRepo{db: db}
}

func (r *PluginRepo) Create(ctx context.Context, p *model.Plugin) error {
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now().UTC()
	}
	if p.Config == "" {
		p.Config = "{}"
	}
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO plugins (id, tenant_id, name, plugin_name, service_id, route_id, consumer_id, config, enabled, source, kong_id, environment, status, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9, $10, $11, $12, $13, $14)`,
		p.ID, p.TenantID, p.Name, p.PluginName, nullable(p.ServiceID), nullable(p.RouteID), nullable(p.ConsumerID), p.Config, p.Enabled, p.Source, p.KongID, p.Environment, p.Status, p.CreatedAt)
	return err
}

func (r *PluginRepo) Update(ctx context.Context, p *model.Plugin) error {
	if p.Config == "" {
		p.Config = "{}"
	}
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE plugins
		SET name=$2, plugin_name=$3, service_id=$4, route_id=$5, consumer_id=$6, config=$7::jsonb, enabled=$8, source=$9, kong_id=$10, environment=$11, status=$12
		WHERE id=$1`,
		p.ID, p.Name, p.PluginName, nullable(p.ServiceID), nullable(p.RouteID), nullable(p.ConsumerID), p.Config, p.Enabled, p.Source, p.KongID, p.Environment, p.Status)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *PluginRepo) Delete(ctx context.Context, id string) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM plugins WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *PluginRepo) GetByID(ctx context.Context, id string) (*model.Plugin, error) {
	row := r.db.Pool.QueryRow(ctx, pluginSelect+` WHERE id = $1`, id)
	p, err := scanPlugin(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return p, nil
}

func (r *PluginRepo) List(ctx context.Context, tenantID, env string) ([]model.Plugin, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	return r.list(ctx, tenantID, env, false)
}

// ListAll returns plugins across tenants. Callers must authorize platform-admin access first.
func (r *PluginRepo) ListAll(ctx context.Context, env string) ([]model.Plugin, error) {
	return r.list(ctx, "", env, true)
}

func (r *PluginRepo) list(ctx context.Context, tenantID, env string, allTenants bool) ([]model.Plugin, error) {
	rows, err := r.db.Pool.Query(ctx, pluginSelect+`
		WHERE (
			$3
			OR tenant_id = $1
			OR (service_id IS NULL AND route_id IS NULL AND consumer_id IS NULL)
		) AND ($2 = '' OR environment = $2)
		ORDER BY created_at DESC`, tenantID, env, allTenants)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectPlugins(rows)
}

func (r *PluginRepo) ListByService(ctx context.Context, serviceID string) ([]model.Plugin, error) {
	rows, err := r.db.Pool.Query(ctx, pluginSelect+`
		WHERE service_id = $1 OR route_id IN (SELECT id FROM routes WHERE service_id = $1)
		ORDER BY created_at DESC`, serviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectPlugins(rows)
}

func (r *PluginRepo) ListByRoute(ctx context.Context, routeID string) ([]model.Plugin, error) {
	rows, err := r.db.Pool.Query(ctx, pluginSelect+` WHERE route_id = $1 ORDER BY created_at DESC`, routeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectPlugins(rows)
}

const pluginSelect = `
	SELECT id, tenant_id, name, plugin_name, service_id, route_id, consumer_id, config, enabled, source, kong_id, environment, status, created_at, updated_at
	FROM plugins`

func collectPlugins(rows pgx.Rows) ([]model.Plugin, error) {
	list := make([]model.Plugin, 0)
	for rows.Next() {
		p, err := scanPlugin(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func scanPlugin(row rowScanner) (*model.Plugin, error) {
	var p model.Plugin
	var serviceID, routeID, consumerID *string
	var config []byte
	if err := row.Scan(&p.ID, &p.TenantID, &p.Name, &p.PluginName, &serviceID, &routeID, &consumerID, &config, &p.Enabled, &p.Source, &p.KongID, &p.Environment, &p.Status, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	p.ServiceID = deref(serviceID)
	p.RouteID = deref(routeID)
	p.ConsumerID = deref(consumerID)
	if len(config) == 0 {
		p.Config = "{}"
	} else {
		p.Config = string(config)
	}
	return &p, nil
}
