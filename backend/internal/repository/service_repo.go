package repository

import (
	"context"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/google/uuid"
)

type ServiceRepo struct {
	db *DB
}

func NewServiceRepo(db *DB) *ServiceRepo {
	return &ServiceRepo{db: db}
}

func (r *ServiceRepo) Create(ctx context.Context, s *model.Service) error {
	s.ID = uuid.NewString()
	s.CreatedAt = time.Now()
	_, err := r.db.Pool.Exec(ctx,
		`INSERT INTO services (id, tenant_id, name, protocol, host, port, path, status, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		s.ID, s.TenantID, s.Name, s.Protocol, s.Host, s.Port, s.Path, s.Status, s.CreatedAt)
	return err
}

func (r *ServiceRepo) ListByTenant(ctx context.Context, tenantID string) ([]model.Service, error) {
	rows, err := r.db.Pool.Query(ctx,
		`SELECT id, tenant_id, name, protocol, host, port, path, status, created_at
		 FROM services WHERE tenant_id = $1 ORDER BY created_at DESC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []model.Service
	for rows.Next() {
		var s model.Service
		if err := rows.Scan(&s.ID, &s.TenantID, &s.Name, &s.Protocol, &s.Host, &s.Port, &s.Path, &s.Status, &s.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, s)
	}
	return list, nil
}

func (r *ServiceRepo) GetByID(ctx context.Context, id string) (*model.Service, error) {
	row := r.db.Pool.QueryRow(ctx,
		`SELECT id, tenant_id, name, protocol, host, port, path, status, created_at FROM services WHERE id = $1`, id)
	var s model.Service
	if err := row.Scan(&s.ID, &s.TenantID, &s.Name, &s.Protocol, &s.Host, &s.Port, &s.Path, &s.Status, &s.CreatedAt); err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *ServiceRepo) Update(ctx context.Context, s *model.Service) error {
	_, err := r.db.Pool.Exec(ctx,
		`UPDATE services SET name=$2, protocol=$3, host=$4, port=$5, path=$6, status=$7 WHERE id=$1`,
		s.ID, s.Name, s.Protocol, s.Host, s.Port, s.Path, s.Status)
	return err
}

func (r *ServiceRepo) Delete(ctx context.Context, id string) error {
	_, err := r.db.Pool.Exec(ctx, `DELETE FROM services WHERE id = $1`, id)
	return err
}
