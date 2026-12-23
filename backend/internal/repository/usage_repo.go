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
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	return r.series(ctx, tenantID, false, days)
}

// SeriesAll returns usage across tenants for platform-admin dashboards.
func (r *UsageRepo) SeriesAll(ctx context.Context, days int) ([]model.UsagePoint, error) {
	return r.series(ctx, "", true, days)
}

func (r *UsageRepo) series(ctx context.Context, tenantID string, allTenants bool, days int) ([]model.UsagePoint, error) {
	if days <= 0 {
		days = 7
	}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT stat_date, COALESCE(SUM(request_count), 0), COALESCE(SUM(error_count), 0), COALESCE(SUM(total_latency_ms), 0)
		FROM usage_stats
		WHERE ($3 OR tenant_id = $1) AND stat_date >= CURRENT_DATE - $2::int
		GROUP BY stat_date
		ORDER BY stat_date`, tenantID, days-1, allTenants)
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
	if err = requireTenant(tenantID); err != nil {
		return 0, 0, 0, err
	}
	err = r.db.Pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(request_count), 0), COALESCE(SUM(error_count), 0), COALESCE(SUM(total_latency_ms), 0)
		FROM usage_stats
		WHERE tenant_id = $1 AND stat_date = CURRENT_DATE`, tenantID).Scan(&requests, &errors, &latency)
	return requests, errors, latency, err
}

func (r *UsageRepo) Counts(ctx context.Context, tenantID string) (model.DashboardCounts, error) {
	if err := requireTenant(tenantID); err != nil {
		return model.DashboardCounts{}, err
	}
	return r.counts(ctx, tenantID, false)
}

// CountsAll returns dashboard counts across tenants for platform-admin views.
func (r *UsageRepo) CountsAll(ctx context.Context) (model.DashboardCounts, error) {
	return r.counts(ctx, "", true)
}

func (r *UsageRepo) counts(ctx context.Context, tenantID string, allTenants bool) (model.DashboardCounts, error) {
	var counts model.DashboardCounts
	queries := []struct {
		sql  string
		dest *int
	}{
		{`SELECT COUNT(*) FROM tenants WHERE ($2 OR id = $1)`, &counts.TenantCount},
		{`SELECT COUNT(*) FROM services WHERE ($2 OR tenant_id = $1)`, &counts.ServiceCount},
		{`SELECT COUNT(*) FROM routes WHERE ($2 OR tenant_id = $1)`, &counts.RouteCount},
		{`SELECT COUNT(*) FROM credentials WHERE ($2 OR tenant_id = $1)`, &counts.CredentialCount},
		{`SELECT COUNT(*) FROM plugins WHERE ($2 OR tenant_id = $1)`, &counts.PluginCount},
	}
	for _, query := range queries {
		if err := r.db.Pool.QueryRow(ctx, query.sql, tenantID, allTenants).Scan(query.dest); err != nil {
			return model.DashboardCounts{}, err
		}
	}
	return counts, nil
}

func (r *UsageRepo) Breakdown(ctx context.Context, tenantID string, days int) (routes []model.UsageBreakdown, services []model.UsageBreakdown, err error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, nil, err
	}
	return r.breakdown(ctx, tenantID, false, days)
}

// BreakdownAll returns usage breakdowns across tenants for platform-admin dashboards.
func (r *UsageRepo) BreakdownAll(ctx context.Context, days int) ([]model.UsageBreakdown, []model.UsageBreakdown, error) {
	return r.breakdown(ctx, "", true, days)
}

func (r *UsageRepo) breakdown(ctx context.Context, tenantID string, allTenants bool, days int) (routes []model.UsageBreakdown, services []model.UsageBreakdown, err error) {
	if days <= 0 {
		days = 7
	}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT COALESCE(u.route_id, ''),
			COALESCE(r.name, ''),
			COALESCE(r.service_id, ''),
			COALESCE(s.name, ''),
			COALESCE(SUM(u.request_count), 0),
			COALESCE(SUM(u.error_count), 0),
			COALESCE(SUM(u.total_latency_ms), 0)
		FROM usage_stats u
		LEFT JOIN routes r ON r.id = u.route_id
		LEFT JOIN services s ON s.id = r.service_id
		WHERE ($3 OR u.tenant_id = $1) AND u.stat_date >= CURRENT_DATE - $2::int
		GROUP BY u.route_id, r.name, r.service_id, s.name
		ORDER BY SUM(u.request_count) DESC`, tenantID, days-1, allTenants)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	routes = make([]model.UsageBreakdown, 0)
	for rows.Next() {
		var row model.UsageBreakdown
		var requests, errors, latency int64
		if err := rows.Scan(&row.RouteID, &row.RouteName, &row.ServiceID, &row.ServiceName, &requests, &errors, &latency); err != nil {
			return nil, nil, err
		}
		row.RequestCount = requests
		row.ErrorCount = errors
		if requests > 0 {
			row.AvgLatencyMs = latency / requests
		}
		routes = append(routes, row)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return routes, RollupServices(routes), nil
}

func (r *UsageRepo) IncrementMCP(ctx context.Context, tenantID, serverID string, failed bool, latencyMs int64) error {
	errors := 0
	if failed {
		errors = 1
	}
	_, err := r.db.Pool.Exec(ctx, `
		INSERT INTO mcp_usage_stats (tenant_id, mcp_server_id, stat_date, request_count, error_count, total_latency_ms)
		VALUES ($1, $2, CURRENT_DATE, 1, $3, $4)
		ON CONFLICT (tenant_id, mcp_server_id, stat_date)
		DO UPDATE SET request_count = mcp_usage_stats.request_count + 1,
			error_count = mcp_usage_stats.error_count + EXCLUDED.error_count,
			total_latency_ms = mcp_usage_stats.total_latency_ms + EXCLUDED.total_latency_ms`,
		tenantID, serverID, errors, latencyMs)
	return err
}

func (r *UsageRepo) MCPSeries(ctx context.Context, tenantID string, days int) ([]model.UsagePoint, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	return r.mcpSeries(ctx, tenantID, false, days)
}

// MCPSeriesAll returns MCP usage across tenants for platform-admin dashboards.
func (r *UsageRepo) MCPSeriesAll(ctx context.Context, days int) ([]model.UsagePoint, error) {
	return r.mcpSeries(ctx, "", true, days)
}

func (r *UsageRepo) mcpSeries(ctx context.Context, tenantID string, allTenants bool, days int) ([]model.UsagePoint, error) {
	if days <= 0 {
		days = 7
	}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT stat_date, COALESCE(SUM(request_count), 0), COALESCE(SUM(error_count), 0), COALESCE(SUM(total_latency_ms), 0)
		FROM mcp_usage_stats
		WHERE ($3 OR tenant_id = $1) AND stat_date >= CURRENT_DATE - $2::int
		GROUP BY stat_date
		ORDER BY stat_date`, tenantID, days-1, allTenants)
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

func (r *UsageRepo) MCPBreakdown(ctx context.Context, tenantID string, days int) ([]model.MCPUsageBreakdown, error) {
	if err := requireTenant(tenantID); err != nil {
		return nil, err
	}
	return r.mcpBreakdown(ctx, tenantID, false, days)
}

// MCPBreakdownAll returns MCP usage by server across tenants for platform-admin dashboards.
func (r *UsageRepo) MCPBreakdownAll(ctx context.Context, days int) ([]model.MCPUsageBreakdown, error) {
	return r.mcpBreakdown(ctx, "", true, days)
}

func (r *UsageRepo) mcpBreakdown(ctx context.Context, tenantID string, allTenants bool, days int) ([]model.MCPUsageBreakdown, error) {
	if days <= 0 {
		days = 7
	}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT COALESCE(u.mcp_server_id, ''),
			COALESCE(s.name, ''),
			COALESCE(SUM(u.request_count), 0),
			COALESCE(SUM(u.error_count), 0),
			COALESCE(SUM(u.total_latency_ms), 0)
		FROM mcp_usage_stats u
		LEFT JOIN mcp_servers s ON s.id = u.mcp_server_id
		WHERE ($3 OR u.tenant_id = $1) AND u.stat_date >= CURRENT_DATE - $2::int
		GROUP BY u.mcp_server_id, s.name
		ORDER BY SUM(u.request_count) DESC`, tenantID, days-1, allTenants)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.MCPUsageBreakdown, 0)
	for rows.Next() {
		var row model.MCPUsageBreakdown
		var requests, errors, latency int64
		if err := rows.Scan(&row.MCPServerID, &row.MCPServerName, &requests, &errors, &latency); err != nil {
			return nil, err
		}
		row.RequestCount = requests
		row.ErrorCount = errors
		if requests > 0 {
			row.AvgLatencyMs = latency / requests
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// ExportREST returns daily REST usage rows for a date range.
func (r *UsageRepo) ExportREST(ctx context.Context, tenantID string, allTenants bool, from, to time.Time) ([]model.UsageExportRow, error) {
	if !allTenants {
		if err := requireTenant(tenantID); err != nil {
			return nil, err
		}
	}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT u.tenant_id, u.stat_date, COALESCE(u.route_id, ''), COALESCE(rt.name, ''),
			COALESCE(SUM(u.request_count), 0), COALESCE(SUM(u.error_count), 0), COALESCE(SUM(u.total_latency_ms), 0)
		FROM usage_stats u
		LEFT JOIN routes rt ON rt.id = u.route_id
		WHERE ($4 OR u.tenant_id = $1) AND u.stat_date >= $2 AND u.stat_date <= $3
		GROUP BY u.tenant_id, u.stat_date, u.route_id, rt.name
		ORDER BY u.stat_date, u.tenant_id, rt.name`, tenantID, from, to, allTenants)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.UsageExportRow, 0)
	for rows.Next() {
		var row model.UsageExportRow
		var day time.Time
		if err := rows.Scan(&row.TenantID, &day, &row.ResourceID, &row.ResourceName, &row.RequestCount, &row.ErrorCount, &row.TotalLatencyMs); err != nil {
			return nil, err
		}
		row.Kind = "rest"
		row.Date = day.Format("2006-01-02")
		out = append(out, row)
	}
	return out, rows.Err()
}

// ExportMCP returns daily MCP usage rows for a date range.
func (r *UsageRepo) ExportMCP(ctx context.Context, tenantID string, allTenants bool, from, to time.Time) ([]model.UsageExportRow, error) {
	if !allTenants {
		if err := requireTenant(tenantID); err != nil {
			return nil, err
		}
	}
	rows, err := r.db.Pool.Query(ctx, `
		SELECT u.tenant_id, u.stat_date, COALESCE(u.mcp_server_id, ''), COALESCE(s.name, ''),
			COALESCE(SUM(u.request_count), 0), COALESCE(SUM(u.error_count), 0), COALESCE(SUM(u.total_latency_ms), 0)
		FROM mcp_usage_stats u
		LEFT JOIN mcp_servers s ON s.id = u.mcp_server_id
		WHERE ($4 OR u.tenant_id = $1) AND u.stat_date >= $2 AND u.stat_date <= $3
		GROUP BY u.tenant_id, u.stat_date, u.mcp_server_id, s.name
		ORDER BY u.stat_date, u.tenant_id, s.name`, tenantID, from, to, allTenants)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.UsageExportRow, 0)
	for rows.Next() {
		var row model.UsageExportRow
		var day time.Time
		if err := rows.Scan(&row.TenantID, &day, &row.ResourceID, &row.ResourceName, &row.RequestCount, &row.ErrorCount, &row.TotalLatencyMs); err != nil {
			return nil, err
		}
		row.Kind = "mcp"
		row.Date = day.Format("2006-01-02")
		out = append(out, row)
	}
	return out, rows.Err()
}

func RollupServices(routes []model.UsageBreakdown) []model.UsageBreakdown {
	type acc struct {
		row     model.UsageBreakdown
		latency int64
	}
	order := make([]string, 0)
	byID := map[string]*acc{}
	for _, route := range routes {
		key := route.ServiceID
		if key == "" {
			key = route.ServiceName
		}
		item, ok := byID[key]
		if !ok {
			item = &acc{row: model.UsageBreakdown{ServiceID: route.ServiceID, ServiceName: route.ServiceName}}
			byID[key] = item
			order = append(order, key)
		}
		item.row.RequestCount += route.RequestCount
		item.row.ErrorCount += route.ErrorCount
		item.latency += route.AvgLatencyMs * route.RequestCount
	}
	out := make([]model.UsageBreakdown, 0, len(order))
	for _, key := range order {
		item := byID[key]
		if item.row.RequestCount > 0 {
			item.row.AvgLatencyMs = item.latency / item.row.RequestCount
		}
		out = append(out, item.row)
	}
	return out
}
