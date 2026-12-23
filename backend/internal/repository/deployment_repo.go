package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type DeploymentRepo struct {
	db *DB
}

func NewDeploymentRepo(db *DB) *DeploymentRepo {
	return &DeploymentRepo{db: db}
}

func (r *DeploymentRepo) Create(ctx context.Context, d *model.Deployment) error {
	if d.ID == "" {
		d.ID = uuid.NewString()
	}
	if d.CreatedAt.IsZero() {
		d.CreatedAt = time.Now().UTC()
	}
	if d.Status == "" {
		d.Status = model.DeploymentStatusPending
	}
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO deployments (
			id, tenant_id, cluster_id, environment, revision_id, action, status, logs, failure_reason, verify_result,
			created_by, started_at, finished_at, verified_at, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		d.ID, d.TenantID, nullable(d.ClusterID), d.Environment, nullable(d.RevisionID), d.Action, d.Status, d.Logs, d.FailureReason, d.VerifyResult,
		nullable(d.CreatedBy), d.StartedAt, d.FinishedAt, d.VerifiedAt, d.CreatedAt)
	return err
}

func (r *DeploymentRepo) Update(ctx context.Context, d *model.Deployment) error {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE deployments SET
			cluster_id = $2, revision_id = $3, status = $4, logs = $5, failure_reason = $6, verify_result = $7,
			started_at = $8, finished_at = $9, verified_at = $10
		WHERE id = $1`,
		d.ID, nullable(d.ClusterID), nullable(d.RevisionID), d.Status, d.Logs, d.FailureReason, d.VerifyResult, d.StartedAt, d.FinishedAt, d.VerifiedAt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *DeploymentRepo) Get(ctx context.Context, id string) (*model.Deployment, error) {
	row := r.db.Pool.QueryRow(ctx, deploymentSelect+` WHERE id = $1`, id)
	d, err := scanDeployment(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return d, nil
}

func (r *DeploymentRepo) List(ctx context.Context, tenantID, env string) ([]model.Deployment, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	return r.list(ctx, tenantID, env, false)
}

// ListAll returns deployments across tenants. Callers must authorize platform-admin access first.
func (r *DeploymentRepo) ListAll(ctx context.Context, env string) ([]model.Deployment, error) {
	return r.list(ctx, "", env, true)
}

func (r *DeploymentRepo) list(ctx context.Context, tenantID, env string, allTenants bool) ([]model.Deployment, error) {
	rows, err := r.db.Pool.Query(ctx, deploymentSelect+`
		WHERE ($3 OR tenant_id = $1) AND ($2 = '' OR environment = $2)
		ORDER BY created_at DESC`, tenantID, env, allTenants)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.Deployment, 0)
	for rows.Next() {
		d, err := scanDeployment(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

const deploymentSelect = `
	SELECT id, tenant_id, cluster_id, environment, revision_id, action, status, logs, failure_reason, verify_result,
		created_by, started_at, finished_at, verified_at, created_at
	FROM deployments`

func scanDeployment(row rowScanner) (*model.Deployment, error) {
	var d model.Deployment
	var clusterID, revisionID, createdBy *string
	if err := row.Scan(
		&d.ID, &d.TenantID, &clusterID, &d.Environment, &revisionID, &d.Action, &d.Status, &d.Logs, &d.FailureReason, &d.VerifyResult,
		&createdBy, &d.StartedAt, &d.FinishedAt, &d.VerifiedAt, &d.CreatedAt,
	); err != nil {
		return nil, err
	}
	d.ClusterID = deref(clusterID)
	d.RevisionID = deref(revisionID)
	d.CreatedBy = deref(createdBy)
	return &d, nil
}
