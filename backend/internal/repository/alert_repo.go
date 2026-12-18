package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type AlertRepo struct {
	db *DB
}

func NewAlertRepo(db *DB) *AlertRepo {
	return &AlertRepo{db: db}
}

func (r *AlertRepo) Create(ctx context.Context, rule *model.AlertRule) error {
	if rule.ID == "" {
		rule.ID = uuid.NewString()
	}
	if rule.CreatedAt.IsZero() {
		rule.CreatedAt = time.Now().UTC()
	}
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO alert_rules (id, tenant_id, name, metric, threshold, window_minutes, webhook_url, enabled, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		rule.ID, rule.TenantID, rule.Name, rule.Metric, rule.Threshold, rule.WindowMinutes, rule.WebhookURL, rule.Enabled, rule.CreatedAt)
	return err
}

func (r *AlertRepo) Update(ctx context.Context, rule *model.AlertRule) error {
	tag, err := r.db.Pool.Exec(ctx, `
		UPDATE alert_rules
		SET name=$2, metric=$3, threshold=$4, window_minutes=$5, webhook_url=$6, enabled=$7
		WHERE id=$1`,
		rule.ID, rule.Name, rule.Metric, rule.Threshold, rule.WindowMinutes, rule.WebhookURL, rule.Enabled)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *AlertRepo) Delete(ctx context.Context, id string) error {
	tag, err := r.db.Pool.Exec(ctx, `DELETE FROM alert_rules WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *AlertRepo) Get(ctx context.Context, id string) (*model.AlertRule, error) {
	row := r.db.Pool.QueryRow(ctx, alertSelect+` WHERE id = $1`, id)
	rule, err := scanAlert(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return rule, nil
}

func (r *AlertRepo) List(ctx context.Context, tenantID string) ([]model.AlertRule, error) {
	rows, err := r.db.Pool.Query(ctx, alertSelect+` WHERE ($1 = '' OR tenant_id = $1) ORDER BY created_at DESC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.AlertRule, 0)
	for rows.Next() {
		rule, err := scanAlert(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *rule)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

const alertSelect = `
	SELECT id, tenant_id, name, metric, threshold, window_minutes, webhook_url, enabled, created_at, updated_at
	FROM alert_rules`

func scanAlert(row rowScanner) (*model.AlertRule, error) {
	var rule model.AlertRule
	if err := row.Scan(&rule.ID, &rule.TenantID, &rule.Name, &rule.Metric, &rule.Threshold, &rule.WindowMinutes, &rule.WebhookURL, &rule.Enabled, &rule.CreatedAt, &rule.UpdatedAt); err != nil {
		return nil, err
	}
	return &rule, nil
}
