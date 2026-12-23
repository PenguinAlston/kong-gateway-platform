package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type RequestLogRepo struct {
	db *DB
}

func NewRequestLogRepo(db *DB) *RequestLogRepo {
	return &RequestLogRepo{db: db}
}

func (r *RequestLogRepo) Insert(ctx context.Context, entry *model.RequestLog) error {
	if entry.ID == "" {
		entry.ID = uuid.NewString()
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now().UTC()
	}
	headers := entry.RequestHeaders
	if headers == nil {
		headers = map[string]string{}
	}
	raw, err := json.Marshal(headers)
	if err != nil {
		return err
	}
	_, err = r.db.Pool.Exec(ctx, `
		INSERT INTO request_logs (
			id, tenant_id, kind, route_id, route_name, mcp_server_id, mcp_server_name,
			method, path, status, latency_ms, client_ip, request_id, request_headers, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14::jsonb,$15)`,
		entry.ID, entry.TenantID, entry.Kind, entry.RouteID, entry.RouteName, entry.MCPServerID, entry.MCPServerName,
		entry.Method, entry.Path, entry.Status, entry.LatencyMs, entry.ClientIP, entry.RequestID, string(raw), entry.CreatedAt)
	return err
}

func (r *RequestLogRepo) Page(ctx context.Context, filter model.RequestLogFilter) ([]model.RequestLog, int, error) {
	if !filter.AllTenants {
		if err := requireTenant(filter.TenantID); err != nil {
			return nil, 0, err
		}
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}
	route := strings.TrimSpace(filter.Route)
	kind := strings.TrimSpace(filter.Kind)
	requestID := strings.TrimSpace(filter.RequestID)
	statusSet := filter.Status != nil
	status := 0
	if statusSet {
		status = *filter.Status
	}
	where := `
		WHERE created_at >= NOW() - ($1::int * INTERVAL '1 day')
		  AND ($2 OR tenant_id = $3)
		  AND ($4 = '' OR kind = $4)
		  AND (NOT $5 OR status = $6)
		  AND ($7 = '' OR route_id = $7 OR mcp_server_id = $7
		       OR route_name ILIKE '%' || $7 || '%'
		       OR mcp_server_name ILIKE '%' || $7 || '%'
		       OR path ILIKE '%' || $7 || '%')
		  AND ($8 = '' OR request_id = $8)`
	var total int
	if err := r.db.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM request_logs`+where,
		model.RequestLogRetentionDays, filter.AllTenants, filter.TenantID, kind, statusSet, status, route, requestID,
	).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT id, tenant_id, kind, route_id, route_name, mcp_server_id, mcp_server_name,
			method, path, status, latency_ms, client_ip, request_id, request_headers, created_at
		FROM request_logs`+where+`
		ORDER BY created_at DESC
		LIMIT $9 OFFSET $10`,
		model.RequestLogRetentionDays, filter.AllTenants, filter.TenantID, kind, statusSet, status, route, requestID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	list := make([]model.RequestLog, 0)
	for rows.Next() {
		var entry model.RequestLog
		var raw []byte
		if err := rows.Scan(
			&entry.ID, &entry.TenantID, &entry.Kind, &entry.RouteID, &entry.RouteName, &entry.MCPServerID, &entry.MCPServerName,
			&entry.Method, &entry.Path, &entry.Status, &entry.LatencyMs, &entry.ClientIP, &entry.RequestID, &raw, &entry.CreatedAt,
		); err != nil {
			return nil, 0, err
		}
		entry.RequestHeaders = map[string]string{}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &entry.RequestHeaders); err != nil {
				return nil, 0, fmt.Errorf("decode request headers: %w", err)
			}
		}
		list = append(list, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return list, total, nil
}

func (r *RequestLogRepo) PurgeExpired(ctx context.Context) (int64, error) {
	tag, err := r.db.Pool.Exec(ctx, `
		DELETE FROM request_logs
		WHERE created_at < NOW() - ($1::int * INTERVAL '1 day')`, model.RequestLogRetentionDays)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
