package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type ClusterRepo struct {
	db *DB
}

func NewClusterRepo(db *DB) *ClusterRepo {
	return &ClusterRepo{db: db}
}

func (r *ClusterRepo) List(ctx context.Context) ([]model.KongCluster, error) {
	rows, err := r.db.Pool.Query(ctx, clusterSelect+` ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.KongCluster, 0)
	for rows.Next() {
		cluster, err := scanCluster(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *cluster)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func (r *ClusterRepo) Get(ctx context.Context, id string) (*model.KongCluster, error) {
	row := r.db.Pool.QueryRow(ctx, clusterSelect+` WHERE id = $1`, id)
	cluster, err := scanCluster(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return cluster, nil
}

func (r *ClusterRepo) GetDefault(ctx context.Context) (*model.KongCluster, error) {
	row := r.db.Pool.QueryRow(ctx, clusterSelect+` WHERE name = 'default' LIMIT 1`)
	cluster, err := scanCluster(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return cluster, nil
}

func (r *ClusterRepo) Update(ctx context.Context, cluster *model.KongCluster) error {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE kong_clusters
		SET admin_url = $2, proxy_url = $3, status = $4, auth_type = $5, auth_token = $6,
		    auth_username = $7, auth_password = $8, auth_api_key = $9, auth_api_key_header = $10,
		    updated_at = NOW()
		WHERE id = $1`,
		cluster.ID, cluster.AdminURL, cluster.ProxyURL, cluster.Status, cluster.AuthType, cluster.AuthToken,
		cluster.AuthUsername, cluster.AuthPassword, cluster.AuthAPIKey, cluster.AuthAPIKeyHeader)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ClusterRepo) TouchHealth(ctx context.Context, id string, at time.Time) error {
	tag, err := r.db.Pool.Exec(ctx, `UPDATE kong_clusters SET last_health_at = $2 WHERE id = $1`, id, at)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

const clusterSelect = `
	SELECT id, tenant_id, name, admin_url, proxy_url, environment, status, auth_type, auth_token,
	       auth_username, auth_password, auth_api_key, auth_api_key_header, last_health_at, created_at, updated_at
	FROM kong_clusters`

func scanCluster(row rowScanner) (*model.KongCluster, error) {
	var cluster model.KongCluster
	var tenantID *string
	if err := row.Scan(
		&cluster.ID, &tenantID, &cluster.Name, &cluster.AdminURL, &cluster.ProxyURL, &cluster.Environment,
		&cluster.Status, &cluster.AuthType, &cluster.AuthToken, &cluster.AuthUsername, &cluster.AuthPassword,
		&cluster.AuthAPIKey, &cluster.AuthAPIKeyHeader, &cluster.LastHealthAt, &cluster.CreatedAt, &cluster.UpdatedAt,
	); err != nil {
		return nil, err
	}
	cluster.TenantID = deref(tenantID)
	cluster.AuthConfigured = clusterAuthConfigured(cluster)
	return &cluster, nil
}

func clusterAuthConfigured(cluster model.KongCluster) bool {
	if cluster.AuthType != "" && cluster.AuthType != "none" {
		return true
	}
	return cluster.AuthToken != "" || cluster.AuthPassword != "" || cluster.AuthAPIKey != ""
}
