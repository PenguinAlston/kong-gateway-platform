package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func ListTenants(s *service.TenantService) gin.HandlerFunc {
	return func(c *gin.Context) {
		if stringFrom(c, "role") == "platform_admin" {
			list, err := s.List(c.Request.Context())
			if err != nil {
				writeError(c, err)
				return
			}
			c.JSON(http.StatusOK, list)
			return
		}
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if tenantID == "" {
			list, err := s.List(c.Request.Context())
			if err != nil {
				writeError(c, err)
				return
			}
			c.JSON(http.StatusOK, list)
			return
		}
		t, err := s.Get(c.Request.Context(), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, []model.Tenant{*t})
	}
}

func CreateTenant(tenants *service.TenantService, auth *service.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			Name          string `json:"name" binding:"required"`
			Code          string `json:"code" binding:"required"`
			Plan          string `json:"plan"`
			QuotaRoutes   int    `json:"quota_routes"`
			QuotaQPS      int    `json:"quota_qps"`
			AdminUsername string `json:"admin_username"`
			AdminPassword string `json:"admin_password"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		t := &model.Tenant{
			Name: req.Name, Code: req.Code, Plan: req.Plan,
			QuotaRoutes: req.QuotaRoutes, QuotaQPS: req.QuotaQPS, Status: "active",
		}
		if err := tenants.Create(c.Request.Context(), t); err != nil {
			writeError(c, err)
			return
		}
		if req.AdminUsername != "" {
			if _, err := auth.CreateUser(c.Request.Context(), req.AdminUsername, req.AdminPassword, "tenant_admin", &t.ID); err != nil {
				if delErr := tenants.Delete(c.Request.Context(), t.ID); delErr != nil {
					c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error() + "; rollback: " + delErr.Error()})
					return
				}
				writeError(c, err)
				return
			}
		}
		c.JSON(http.StatusCreated, t)
	}
}

func GetTenant(s *service.TenantService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if tenantID != "" && tenantID != c.Param("id") {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return
		}
		t, err := s.Get(c.Request.Context(), c.Param("id"))
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, t)
	}
}
