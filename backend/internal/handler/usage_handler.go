package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func ExportUsage(export *service.UsageExportService) gin.HandlerFunc {
	return func(c *gin.Context) {
		role := stringFrom(c, "role")
		if role != "platform_admin" && role != "tenant_admin" {
			writeJSONError(c, http.StatusForbidden, "forbidden", "forbidden")
			return
		}
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		from, to, err := usageExportRange(c.Query("from"), c.Query("to"))
		if err != nil {
			writeError(c, err)
			return
		}
		doc, err := export.ExportCSV(requestContext(c), tenantID, platformAdminGlobal(c), from, to)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, doc)
	}
}

func usageExportRange(fromRaw, toRaw string) (time.Time, time.Time, error) {
	now := time.Now().UTC()
	to := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	from := to.AddDate(0, 0, -6)
	var err error
	if fromRaw != "" {
		from, err = service.ParseUsageDate(fromRaw)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
	}
	if toRaw != "" {
		to, err = service.ParseUsageDate(toRaw)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
	}
	return from, to, nil
}
