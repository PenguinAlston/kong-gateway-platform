package repository

import (
	"context"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/google/uuid"
)

type CredentialRepo struct {
	db *DB
}

func NewCredentialRepo(db *DB) *CredentialRepo {
	return &CredentialRepo{db: db}
}

func (r *CredentialRepo) Create(ctx context.Context, c *model.Credential) error {
	c.ID = uuid.NewString()
	c.CreatedAt = time.Now()
	_, err := r.db.Pool.Exec(ctx,
		`INSERT INTO credentials (id, tenant_id, type, name, key_hash, consumer_id, scopes, expires_at, status, created_by, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		c.ID, c.TenantID, c.Type, c.Name, c.KeyHash, c.ConsumerID, c.Scopes, c.ExpiresAt, c.Status, c.CreatedBy, c.CreatedAt)
	return err
}

func (r *CredentialRepo) ListByTenant(ctx context.Context, tenantID string) ([]model.Credential, error) {
	rows, err := r.db.Pool.Query(ctx,
		`SELECT id, tenant_id, type, name, consumer_id, scopes, expires_at, status, created_by, created_at, last_used_at
		 FROM credentials WHERE tenant_id = $1 ORDER BY created_at DESC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []model.Credential
	for rows.Next() {
		var c model.Credential
		if err := rows.Scan(&c.ID, &c.TenantID, &c.Type, &c.Name, &c.ConsumerID, &c.Scopes, &c.ExpiresAt, &c.Status, &c.CreatedBy, &c.CreatedAt, &c.LastUsedAt); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, nil
}

func (r *CredentialRepo) Revoke(ctx context.Context, id string) error {
	_, err := r.db.Pool.Exec(ctx, `UPDATE credentials SET status = 'revoked' WHERE id = $1`, id)
	return err
}

func (r *CredentialRepo) GetByID(ctx context.Context, id string) (*model.Credential, error) {
	row := r.db.Pool.QueryRow(ctx,
		`SELECT id, tenant_id, type, name, key_hash, consumer_id, scopes, expires_at, status, created_by, created_at
		 FROM credentials WHERE id = $1`, id)
	var c model.Credential
	if err := row.Scan(&c.ID, &c.TenantID, &c.Type, &c.Name, &c.KeyHash, &c.ConsumerID, &c.Scopes, &c.ExpiresAt, &c.Status, &c.CreatedBy, &c.CreatedAt); err != nil {
		return nil, err
	}
	return &c, nil
}
