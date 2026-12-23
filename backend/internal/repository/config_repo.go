package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type ConfigRepo struct {
	db *DB
}

func NewConfigRepo(db *DB) *ConfigRepo {
	return &ConfigRepo{db: db}
}

func (r *ConfigRepo) Create(ctx context.Context, v *model.ConfigVersion) error {
	if v.ID == "" {
		v.ID = uuid.NewString()
	}
	if v.CreatedAt.IsZero() {
		v.CreatedAt = time.Now().UTC()
	}
	if v.ConfigSnapshot == "" {
		v.ConfigSnapshot = "{}"
	}
	if len(v.ResourceKinds) == 0 {
		v.ResourceKinds = append([]string(nil), model.LegacySnapshotResourceKinds...)
	}
	kinds, err := json.Marshal(v.ResourceKinds)
	if err != nil {
		return err
	}
	_, err = r.db.Pool.Exec(ctx, `
		INSERT INTO config_versions (id, tenant_id, cluster_id, environment, version_number, status, config_snapshot, resource_kinds, change_summary, rollback_from, created_by, published_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8::jsonb, $9, $10, $11, $12, $13)`,
		v.ID, v.TenantID, nullable(v.ClusterID), v.Environment, v.VersionNumber, v.Status, v.ConfigSnapshot, string(kinds), v.ChangeSummary, nullable(v.RollbackFrom), nullable(v.CreatedBy), v.PublishedAt, v.CreatedAt)
	return err
}

func (r *ConfigRepo) UpdateStatus(ctx context.Context, id, status string, publishedAt *time.Time) error {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE config_versions SET status = $2, published_at = COALESCE($3, published_at) WHERE id = $1`, id, status, publishedAt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ConfigRepo) Get(ctx context.Context, id string) (*model.ConfigVersion, error) {
	row := r.db.Pool.QueryRow(ctx, configSelect+` WHERE id = $1`, id)
	v, err := scanConfig(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return v, nil
}

func (r *ConfigRepo) List(ctx context.Context, tenantID, env string) ([]model.ConfigVersion, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	return r.list(ctx, tenantID, env, false)
}

// ListAll returns config versions across tenants. Callers must authorize platform-admin access first.
func (r *ConfigRepo) ListAll(ctx context.Context, env string) ([]model.ConfigVersion, error) {
	return r.list(ctx, "", env, true)
}

func (r *ConfigRepo) list(ctx context.Context, tenantID, env string, allTenants bool) ([]model.ConfigVersion, error) {
	rows, err := r.db.Pool.Query(ctx, configSelect+`
		WHERE ($3 OR tenant_id = $1) AND ($2 = '' OR environment = $2)
		ORDER BY created_at DESC`, tenantID, env, allTenants)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.ConfigVersion, 0)
	for rows.Next() {
		v, err := scanConfig(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func (r *ConfigRepo) NextVersion(ctx context.Context, tenantID, env string) (int, error) {
	var n int
	err := r.db.Pool.QueryRow(ctx, `
		SELECT COALESCE(MAX(version_number), 0) + 1
		FROM config_versions WHERE tenant_id = $1 AND environment = $2`, tenantID, env).Scan(&n)
	return n, err
}

func (r *ConfigRepo) DefaultClusterID(ctx context.Context) (string, error) {
	var id string
	err := r.db.Pool.QueryRow(ctx, `SELECT id FROM kong_clusters WHERE name = 'default' LIMIT 1`).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

const configSelect = `
	SELECT id, tenant_id, cluster_id, environment, version_number, status, config_snapshot, resource_kinds, change_summary, rollback_from, created_by, published_at, created_at
	FROM config_versions`

func scanConfig(row rowScanner) (*model.ConfigVersion, error) {
	var v model.ConfigVersion
	var clusterID, rollbackFrom, createdBy *string
	var snapshot, kinds []byte
	if err := row.Scan(&v.ID, &v.TenantID, &clusterID, &v.Environment, &v.VersionNumber, &v.Status, &snapshot, &kinds, &v.ChangeSummary, &rollbackFrom, &createdBy, &v.PublishedAt, &v.CreatedAt); err != nil {
		return nil, err
	}
	v.ClusterID = deref(clusterID)
	v.RollbackFrom = deref(rollbackFrom)
	v.CreatedBy = deref(createdBy)
	if len(snapshot) == 0 {
		v.ConfigSnapshot = "{}"
	} else {
		v.ConfigSnapshot = string(snapshot)
	}
	v.ResourceKinds = decodeResourceKinds(kinds, v.ConfigSnapshot)
	return &v, nil
}

func decodeResourceKinds(raw []byte, snapshot string) []string {
	var kinds []string
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &kinds); err == nil && len(kinds) > 0 {
			return kinds
		}
	}
	var snap model.Snapshot
	if err := json.Unmarshal([]byte(snapshot), &snap); err == nil && len(snap.ResourceKinds) > 0 {
		return snap.ResourceKinds
	}
	return append([]string(nil), model.LegacySnapshotResourceKinds...)
}
