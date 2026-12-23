package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/middleware"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func Dashboard(stats *repository.UsageRepo, usage *service.UsageService, alerts *service.AlertService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var counts model.DashboardCounts
		var series []model.UsagePoint
		var mcpSeries []model.UsagePoint
		var routeUsage, serviceUsage []model.UsageBreakdown
		var mcpUsage []model.MCPUsageBreakdown
		if platformAdminGlobal(c) {
			counts, err = stats.CountsAll(requestContext(c))
			if err != nil {
				writeError(c, err)
				return
			}
			series, err = stats.SeriesAll(requestContext(c), 7)
			if err != nil {
				writeError(c, err)
				return
			}
			routeUsage, serviceUsage, err = stats.BreakdownAll(requestContext(c), 7)
			if err != nil {
				writeError(c, err)
				return
			}
			mcpSeries, err = stats.MCPSeriesAll(requestContext(c), 7)
			if err != nil {
				writeError(c, err)
				return
			}
			mcpUsage, err = stats.MCPBreakdownAll(requestContext(c), 7)
		} else {
			counts, err = stats.Counts(requestContext(c), tenantID)
			if err != nil {
				writeError(c, err)
				return
			}
			series, err = stats.Series(requestContext(c), tenantID, 7)
			if err != nil {
				writeError(c, err)
				return
			}
			routeUsage, serviceUsage, err = stats.Breakdown(requestContext(c), tenantID, 7)
			if err != nil {
				writeError(c, err)
				return
			}
			mcpSeries, err = stats.MCPSeries(requestContext(c), tenantID, 7)
			if err != nil {
				writeError(c, err)
				return
			}
			mcpUsage, err = stats.MCPBreakdown(requestContext(c), tenantID, 7)
		}
		if err != nil {
			writeError(c, err)
			return
		}
		if routeUsage == nil {
			routeUsage = []model.UsageBreakdown{}
		}
		if serviceUsage == nil {
			serviceUsage = []model.UsageBreakdown{}
		}
		if mcpSeries == nil {
			mcpSeries = []model.UsagePoint{}
		}
		if mcpUsage == nil {
			mcpUsage = []model.MCPUsageBreakdown{}
		}
		var mcpTotal int64
		for _, point := range mcpSeries {
			mcpTotal += point.RequestCount
		}
		daily := map[string]int64{}
		if tenantID != "" {
			daily, err = usage.Daily(requestContext(c), tenantID, 7)
			if err != nil {
				writeError(c, err)
				return
			}
		}
		if daily == nil {
			daily = map[string]int64{}
		}
		var total int64
		for _, n := range daily {
			total += n
		}
		summary := model.AlertSummary{Items: []model.AlertEvent{}}
		if alerts != nil {
			summary, err = alerts.Summary(requestContext(c), tenantID)
			if err != nil {
				writeError(c, err)
				return
			}
		}
		c.JSON(http.StatusOK, gin.H{
			"tenant_count":       counts.TenantCount,
			"service_count":      counts.ServiceCount,
			"route_count":        counts.RouteCount,
			"credential_count":   counts.CredentialCount,
			"plugin_count":       counts.PluginCount,
			"usage_series":       series,
			"trend":              series,
			"usage_last_7_days":  daily,
			"total_requests":     total,
			"service_usage":      serviceUsage,
			"route_usage":        routeUsage,
			"mcp_usage_series":   mcpSeries,
			"mcp_server_usage":   mcpUsage,
			"mcp_request_count":  mcpTotal,
			"recent_alert_count": summary.ActiveCount,
			"recent_alerts":      summary.Items,
		})
	}
}

func IngestUsage(token string, ingest *service.IngestService) gin.HandlerFunc {
	return func(c *gin.Context) {
		if subtleEquals(c.GetHeader("X-Usage-Token"), token) == false {
			writeJSONError(c, http.StatusUnauthorized, "unauthorized", "unauthorized")
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
		raw, err := c.GetRawData()
		if err != nil {
			writeBindError(c, err)
			return
		}
		events, err := decodeKongLogEvents(raw)
		if err != nil {
			writeBindError(c, err)
			return
		}
		for _, event := range events {
			if err := ingest.Ingest(c.Request.Context(), event); err != nil {
				writeError(c, err)
				return
			}
		}
		c.Status(http.StatusNoContent)
	}
}

func decodeKongLogEvents(raw []byte) ([]service.KongLogEvent, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if raw[0] == '[' {
		var events []service.KongLogEvent
		if err := json.Unmarshal(raw, &events); err != nil {
			return nil, err
		}
		return events, nil
	}
	var event service.KongLogEvent
	if err := json.Unmarshal(raw, &event); err != nil {
		return nil, err
	}
	return []service.KongLogEvent{event}, nil
}

func ListRequestLogs(logs *service.RequestLogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		limit, offset, ok := pageQuery(c)
		if !ok {
			return
		}
		filter := model.RequestLogFilter{
			TenantID:   tenantID,
			AllTenants: platformAdminGlobal(c),
			Route:      c.Query("route"),
			Kind:       c.Query("kind"),
			RequestID:  c.Query("request_id"),
			Limit:      limit,
			Offset:     offset,
		}
		if platformAdminGlobal(c) {
			if q := c.Query("tenant_id"); q != "" {
				filter.TenantID = q
				filter.AllTenants = false
			}
		}
		if raw := c.Query("status"); raw != "" {
			status, err := strconv.Atoi(raw)
			if err != nil || status < 0 {
				writeJSONError(c, http.StatusBadRequest, "invalid", "status must be a non-negative integer")
				return
			}
			filter.Status = &status
		}
		page, err := logs.Page(requestContext(c), filter)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, page)
	}
}

func ListAudit(audit *service.AuditService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		limit, offset, ok := pageQuery(c)
		if !ok {
			return
		}
		filter := model.AuditFilter{
			TenantID:     tenantID,
			AllTenants:   platformAdminGlobal(c),
			UserID:       c.Query("user_id"),
			Action:       c.Query("action"),
			ResourceType: c.Query("resource_type"),
			Limit:        limit,
			Offset:       offset,
		}
		if raw := c.Query("from"); raw != "" {
			parsed, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				writeJSONError(c, http.StatusBadRequest, "invalid", "from must be RFC3339")
				return
			}
			filter.From = &parsed
		}
		if raw := c.Query("to"); raw != "" {
			parsed, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				writeJSONError(c, http.StatusBadRequest, "invalid", "to must be RFC3339")
				return
			}
			filter.To = &parsed
		}
		page, err := audit.Page(requestContext(c), filter)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, page)
	}
}

func ExportAudit(audit *service.AuditService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		filter := model.AuditFilter{
			TenantID:     tenantID,
			AllTenants:   platformAdminGlobal(c),
			UserID:       c.Query("user_id"),
			Action:       c.Query("action"),
			ResourceType: c.Query("resource_type"),
		}
		if raw := c.Query("from"); raw != "" {
			parsed, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				writeJSONError(c, http.StatusBadRequest, "invalid", "from must be RFC3339")
				return
			}
			filter.From = &parsed
		}
		if raw := c.Query("to"); raw != "" {
			parsed, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				writeJSONError(c, http.StatusBadRequest, "invalid", "to must be RFC3339")
				return
			}
			filter.To = &parsed
		}
		format := c.Query("format")
		if format == "" {
			format = "json"
		}
		doc, err := audit.Export(requestContext(c), filter, format)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, doc)
	}
}

func pageQuery(c *gin.Context) (int, int, bool) {
	limit := 50
	offset := 0
	if raw := c.Query("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			writeJSONError(c, http.StatusBadRequest, "invalid", "limit must be a non-negative integer")
			return 0, 0, false
		}
		limit = parsed
	}
	if raw := c.Query("offset"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			writeJSONError(c, http.StatusBadRequest, "invalid", "offset must be a non-negative integer")
			return 0, 0, false
		}
		offset = parsed
	}
	return limit, offset, true
}

func GetQuota(tenants *service.TenantService, gateway *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if tenantID == "" {
			writeJSONError(c, http.StatusBadRequest, "invalid", "tenant required")
			return
		}
		tenant, err := tenants.Get(requestContext(c), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		routes, err := gateway.ListRoutes(requestContext(c), tenantID, "")
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"tenant_id": tenant.ID, "quota_routes": tenant.QuotaRoutes, "quota_qps": tenant.QuotaQPS,
			"route_count": len(routes),
		})
	}
}

func UpdateQuota(tenants *service.TenantService, gateway *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			QuotaRoutes int `json:"quota_routes"`
			QuotaQPS    int `json:"quota_qps"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		tenant, err := tenants.UpdateQuota(requestContext(c), c.Param("id"), req.QuotaRoutes, req.QuotaQPS)
		if err != nil {
			writeError(c, err)
			return
		}
		if err := gateway.ReapplyQuota(requestContext(c), tenant.ID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, tenant)
	}
}

func SetRateLimit(gateway *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			Second int `json:"second"`
			Minute int `json:"minute"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		if err := gateway.SetRouteRateLimit(requestContext(c), c.Param("id"), tenantID, req.Second, req.Minute); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "updated"})
	}
}

func ListEnvironments(gateway *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, service.EnvironmentInfo())
	}
}

func PreviewSync(gateway *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		req, ok := bindSyncRequest(c)
		if !ok {
			return
		}
		tenantID, err := scopedTenant(c, req.TenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		diff, err := gateway.PreviewSync(requestContext(c), tenantID, req.From, req.To, req.UpstreamOverrides)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, diff)
	}
}

func SyncEnvironment(config *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		req, ok := bindSyncRequest(c)
		if !ok {
			return
		}
		tenantID, userID, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		tenantID, err = scopedTenant(c, req.TenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		result, err := config.PromoteEnvironment(requestContext(c), tenantID, req.From, req.To, userID, req.UpstreamOverrides)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"status":            result.Status,
			"from":              result.From,
			"to":                result.To,
			"diff":              result.Diff,
			"revision":          result.Revision,
			"deployment":        result.Deployment,
			"deploy_required":   result.DeployRequired,
			"approval_required": result.ApprovalRequired,
			"validate":          result.Validate,
			"verify":            result.Verify,
		})
	}
}

type syncBody struct {
	TenantID          string                   `json:"tenant_id"`
	From              string                   `json:"from"`
	To                string                   `json:"to"`
	UpstreamOverrides []model.UpstreamOverride `json:"upstream_overrides"`
}

func bindSyncRequest(c *gin.Context) (syncBody, bool) {
	var req syncBody
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindError(c, err)
		return syncBody{}, false
	}
	return req, true
}

func ExportConfig(config *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, err := scopedTenant(c, "")
		if err != nil {
			writeError(c, err)
			return
		}
		document, err := config.ExportYAML(requestContext(c), tenantID, c.Query("environment"))
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"yaml": document})
	}
}

const maxImportBodyBytes = 1 << 20

func ImportConfig(config *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxImportBodyBytes)
		var req struct {
			TenantID    string `json:"tenant_id"`
			Environment string `json:"environment"`
			YAML        string `json:"yaml"`
			DryRun      bool   `json:"dry_run"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		tenantID, err = scopedTenant(c, req.TenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		dryRun := req.DryRun || c.Query("dry_run") == "true" || c.Query("dry_run") == "1"
		if dryRun {
			plan, err := config.PreviewImport(requestContext(c), tenantID, req.Environment, req.YAML)
			if err != nil {
				writeError(c, err)
				return
			}
			c.JSON(http.StatusOK, plan)
			return
		}
		if !middleware.AllowWrite(c) {
			return
		}
		if err := config.ImportYAML(requestContext(c), tenantID, req.Environment, req.YAML); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "imported"})
	}
}

func ListAlerts(alerts *service.AlertService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var list []model.AlertRule
		if platformAdminGlobal(c) {
			list, err = alerts.ListAll(requestContext(c))
		} else {
			list, err = alerts.List(requestContext(c), tenantID)
		}
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func CreateAlert(alerts *service.AlertService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var rule model.AlertRule
		if err := c.ShouldBindJSON(&rule); err != nil {
			writeBindError(c, err)
			return
		}
		tenantID, err = scopedTenant(c, rule.TenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		rule.TenantID = tenantID
		rule.Enabled = true
		if err := alerts.Create(requestContext(c), &rule); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, rule)
	}
}

func UpdateAlert(alerts *service.AlertService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			Name          string  `json:"name"`
			Metric        string  `json:"metric"`
			Threshold     float64 `json:"threshold"`
			WindowMinutes int     `json:"window_minutes"`
			WebhookURL    string  `json:"webhook_url"`
			Enabled       *bool   `json:"enabled"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		rule := model.AlertRule{
			ID: c.Param("id"), Name: req.Name, Metric: req.Metric, Threshold: req.Threshold,
			WindowMinutes: req.WindowMinutes, WebhookURL: req.WebhookURL,
		}
		if err := alerts.Update(requestContext(c), &rule, tenantID, req.Enabled); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, rule)
	}
}

func ListAlertEvents(alerts *service.AlertService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		limit, offset, ok := pageQuery(c)
		if !ok {
			return
		}
		var items []model.AlertEvent
		var total int
		if platformAdminGlobal(c) {
			items, total, err = alerts.HistoryAll(requestContext(c), limit, offset)
		} else {
			items, total, err = alerts.History(requestContext(c), tenantID, limit, offset)
		}
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "limit": limit, "offset": offset})
	}
}

func SummaryAlerts(alerts *service.AlertService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		summary, err := alerts.Summary(requestContext(c), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, summary)
	}
}

func DeleteAlert(alerts *service.AlertService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if err := alerts.Delete(requestContext(c), c.Param("id"), tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "deleted"})
	}
}

func subtleEquals(got, want string) bool {
	if len(got) != len(want) {
		return false
	}
	diff := 0
	for i := 0; i < len(got); i++ {
		diff |= int(got[i] ^ want[i])
	}
	return diff == 0
}
