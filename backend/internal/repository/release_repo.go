package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type ReleaseRepo struct {
	db *DB
}

func NewReleaseRepo(db *DB) *ReleaseRepo {
	return &ReleaseRepo{db: db}
}

func (r *ReleaseRepo) GetPlatformPolicy(ctx context.Context) (*model.ReleasePolicy, error) {
	row := r.db.Pool.QueryRow(ctx, releasePolicySelect+` WHERE tenant_id IS NULL`)
	policy, err := scanReleasePolicy(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	policy.Source = "platform"
	return policy, nil
}

func (r *ReleaseRepo) GetTenantPolicy(ctx context.Context, tenantID string) (*model.ReleasePolicy, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	row := r.db.Pool.QueryRow(ctx, releasePolicySelect+` WHERE tenant_id = $1`, tenantID)
	policy, err := scanReleasePolicy(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	policy.Source = "tenant"
	return policy, nil
}

func (r *ReleaseRepo) UpsertPolicy(ctx context.Context, policy *model.ReleasePolicy) error {
	now := time.Now().UTC()
	policy.UpdatedAt = now
	if policy.TenantID == "" {
		if policy.ID == "" {
			policy.ID = model.PlatformPolicyID
		}
		existing, err := r.GetPlatformPolicy(ctx)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if existing != nil {
			policy.ID = existing.ID
			policy.CreatedAt = existing.CreatedAt
			_, err := r.db.Pool.Exec(ctx, `
				UPDATE release_policies SET require_prod_approval = $2, updated_by = $3, updated_at = $4
				WHERE id = $1`, policy.ID, policy.RequireProdApproval, nullable(policy.UpdatedBy), policy.UpdatedAt)
			return err
		}
		if policy.CreatedAt.IsZero() {
			policy.CreatedAt = now
		}
		_, err = r.db.Pool.Exec(ctx, `
			INSERT INTO release_policies (id, tenant_id, require_prod_approval, updated_by, created_at, updated_at)
			VALUES ($1, NULL, $2, $3, $4, $5)`,
			policy.ID, policy.RequireProdApproval, nullable(policy.UpdatedBy), policy.CreatedAt, policy.UpdatedAt)
		return err
	}
	existing, err := r.GetTenantPolicy(ctx, policy.TenantID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	if existing != nil {
		policy.ID = existing.ID
		policy.CreatedAt = existing.CreatedAt
		_, err := r.db.Pool.Exec(ctx, `
			UPDATE release_policies SET require_prod_approval = $2, updated_by = $3, updated_at = $4
			WHERE id = $1`, policy.ID, policy.RequireProdApproval, nullable(policy.UpdatedBy), policy.UpdatedAt)
		return err
	}
	if policy.ID == "" {
		policy.ID = uuid.NewString()
	}
	if policy.CreatedAt.IsZero() {
		policy.CreatedAt = now
	}
	_, err = r.db.Pool.Exec(ctx, `
		INSERT INTO release_policies (id, tenant_id, require_prod_approval, updated_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		policy.ID, policy.TenantID, policy.RequireProdApproval, nullable(policy.UpdatedBy), policy.CreatedAt, policy.UpdatedAt)
	return err
}

func (r *ReleaseRepo) CreateApproval(ctx context.Context, item *model.ReleaseApproval) error {
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	if item.CreatedAt.IsZero() {
		item.CreatedAt = time.Now().UTC()
	}
	if item.Status == "" {
		item.Status = model.ApprovalStatusPending
	}
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO release_approvals (
			id, tenant_id, environment, status, desired_hash, requested_by, decided_by, reason, created_at, decided_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		item.ID, item.TenantID, item.Environment, item.Status, item.DesiredHash, item.RequestedBy,
		nullable(item.DecidedBy), item.Reason, item.CreatedAt, item.DecidedAt)
	return err
}

func (r *ReleaseRepo) UpdateApproval(ctx context.Context, item *model.ReleaseApproval) error {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE release_approvals SET
			status = $2, decided_by = $3, reason = $4, decided_at = $5
		WHERE id = $1`,
		item.ID, item.Status, nullable(item.DecidedBy), item.Reason, item.DecidedAt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *ReleaseRepo) GetApproval(ctx context.Context, id string) (*model.ReleaseApproval, error) {
	row := r.db.Pool.QueryRow(ctx, releaseApprovalSelect+` WHERE id = $1`, id)
	item, err := scanReleaseApproval(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return item, nil
}

func (r *ReleaseRepo) ListApprovals(ctx context.Context, tenantID, env string) ([]model.ReleaseApproval, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	rows, err := r.db.Pool.Query(ctx, releaseApprovalSelect+`
		WHERE tenant_id = $1 AND ($2 = '' OR environment = $2)
		ORDER BY created_at DESC`, tenantID, env)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.ReleaseApproval, 0)
	for rows.Next() {
		item, err := scanReleaseApproval(rows)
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

const releasePolicySelect = `
	SELECT id, tenant_id, require_prod_approval, updated_by, created_at, updated_at
	FROM release_policies`

const releaseApprovalSelect = `
	SELECT id, tenant_id, environment, status, desired_hash, requested_by, decided_by, reason, created_at, decided_at
	FROM release_approvals`

func scanReleasePolicy(row rowScanner) (*model.ReleasePolicy, error) {
	var policy model.ReleasePolicy
	var tenantID, updatedBy *string
	if err := row.Scan(&policy.ID, &tenantID, &policy.RequireProdApproval, &updatedBy, &policy.CreatedAt, &policy.UpdatedAt); err != nil {
		return nil, err
	}
	policy.TenantID = deref(tenantID)
	policy.UpdatedBy = deref(updatedBy)
	return &policy, nil
}

func scanReleaseApproval(row rowScanner) (*model.ReleaseApproval, error) {
	var item model.ReleaseApproval
	var decidedBy *string
	if err := row.Scan(
		&item.ID, &item.TenantID, &item.Environment, &item.Status, &item.DesiredHash, &item.RequestedBy,
		&decidedBy, &item.Reason, &item.CreatedAt, &item.DecidedAt,
	); err != nil {
		return nil, err
	}
	item.DecidedBy = deref(decidedBy)
	return &item, nil
}
