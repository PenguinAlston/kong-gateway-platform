package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func ListConfigVersions(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		list, err := s.List(c.Request.Context(), tenantID, c.Query("environment"))
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func GetConfigVersion(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		version, err := s.Get(c.Request.Context(), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, version)
	}
}

func PublishConfig(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, userID, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			TenantID    string `json:"tenant_id"`
			Environment string `json:"environment"`
			Summary     string `json:"summary"`
		}
		if err := c.ShouldBindJSON(&req); err != nil && err.Error() != "EOF" {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if tenantID == "" {
			tenantID = req.TenantID
		}
		version, err := s.Publish(c.Request.Context(), tenantID, req.Environment, userID, req.Summary)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, version)
	}
}

func RollbackConfig(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, userID, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			VersionID string `json:"version_id"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if req.VersionID == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "version_id is required"})
			return
		}
		version, err := s.Rollback(c.Request.Context(), tenantID, req.VersionID, userID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, version)
	}
}
