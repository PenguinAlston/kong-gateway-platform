package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type RouteRepo struct {
	db *DB
}

func NewRouteRepo(db *DB) *RouteRepo {
	return &RouteRepo{db: db}
}

func (r *RouteRepo) Create(ctx context.Context, rt *model.Route) error {
	if rt.ID == "" {
		rt.ID = uuid.NewString()
	}
	if rt.CreatedAt.IsZero() {
		rt.CreatedAt = time.Now().UTC()
	}
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO routes (id, tenant_id, service_id, name, paths, methods, status, kong_id, environment, strip_path, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		rt.ID, rt.TenantID, rt.ServiceID, rt.Name, rt.Paths, rt.Methods, rt.Status, rt.KongID, rt.Environment, rt.StripPath, rt.CreatedAt)
	return err
}

func (r *RouteRepo) Update(ctx context.Context, rt *model.Route) error {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE routes
		SET service_id=$2, name=$3, paths=$4, methods=$5, status=$6, kong_id=$7, environment=$8, strip_path=$9
		WHERE id=$1`,
		rt.ID, rt.ServiceID, rt.Name, rt.Paths, rt.Methods, rt.Status, rt.KongID, rt.Environment, rt.StripPath)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *RouteRepo) Delete(ctx context.Context, id string) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM routes WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *RouteRepo) GetByID(ctx context.Context, id string) (*model.Route, error) {
	row := r.db.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, service_id, name, paths, methods, status, kong_id, environment, strip_path, created_at, updated_at
		FROM routes WHERE id = $1`, id)
	rt, err := scanRoute(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return rt, nil
}

func (r *RouteRepo) List(ctx context.Context, tenantID, env string) ([]model.Route, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	return r.list(ctx, tenantID, env, false)
}

// ListAll returns routes across tenants. Callers must authorize platform-admin access first.
func (r *RouteRepo) ListAll(ctx context.Context, env string) ([]model.Route, error) {
	return r.list(ctx, "", env, true)
}

func (r *RouteRepo) list(ctx context.Context, tenantID, env string, allTenants bool) ([]model.Route, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT id, tenant_id, service_id, name, paths, methods, status, kong_id, environment, strip_path, created_at, updated_at
		FROM routes
		WHERE ($3 OR tenant_id = $1) AND ($2 = '' OR environment = $2)
		ORDER BY created_at DESC`, tenantID, env, allTenants)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectRoutes(rows)
}

func (r *RouteRepo) Count(ctx context.Context, tenantID string) (int, error) {
	var n int
	err := r.db.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM routes WHERE tenant_id = $1`, tenantID).Scan(&n)
	return n, err
}

func (r *RouteRepo) GetByKongID(ctx context.Context, kongID string) (*model.Route, error) {
	row := r.db.Pool.QueryRow(ctx, `
		SELECT id, tenant_id, service_id, name, paths, methods, status, kong_id, environment, strip_path, created_at, updated_at
		FROM routes WHERE kong_id = $1`, kongID)
	rt, err := scanRoute(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return rt, nil
}

func (r *RouteRepo) ListByService(ctx context.Context, serviceID string) ([]model.Route, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT id, tenant_id, service_id, name, paths, methods, status, kong_id, environment, strip_path, created_at, updated_at
		FROM routes WHERE service_id = $1 ORDER BY created_at DESC`, serviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectRoutes(rows)
}

func collectRoutes(rows pgx.Rows) ([]model.Route, error) {
	list := make([]model.Route, 0)
	for rows.Next() {
		rt, err := scanRoute(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *rt)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func scanRoute(row rowScanner) (*model.Route, error) {
	var rt model.Route
	if err := row.Scan(&rt.ID, &rt.TenantID, &rt.ServiceID, &rt.Name, &rt.Paths, &rt.Methods, &rt.Status, &rt.KongID, &rt.Environment, &rt.StripPath, &rt.CreatedAt, &rt.UpdatedAt); err != nil {
		return nil, err
	}
	return &rt, nil
}
