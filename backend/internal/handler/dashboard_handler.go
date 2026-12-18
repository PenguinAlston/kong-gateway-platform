package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

// Dashboard handles GET /api/v1/dashboard.
func Dashboard(usage *service.UsageService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID := ""
		if v, ok := c.Get("tenant_id"); ok && v != nil {
			if s, ok := v.(string); ok {
				tenantID = s
			}
		}
		days, err := usage.Daily(c.Request.Context(), tenantID, 7)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		if days == nil {
			days = map[string]int64{}
		}
		var total int64
		for _, n := range days {
			total += n
		}
		c.JSON(http.StatusOK, gin.H{
			"usage_last_7_days": days,
			"total_requests":    total,
		})
	}
}
