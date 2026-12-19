package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func DebugRequest(debug *service.DebugService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if tenantID == "" {
			writeJSONError(c, http.StatusBadRequest, "invalid", "select a tenant before debugging")
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 96*1024)
		var req service.DebugRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		result, err := debug.Send(requestContext(c), tenantID, req)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}
