package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type TenantRepo struct {
	db *DB
}

func NewTenantRepo(db *DB) *TenantRepo {
	return &TenantRepo{db: db}
}

func (r *TenantRepo) Create(ctx context.Context, t *model.Tenant) error {
	t.ID = uuid.NewString()
	t.CreatedAt = time.Now()
	if t.Status == "" {
		t.Status = "active"
	}
	_, err := r.db.Pool.Exec(ctx,
		`INSERT INTO tenants (id, name, code, status, plan, quota_routes, quota_qps, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		t.ID, t.Name, t.Code, t.Status, t.Plan, t.QuotaRoutes, t.QuotaQPS, t.CreatedAt)
	return err
}

func (r *TenantRepo) List(ctx context.Context) ([]model.Tenant, error) {
	rows, err := r.db.Pool.Query(ctx,
		`SELECT id, name, code, status, plan, quota_routes, quota_qps, created_at FROM tenants ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tenants []model.Tenant
	for rows.Next() {
		var t model.Tenant
		if err := rows.Scan(&t.ID, &t.Name, &t.Code, &t.Status, &t.Plan, &t.QuotaRoutes, &t.QuotaQPS, &t.CreatedAt); err != nil {
			return nil, err
		}
		tenants = append(tenants, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if tenants == nil {
		tenants = []model.Tenant{}
	}
	return tenants, nil
}

func (r *TenantRepo) UpdateQuota(ctx context.Context, id string, routes, qps int) error {
	tag, err := r.db.Pool.Exec(ctx, `UPDATE tenants SET quota_routes = $2, quota_qps = $3 WHERE id = $1`, id, routes, qps)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *TenantRepo) Delete(ctx context.Context, id string) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *TenantRepo) GetByID(ctx context.Context, id string) (*model.Tenant, error) {
	row := r.db.Pool.QueryRow(ctx,
		`SELECT id, name, code, status, plan, quota_routes, quota_qps, created_at FROM tenants WHERE id = $1`, id)
	var t model.Tenant
	if err := row.Scan(&t.ID, &t.Name, &t.Code, &t.Status, &t.Plan, &t.QuotaRoutes, &t.QuotaQPS, &t.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &t, nil
}
