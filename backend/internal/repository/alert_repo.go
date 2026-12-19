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
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	return r.list(ctx, tenantID, false)
}

// ListAll returns alert rules across tenants. Used by the evaluator and platform-admin listing.
func (r *AlertRepo) ListAll(ctx context.Context) ([]model.AlertRule, error) {
	return r.list(ctx, "", true)
}

func (r *AlertRepo) list(ctx context.Context, tenantID string, allTenants bool) ([]model.AlertRule, error) {
	rows, err := r.db.Pool.Query(ctx, alertSelect+` WHERE ($2 OR tenant_id = $1) ORDER BY created_at DESC`, tenantID, allTenants)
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

func (r *AlertRepo) InsertEvent(ctx context.Context, event *model.AlertEvent) error {
	if event.ID == "" {
		event.ID = uuid.NewString()
	}
	if event.FiredAt.IsZero() {
		event.FiredAt = time.Now().UTC()
	}
	if event.Status == "" {
		event.Status = "firing"
	}
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO alert_events (id, rule_id, tenant_id, rule_name, metric, threshold, value, status, message, fired_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		event.ID, nullable(event.RuleID), event.TenantID, event.RuleName, event.Metric, event.Threshold, event.Value, event.Status, event.Message, event.FiredAt)
	return err
}

func (r *AlertRepo) ListEvents(ctx context.Context, tenantID string, limit, offset int) ([]model.AlertEvent, int, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, 0, err
	}
	return r.listEvents(ctx, tenantID, false, limit, offset)
}

// ListAllEvents returns alert events across tenants for platform-admin listing.
func (r *AlertRepo) ListAllEvents(ctx context.Context, limit, offset int) ([]model.AlertEvent, int, error) {
	return r.listEvents(ctx, "", true, limit, offset)
}

func (r *AlertRepo) listEvents(ctx context.Context, tenantID string, allTenants bool, limit, offset int) ([]model.AlertEvent, int, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	if offset < 0 {
		offset = 0
	}
	var total int
	if err := r.db.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM alert_events WHERE ($2 OR tenant_id = $1)`, tenantID, allTenants).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Pool.Query(ctx, alertEventSelect+`
		WHERE ($4 OR tenant_id = $1)
		ORDER BY fired_at DESC
		LIMIT $2 OFFSET $3`, tenantID, limit, offset, allTenants)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	list, err := collectEvents(rows)
	if err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func (r *AlertRepo) RecentEvents(ctx context.Context, tenantID string, since time.Time, limit int) ([]model.AlertEvent, int, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, 0, err
	}
	return r.recentEvents(ctx, tenantID, false, since, limit)
}

// RecentAllEvents returns recent alert events across tenants for platform-admin dashboards.
func (r *AlertRepo) RecentAllEvents(ctx context.Context, since time.Time, limit int) ([]model.AlertEvent, int, error) {
	return r.recentEvents(ctx, "", true, since, limit)
}

func (r *AlertRepo) recentEvents(ctx context.Context, tenantID string, allTenants bool, since time.Time, limit int) ([]model.AlertEvent, int, error) {
	if limit <= 0 {
		limit = 10
	}
	var total int
	if err := r.db.Pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM alert_events
		WHERE ($3 OR tenant_id = $1) AND fired_at >= $2`, tenantID, since, allTenants).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Pool.Query(ctx, alertEventSelect+`
		WHERE ($4 OR tenant_id = $1) AND fired_at >= $2
		ORDER BY fired_at DESC
		LIMIT $3`, tenantID, since, limit, allTenants)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	list, err := collectEvents(rows)
	if err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func (r *AlertRepo) FiredSince(ctx context.Context, ruleID string, since time.Time) (bool, error) {
	var fired bool
	err := r.db.Pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM alert_events WHERE rule_id = $1 AND fired_at >= $2)`, ruleID, since).Scan(&fired)
	return fired, err
}

const alertEventSelect = `
	SELECT id, COALESCE(rule_id, ''), tenant_id, rule_name, metric, threshold, value, status, message, fired_at
	FROM alert_events`

func collectEvents(rows pgx.Rows) ([]model.AlertEvent, error) {
	list := make([]model.AlertEvent, 0)
	for rows.Next() {
		var event model.AlertEvent
		if err := rows.Scan(&event.ID, &event.RuleID, &event.TenantID, &event.RuleName, &event.Metric, &event.Threshold, &event.Value, &event.Status, &event.Message, &event.FiredAt); err != nil {
			return nil, err
		}
		list = append(list, event)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func scanAlert(row rowScanner) (*model.AlertRule, error) {
	var rule model.AlertRule
	if err := row.Scan(&rule.ID, &rule.TenantID, &rule.Name, &rule.Metric, &rule.Threshold, &rule.WindowMinutes, &rule.WebhookURL, &rule.Enabled, &rule.CreatedAt, &rule.UpdatedAt); err != nil {
		return nil, err
	}
	return &rule, nil
}
