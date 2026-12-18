package repository

import (
	"context"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type UsageRepo struct {
	db *DB
}

func NewUsageRepo(db *DB) *UsageRepo {
	return &UsageRepo{db: db}
}

func (r *UsageRepo) Increment(ctx context.Context, tenantID, routeID string, failed bool, latencyMs int64) error {
	errors := 0
	if failed {
		errors = 1
	}
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO usage_stats (tenant_id, route_id, stat_date, request_count, error_count, total_latency_ms)
		VALUES ($1, $2, CURRENT_DATE, 1, $3, $4)
		ON CONFLICT (tenant_id, route_id, stat_date)
		DO UPDATE SET request_count = usage_stats.request_count + 1,
			error_count = usage_stats.error_count + EXCLUDED.error_count,
			total_latency_ms = usage_stats.total_latency_ms + EXCLUDED.total_latency_ms`,
		tenantID, routeID, errors, latencyMs)
	return err
}

func (r *UsageRepo) Series(ctx context.Context, tenantID string, days int) ([]model.UsagePoint, error) {
	if days <= 0 {
		days = 7
	}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT stat_date, COALESCE(SUM(request_count), 0), COALESCE(SUM(error_count), 0), COALESCE(SUM(total_latency_ms), 0)
		FROM usage_stats
		WHERE ($1 = '' OR tenant_id = $1) AND stat_date >= CURRENT_DATE - $2::int
		GROUP BY stat_date
		ORDER BY stat_date`, tenantID, days-1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byDate := map[string]model.UsagePoint{}
	for rows.Next() {
		var day time.Time
		var requests, errors, latency int64
		if err := rows.Scan(&day, &requests, &errors, &latency); err != nil {
			return nil, err
		}
		avg := int64(0)
		if requests > 0 {
			avg = latency / requests
		}
		key := day.Format("2006-01-02")
		byDate[key] = model.UsagePoint{Date: key, RequestCount: requests, ErrorCount: errors, AvgLatencyMs: avg}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]model.UsagePoint, 0, days)
	for i := days - 1; i >= 0; i-- {
		key := time.Now().UTC().AddDate(0, 0, -i).Format("2006-01-02")
		point, ok := byDate[key]
		if !ok {
			point = model.UsagePoint{Date: key}
		}
		out = append(out, point)
	}
	return out, nil
}

func (r *UsageRepo) Today(ctx context.Context, tenantID string) (requests, errors, latency int64, err error) {
	err = r.db.Pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(request_count), 0), COALESCE(SUM(error_count), 0), COALESCE(SUM(total_latency_ms), 0)
		FROM usage_stats
		WHERE ($1 = '' OR tenant_id = $1) AND stat_date = CURRENT_DATE`, tenantID).Scan(&requests, &errors, &latency)
	return requests, errors, latency, err
}

func (r *UsageRepo) Counts(ctx context.Context, tenantID string) (model.DashboardCounts, error) {
	var counts model.DashboardCounts
	queries := []struct {
		sql  string
		dest *int
	}{
		{`SELECT COUNT(*) FROM tenants WHERE ($1 = '' OR id = $1)`, &counts.TenantCount},
		{`SELECT COUNT(*) FROM services WHERE ($1 = '' OR tenant_id = $1)`, &counts.ServiceCount},
		{`SELECT COUNT(*) FROM routes WHERE ($1 = '' OR tenant_id = $1)`, &counts.RouteCount},
		{`SELECT COUNT(*) FROM credentials WHERE ($1 = '' OR tenant_id = $1)`, &counts.CredentialCount},
		{`SELECT COUNT(*) FROM plugins WHERE ($1 = '' OR tenant_id = $1)`, &counts.PluginCount},
	}
	for _, query := range queries {
		if err := r.db.Pool.QueryRow(ctx, query.sql, tenantID).Scan(query.dest); err != nil {
			return model.DashboardCounts{}, err
		}
	}
	return counts, nil
}
