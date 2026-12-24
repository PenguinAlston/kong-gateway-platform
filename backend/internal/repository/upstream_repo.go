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

// UpstreamRepo stores Kong Upstream and Target rows.
type UpstreamRepo struct {
	db *DB
}

func NewUpstreamRepo(db *DB) *UpstreamRepo {
	return &UpstreamRepo{db: db}
}

const gatewayUpstreamColumns = `id, tenant_id, name, display_name, description, algorithm, slots, hash_on, hash_on_header, hash_fallback, hash_on_cookie, hash_on_cookie_path, host_header, health_check, connect_timeout, write_timeout, read_timeout, retries, environment, status, kong_id, created_at, updated_at`

const gatewayTargetColumns = `id, tenant_id, upstream_id, name, target, weight, enabled, environment, status, kong_id, last_health_status, last_health_check_at, created_at, updated_at`

func (r *UpstreamRepo) CreateUpstream(ctx context.Context, item *model.GatewayUpstream) error {
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	if item.CreatedAt.IsZero() {
		item.CreatedAt = time.Now().UTC()
	}
	health, err := marshalHealthCheck(item.HealthCheck)
	if err != nil {
		return err
	}
	_, err = r.db.Pool.Exec(ctx, `
		INSERT INTO gateway_upstreams (
			id, tenant_id, name, display_name, description, algorithm, slots, hash_on, hash_on_header, hash_fallback,
			hash_on_cookie, hash_on_cookie_path, host_header, health_check, connect_timeout, write_timeout, read_timeout,
			retries, environment, status, kong_id, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14::jsonb,$15,$16,$17,$18,$19,$20,$21,$22)`,
		item.ID, item.TenantID, item.Name, item.DisplayName, item.Description, item.Algorithm, item.Slots, item.HashOn,
		item.HashOnHeader, item.HashFallback, item.HashOnCookie, item.HashOnCookiePath, item.HostHeader, health,
		item.ConnectTimeout, item.WriteTimeout, item.ReadTimeout, item.Retries, item.Environment, item.Status, item.KongID, item.CreatedAt)
	return err
}

func (r *UpstreamRepo) UpdateUpstream(ctx context.Context, item *model.GatewayUpstream) error {
	health, err := marshalHealthCheck(item.HealthCheck)
	if err != nil {
		return err
	}
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE gateway_upstreams
		SET name=$2, display_name=$3, description=$4, algorithm=$5, slots=$6, hash_on=$7, hash_on_header=$8, hash_fallback=$9,
		    hash_on_cookie=$10, hash_on_cookie_path=$11, host_header=$12, health_check=$13::jsonb, connect_timeout=$14,
		    write_timeout=$15, read_timeout=$16, retries=$17, environment=$18, status=$19, kong_id=$20
		WHERE id=$1`,
		item.ID, item.Name, item.DisplayName, item.Description, item.Algorithm, item.Slots, item.HashOn, item.HashOnHeader,
		item.HashFallback, item.HashOnCookie, item.HashOnCookiePath, item.HostHeader, health, item.ConnectTimeout,
		item.WriteTimeout, item.ReadTimeout, item.Retries, item.Environment, item.Status, item.KongID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *UpstreamRepo) DeleteUpstream(ctx context.Context, id string) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM gateway_upstreams WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *UpstreamRepo) GetUpstream(ctx context.Context, id string) (*model.GatewayUpstream, error) {
	row := r.db.Pool.QueryRow(ctx, `SELECT `+gatewayUpstreamColumns+` FROM gateway_upstreams WHERE id = $1`, id)
	item, err := scanGatewayUpstream(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return item, nil
}

func (r *UpstreamRepo) ListUpstreams(ctx context.Context, tenantID, env string) ([]model.GatewayUpstream, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	return r.listUpstreams(ctx, tenantID, env, false)
}

func (r *UpstreamRepo) ListAllUpstreams(ctx context.Context, env string) ([]model.GatewayUpstream, error) {
	return r.listUpstreams(ctx, "", env, true)
}

func (r *UpstreamRepo) listUpstreams(ctx context.Context, tenantID, env string, allTenants bool) ([]model.GatewayUpstream, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT `+gatewayUpstreamColumns+`
		FROM gateway_upstreams
		WHERE ($3 OR tenant_id = $1) AND ($2 = '' OR environment = $2)
		ORDER BY created_at DESC`, tenantID, env, allTenants)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.GatewayUpstream, 0)
	for rows.Next() {
		item, err := scanGatewayUpstream(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func (r *UpstreamRepo) CountServicesByUpstream(ctx context.Context, upstreamID string) (int, error) {
	var count int
	err := r.db.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM services WHERE upstream_id = $1`, upstreamID).Scan(&count)
	return count, err
}

func (r *UpstreamRepo) CreateTarget(ctx context.Context, item *model.GatewayTarget) error {
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	if item.CreatedAt.IsZero() {
		item.CreatedAt = time.Now().UTC()
	}
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO gateway_targets (
			id, tenant_id, upstream_id, name, target, weight, enabled, environment, status, kong_id,
			last_health_status, last_health_check_at, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		item.ID, item.TenantID, item.UpstreamID, item.Name, item.Target, item.Weight, item.Enabled, item.Environment,
		item.Status, item.KongID, item.LastHealthStatus, item.LastHealthCheckAt, item.CreatedAt)
	return err
}

func (r *UpstreamRepo) UpdateTarget(ctx context.Context, item *model.GatewayTarget) error {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE gateway_targets
		SET name=$2, target=$3, weight=$4, enabled=$5, environment=$6, status=$7, kong_id=$8,
		    last_health_status=$9, last_health_check_at=$10
		WHERE id=$1`,
		item.ID, item.Name, item.Target, item.Weight, item.Enabled, item.Environment, item.Status, item.KongID,
		item.LastHealthStatus, item.LastHealthCheckAt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *UpstreamRepo) DeleteTarget(ctx context.Context, id string) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM gateway_targets WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *UpstreamRepo) GetTarget(ctx context.Context, id string) (*model.GatewayTarget, error) {
	row := r.db.Pool.QueryRow(ctx, `SELECT `+gatewayTargetColumns+` FROM gateway_targets WHERE id = $1`, id)
	item, err := scanGatewayTarget(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return item, nil
}

func (r *UpstreamRepo) ListTargets(ctx context.Context, tenantID, env string) ([]model.GatewayTarget, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	return r.listTargets(ctx, tenantID, env, "", false)
}

func (r *UpstreamRepo) ListAllTargets(ctx context.Context, env string) ([]model.GatewayTarget, error) {
	return r.listTargets(ctx, "", env, "", true)
}

func (r *UpstreamRepo) ListTargetsByUpstream(ctx context.Context, upstreamID string) ([]model.GatewayTarget, error) {
	return r.listTargets(ctx, "", "", upstreamID, true)
}

func (r *UpstreamRepo) listTargets(ctx context.Context, tenantID, env, upstreamID string, allTenants bool) ([]model.GatewayTarget, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT `+gatewayTargetColumns+`
		FROM gateway_targets
		WHERE ($4 OR tenant_id = $1) AND ($2 = '' OR environment = $2) AND ($3 = '' OR upstream_id = $3)
		ORDER BY created_at DESC`, tenantID, env, upstreamID, allTenants)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.GatewayTarget, 0)
	for rows.Next() {
		item, err := scanGatewayTarget(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func scanGatewayUpstream(row rowScanner) (*model.GatewayUpstream, error) {
	var item model.GatewayUpstream
	var health []byte
	if err := row.Scan(
		&item.ID, &item.TenantID, &item.Name, &item.DisplayName, &item.Description, &item.Algorithm, &item.Slots,
		&item.HashOn, &item.HashOnHeader, &item.HashFallback, &item.HashOnCookie, &item.HashOnCookiePath, &item.HostHeader,
		&health, &item.ConnectTimeout, &item.WriteTimeout, &item.ReadTimeout, &item.Retries, &item.Environment, &item.Status,
		&item.KongID, &item.CreatedAt, &item.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if len(health) > 0 && string(health) != "{}" && string(health) != "null" {
		if err := json.Unmarshal(health, &item.HealthCheck); err != nil {
			return nil, err
		}
	}
	return &item, nil
}

func scanGatewayTarget(row rowScanner) (*model.GatewayTarget, error) {
	var item model.GatewayTarget
	if err := row.Scan(
		&item.ID, &item.TenantID, &item.UpstreamID, &item.Name, &item.Target, &item.Weight, &item.Enabled, &item.Environment,
		&item.Status, &item.KongID, &item.LastHealthStatus, &item.LastHealthCheckAt, &item.CreatedAt, &item.UpdatedAt,
	); err != nil {
		return nil, err
	}
	return &item, nil
}

func marshalHealthCheck(item model.GatewayHealthCheck) (string, error) {
	body, err := json.Marshal(item)
	if err != nil {
		return "", err
	}
	return string(body), nil
}
