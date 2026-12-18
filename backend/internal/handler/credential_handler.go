package handler

import (
	"net/http"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
	"github.com/gin-gonic/gin"
)

func ListCredentials(s *service.CredentialService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _ := c.Get("tenant_id")
		if tenantID == nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "tenant required"})
			return
		}
		list, err := s.List(c.Request.Context(), tenantID.(string))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func CreateCredential(s *service.CredentialService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			Name      string  `json:"name" binding:"required"`
			ExpiresAt *string `json:"expires_at"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		tenantID, _ := c.Get("tenant_id")
		userID, _ := c.Get("user_id")
		var exp *time.Time
		if req.ExpiresAt != nil {
			t, err := time.Parse(time.RFC3339, *req.ExpiresAt)
			if err == nil {
				exp = &t
			}
		}
		key, err := s.Create(c.Request.Context(), tenantID.(string), req.Name, userID.(string), exp)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, gin.H{"api_key": key, "name": req.Name})
	}
}

func RevokeCredential(s *service.CredentialService) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := s.Revoke(c.Request.Context(), c.Param("id")); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "revoked"})
	}
}
