package repository

import (
	"context"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/google/uuid"
)

type RouteRepo struct {
	db *DB
}

func NewRouteRepo(db *DB) *RouteRepo {
	return &RouteRepo{db: db}
}

func (r *RouteRepo) Create(ctx context.Context, rt *model.Route) error {
	rt.ID = uuid.NewString()
	rt.CreatedAt = time.Now()
	_, err := r.db.Pool.Exec(ctx,
		`INSERT INTO routes (id, tenant_id, service_id, name, paths, methods, status, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		rt.ID, rt.TenantID, rt.ServiceID, rt.Name, rt.Paths, rt.Methods, rt.Status, rt.CreatedAt)
	return err
}

func (r *RouteRepo) ListByTenant(ctx context.Context, tenantID string) ([]model.Route, error) {
	rows, err := r.db.Pool.Query(ctx,
		`SELECT id, tenant_id, service_id, name, paths, methods, status, created_at
		 FROM routes WHERE tenant_id = $1 ORDER BY created_at DESC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []model.Route
	for rows.Next() {
		var rt model.Route
		if err := rows.Scan(&rt.ID, &rt.TenantID, &rt.ServiceID, &rt.Name, &rt.Paths, &rt.Methods, &rt.Status, &rt.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, rt)
	}
	return list, nil
}

func (r *RouteRepo) GetByID(ctx context.Context, id string) (*model.Route, error) {
	row := r.db.Pool.QueryRow(ctx,
		`SELECT id, tenant_id, service_id, name, paths, methods, status, created_at FROM routes WHERE id = $1`, id)
	var rt model.Route
	if err := row.Scan(&rt.ID, &rt.TenantID, &rt.ServiceID, &rt.Name, &rt.Paths, &rt.Methods, &rt.Status, &rt.CreatedAt); err != nil {
		return nil, err
	}
	return &rt, nil
}

func (r *RouteRepo) Update(ctx context.Context, rt *model.Route) error {
	_, err := r.db.Pool.Exec(ctx,
		`UPDATE routes SET service_id=$2, name=$3, paths=$4, methods=$5, status=$6 WHERE id=$1`,
		rt.ID, rt.ServiceID, rt.Name, rt.Paths, rt.Methods, rt.Status)
	return err
}

func (r *RouteRepo) Delete(ctx context.Context, id string) error {
	_, err := r.db.Pool.Exec(ctx, `DELETE FROM routes WHERE id = $1`, id)
	return err
}
