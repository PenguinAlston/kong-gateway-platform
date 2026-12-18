package handler

import (
	"net/http"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
	"github.com/gin-gonic/gin"
)

func Login(auth *service.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req service.LoginRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		resp, err := auth.Login(c.Request.Context(), req)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, resp)
	}
}

func Dashboard(usage *service.UsageService, tenants *service.TenantService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _ := c.Get("tenant_id")
		data, _ := usage.Daily(c.Request.Context(), tenantID.(string), 7)
		c.JSON(http.StatusOK, gin.H{"usage_last_7_days": data})
	}
}

func ListTenants(s *service.TenantService) gin.HandlerFunc {
	return func(c *gin.Context) {
		list, err := s.List(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func CreateTenant(s *service.TenantService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var t struct {
			Name string `json:"name" binding:"required"`
			Code string `json:"code" binding:"required"`
			Plan string `json:"plan"`
		}
		if err := c.ShouldBindJSON(&t); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		err := s.Create(c.Request.Context(), &serviceTenant(t))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, gin.H{"status": "ok"})
	}
}

func serviceTenant(t struct {
	Name string `json:"name" binding:"required"`
	Code string `json:"code" binding:"required"`
	Plan string `json:"plan"`
}) interface{ /* placeholder to keep compile simple; replaced below */ } {
	return nil
}
