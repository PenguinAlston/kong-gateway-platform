package repository

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type AuditRepo struct {
	db *DB
}

func NewAuditRepo(db *DB) *AuditRepo {
	return &AuditRepo{db: db}
}

func (r *AuditRepo) Create(ctx context.Context, entry *model.AuditLog) error {
	if entry.ID == "" {
		entry.ID = uuid.NewString()
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now().UTC()
	}
	before := entry.Before
	if len(before) == 0 {
		before = []byte("null")
	}
	after := entry.After
	if len(after) == 0 {
		after = []byte("null")
	}
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO audit_logs (id, tenant_id, user_id, username, action, resource, resource_type, resource_id, detail, before_data, after_data, ip, user_agent, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb,$11::jsonb,$12,$13,$14)`,
		entry.ID, nullable(entry.TenantID), nullable(entry.UserID), entry.Username, entry.Action, entry.ResourceType, entry.ResourceType, entry.ResourceID, "", string(before), string(after), entry.IP, entry.UserAgent, entry.CreatedAt)
	return err
}

func (r *AuditRepo) List(ctx context.Context, filter model.AuditFilter) ([]model.AuditLog, error) {
	if !filter.AllTenants {
		if err := requireTenant(filter.TenantID); err != nil {
			return nil, err
		}
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 5000 {
		limit = 5000
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT id, COALESCE(tenant_id, ''), COALESCE(user_id, ''), username, action, resource_type, resource_id, before_data, after_data, ip, user_agent, created_at
		FROM audit_logs
		WHERE ($9 OR tenant_id = $1)
		  AND ($2 = '' OR user_id = $2)
		  AND ($3 = '' OR action = $3)
		  AND ($4 = '' OR resource_type = $4)
		  AND ($5::timestamptz IS NULL OR created_at >= $5)
		  AND ($6::timestamptz IS NULL OR created_at <= $6)
		ORDER BY created_at DESC
		LIMIT $7 OFFSET $8`, filter.TenantID, filter.UserID, filter.Action, filter.ResourceType, filter.From, filter.To, limit, offset, filter.AllTenants)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]model.AuditLog, 0)
	for rows.Next() {
		var entry model.AuditLog
		var before, after []byte
		if err := rows.Scan(&entry.ID, &entry.TenantID, &entry.UserID, &entry.Username, &entry.Action, &entry.ResourceType, &entry.ResourceID, &before, &after, &entry.IP, &entry.UserAgent, &entry.CreatedAt); err != nil {
			return nil, err
		}
		entry.Before = before
		entry.After = after
		list = append(list, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func (r *AuditRepo) Count(ctx context.Context, filter model.AuditFilter) (int, error) {
	if !filter.AllTenants {
		if err := requireTenant(filter.TenantID); err != nil {
			return 0, err
		}
	}
	var total int
	err := r.db.Pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM audit_logs
		WHERE ($7 OR tenant_id = $1)
		  AND ($2 = '' OR user_id = $2)
		  AND ($3 = '' OR action = $3)
		  AND ($4 = '' OR resource_type = $4)
		  AND ($5::timestamptz IS NULL OR created_at >= $5)
		  AND ($6::timestamptz IS NULL OR created_at <= $6)`,
		filter.TenantID, filter.UserID, filter.Action, filter.ResourceType, filter.From, filter.To, filter.AllTenants).Scan(&total)
	return total, err
}
