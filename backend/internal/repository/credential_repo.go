package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type CredentialRepo struct {
	db *DB
}

func NewCredentialRepo(db *DB) *CredentialRepo {
	return &CredentialRepo{db: db}
}

func (r *CredentialRepo) Create(ctx context.Context, c *model.Credential) error {
	if c.ID == "" {
		c.ID = uuid.NewString()
	}
	if c.CreatedAt.IsZero() {
		c.CreatedAt = time.Now().UTC()
	}
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO credentials (id, tenant_id, app_id, type, name, key_hash, key_prefix, consumer_id, kong_credential_id, secret_hint, scopes, expires_at, status, created_by, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		c.ID, c.TenantID, nullable(c.AppID), c.Type, c.Name, c.KeyHash, c.KeyPrefix, c.ConsumerID, c.KongCredentialID, c.SecretHint, c.Scopes, c.ExpiresAt, c.Status, c.CreatedBy, c.CreatedAt)
	return err
}

func (r *CredentialRepo) Update(ctx context.Context, c *model.Credential) error {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE credentials
		SET type=$2, name=$3, key_hash=$4, key_prefix=$5, consumer_id=$6, kong_credential_id=$7, secret_hint=$8, scopes=$9, expires_at=$10, status=$11, last_used_at=$12, app_id=$13
		WHERE id=$1`,
		c.ID, c.Type, c.Name, c.KeyHash, c.KeyPrefix, c.ConsumerID, c.KongCredentialID, c.SecretHint, c.Scopes, c.ExpiresAt, c.Status, c.LastUsedAt, nullable(c.AppID))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *CredentialRepo) Delete(ctx context.Context, id string) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM credentials WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *CredentialRepo) GetByID(ctx context.Context, id string) (*model.Credential, error) {
	row := r.db.Pool.QueryRow(ctx, credentialSelect+` WHERE c.id = $1`, id)
	c, err := scanCredential(row, true)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return c, nil
}

func (r *CredentialRepo) List(ctx context.Context, tenantID string) ([]model.Credential, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	return r.list(ctx, tenantID, false)
}

// ListAll returns credentials across tenants. Callers must authorize platform-admin access first.
func (r *CredentialRepo) ListAll(ctx context.Context) ([]model.Credential, error) {
	return r.list(ctx, "", true)
}

func (r *CredentialRepo) list(ctx context.Context, tenantID string, allTenants bool) ([]model.Credential, error) {
	rows, err := r.db.Pool.Query(ctx, credentialSelect+`
		WHERE ($2 OR c.tenant_id = $1)
		ORDER BY c.created_at DESC`, tenantID, allTenants)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.Credential, 0)
	for rows.Next() {
		c, err := scanCredential(rows, true)
		if err != nil {
			return nil, err
		}
		c.KeyHash = ""
		list = append(list, *c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func (r *CredentialRepo) ListByTenant(ctx context.Context, tenantID string) ([]model.Credential, error) {
	return r.List(ctx, tenantID)
}

func (r *CredentialRepo) ListActiveAPIKeys(ctx context.Context, tenantID string) ([]model.Credential, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	rows, err := r.db.Pool.Query(ctx, credentialSelect+`
		WHERE c.tenant_id = $1 AND c.status = 'active' AND c.type = 'api_key'
		ORDER BY c.created_at DESC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.Credential, 0)
	for rows.Next() {
		c, err := scanCredential(rows, true)
		if err != nil {
			return nil, err
		}
		list = append(list, *c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func (r *CredentialRepo) CountActiveByApp(ctx context.Context, appID string) (int, error) {
	var n int
	err := r.db.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM credentials WHERE app_id = $1 AND status = 'active'`, appID).Scan(&n)
	return n, err
}

func (r *CredentialRepo) ActiveTypes(ctx context.Context, tenantID string) (map[string]bool, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT DISTINCT type FROM credentials WHERE tenant_id = $1 AND status = 'active'`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var typ string
		if err := rows.Scan(&typ); err != nil {
			return nil, err
		}
		out[typ] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (r *CredentialRepo) Revoke(ctx context.Context, id string) error {
	tag, err := r.db.Pool.Exec(ctx, `UPDATE credentials SET status = 'revoked' WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

const credentialSelect = `
	SELECT c.id, c.tenant_id, COALESCE(c.app_id, ''), COALESCE(a.name, ''), c.type, c.name, c.key_hash, c.key_prefix, c.consumer_id, c.kong_credential_id, c.secret_hint, c.scopes, c.expires_at, c.status, c.created_by, c.created_at, c.updated_at, c.last_used_at
	FROM credentials c
	LEFT JOIN consumer_apps a ON a.id = c.app_id`

func scanCredential(row rowScanner, withHash bool) (*model.Credential, error) {
	var c model.Credential
	if err := row.Scan(&c.ID, &c.TenantID, &c.AppID, &c.AppName, &c.Type, &c.Name, &c.KeyHash, &c.KeyPrefix, &c.ConsumerID, &c.KongCredentialID, &c.SecretHint, &c.Scopes, &c.ExpiresAt, &c.Status, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt, &c.LastUsedAt); err != nil {
		return nil, err
	}
	if !withHash {
		c.KeyHash = ""
	}
	return &c, nil
}
