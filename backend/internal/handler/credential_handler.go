package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func ListCredentials(s *service.CredentialService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		list, err := s.List(c.Request.Context(), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func CreateCredential(s *service.CredentialService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, userID, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			TenantID  string  `json:"tenant_id"`
			Name      string  `json:"name"`
			Type      string  `json:"type"`
			ExpiresAt *string `json:"expires_at"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if tenantID == "" {
			tenantID = req.TenantID
		}
		var exp *time.Time
		if req.ExpiresAt != nil && *req.ExpiresAt != "" {
			parsed, err := time.Parse(time.RFC3339, *req.ExpiresAt)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "expires_at must be RFC3339"})
				return
			}
			exp = &parsed
		}
		issued, err := s.Create(c.Request.Context(), tenantID, req.Name, req.Type, userID, exp)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, issued)
	}
}

func RotateCredential(s *service.CredentialService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, userID, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		issued, err := s.Rotate(c.Request.Context(), c.Param("id"), tenantID, userID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, issued)
	}
}

func RevokeCredential(s *service.CredentialService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if err := s.Revoke(c.Request.Context(), c.Param("id"), tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "revoked"})
	}
}
