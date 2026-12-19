package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type UserRepo struct {
	db *DB
}

func NewUserRepo(db *DB) *UserRepo {
	return &UserRepo{db: db}
}

func (r *UserRepo) FindByUsername(ctx context.Context, username string) (*model.User, error) {
	row := r.db.Pool.QueryRow(ctx,
		`SELECT id, username, password_hash, role, tenant_id, status, created_at
		 FROM users WHERE username = $1`, username)
	var u model.User
	if err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.TenantID, &u.Status, &u.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &u, nil
}

func (r *UserRepo) FindByID(ctx context.Context, id string) (*model.User, error) {
	row := r.db.Pool.QueryRow(ctx,
		`SELECT id, username, password_hash, role, tenant_id, status, created_at
		 FROM users WHERE id = $1`, id)
	var u model.User
	if err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.TenantID, &u.Status, &u.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &u, nil
}

func (r *UserRepo) Create(ctx context.Context, u *model.User) error {
	u.ID = uuid.NewString()
	u.CreatedAt = time.Now()
	_, err := r.db.Pool.Exec(ctx,
		`INSERT INTO users (id, username, password_hash, role, tenant_id, status, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		u.ID, u.Username, u.PasswordHash, u.Role, u.TenantID, u.Status, u.CreatedAt)
	return err
}

func (r *UserRepo) List(ctx context.Context, tenantID string) ([]model.User, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	return r.list(ctx, tenantID, false)
}

// ListAll returns users across tenants. Callers must authorize platform-admin access first.
func (r *UserRepo) ListAll(ctx context.Context) ([]model.User, error) {
	return r.list(ctx, "", true)
}

func (r *UserRepo) list(ctx context.Context, tenantID string, allTenants bool) ([]model.User, error) {
	rows, err := r.db.Pool.Query(ctx,
		`SELECT id, username, role, tenant_id, status, created_at
		 FROM users
		 WHERE ($2 OR tenant_id = $1)
		 ORDER BY created_at DESC`, tenantID, allTenants)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []model.User
	for rows.Next() {
		var u model.User
		if err := rows.Scan(&u.ID, &u.Username, &u.Role, &u.TenantID, &u.Status, &u.CreatedAt); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if users == nil {
		users = []model.User{}
	}
	return users, nil
}

func (r *UserRepo) ListByTenant(ctx context.Context, tenantID string) ([]model.User, error) {
	return r.List(ctx, tenantID)
}
