package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type ServiceRepo struct {
	db *DB
}

func NewServiceRepo(db *DB) *ServiceRepo {
	return &ServiceRepo{db: db}
}

const serviceColumns = `id, tenant_id, name, protocol, host, port, path, status, kong_id, environment, upstream_id, connect_timeout, write_timeout, read_timeout, retries, created_at, updated_at`

func (r *ServiceRepo) Create(ctx context.Context, s *model.Service) error {
	if s.ID == "" {
		s.ID = uuid.NewString()
	}
	if s.CreatedAt.IsZero() {
		s.CreatedAt = time.Now().UTC()
	}
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO services (id, tenant_id, name, protocol, host, port, path, status, kong_id, environment, upstream_id, connect_timeout, write_timeout, read_timeout, retries, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`,
		s.ID, s.TenantID, s.Name, s.Protocol, s.Host, s.Port, s.Path, s.Status, s.KongID, s.Environment, nullable(s.UpstreamID),
		s.ConnectTimeout, s.WriteTimeout, s.ReadTimeout, s.Retries, s.CreatedAt)
	return err
}

func (r *ServiceRepo) Update(ctx context.Context, s *model.Service) error {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE services
		SET name=$2, protocol=$3, host=$4, port=$5, path=$6, status=$7, kong_id=$8, environment=$9, upstream_id=$10,
		    connect_timeout=$11, write_timeout=$12, read_timeout=$13, retries=$14
		WHERE id=$1`,
		s.ID, s.Name, s.Protocol, s.Host, s.Port, s.Path, s.Status, s.KongID, s.Environment, nullable(s.UpstreamID),
		s.ConnectTimeout, s.WriteTimeout, s.ReadTimeout, s.Retries)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ServiceRepo) Delete(ctx context.Context, id string) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM services WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ServiceRepo) GetByID(ctx context.Context, id string) (*model.Service, error) {
	row := r.db.Pool.QueryRow(ctx, `SELECT `+serviceColumns+` FROM services WHERE id = $1`, id)
	s, err := scanService(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return s, nil
}

func (r *ServiceRepo) List(ctx context.Context, tenantID, env string) ([]model.Service, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	return r.list(ctx, tenantID, env, false)
}

// ListAll returns services across tenants. Callers must authorize platform-admin access first.
func (r *ServiceRepo) ListAll(ctx context.Context, env string) ([]model.Service, error) {
	return r.list(ctx, "", env, true)
}

func (r *ServiceRepo) list(ctx context.Context, tenantID, env string, allTenants bool) ([]model.Service, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT `+serviceColumns+`
		FROM services
		WHERE ($3 OR tenant_id = $1) AND ($2 = '' OR environment = $2)
		ORDER BY created_at DESC`, tenantID, env, allTenants)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.Service, 0)
	for rows.Next() {
		s, err := scanService(rows)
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

type rowScanner interface {
	Scan(dest ...any) error
}

func scanService(row rowScanner) (*model.Service, error) {
	var s model.Service
	var upstreamID *string
	if err := row.Scan(
		&s.ID, &s.TenantID, &s.Name, &s.Protocol, &s.Host, &s.Port, &s.Path, &s.Status, &s.KongID, &s.Environment, &upstreamID,
		&s.ConnectTimeout, &s.WriteTimeout, &s.ReadTimeout, &s.Retries, &s.CreatedAt, &s.UpdatedAt,
	); err != nil {
		return nil, err
	}
	s.UpstreamID = deref(upstreamID)
	return &s, nil
}
