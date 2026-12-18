package handler

import (
	"net/http"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
	"github.com/gin-gonic/gin"
)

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
		var req struct {
			Name        string `json:"name" binding:"required"`
			Code        string `json:"code" binding:"required"`
			Plan        string `json:"plan"`
			QuotaRoutes int    `json:"quota_routes"`
			QuotaQPS    int    `json:"quota_qps"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		t := &model.Tenant{
			Name: req.Name, Code: req.Code, Plan: req.Plan,
			QuotaRoutes: req.QuotaRoutes, QuotaQPS: req.QuotaQPS, Status: "active",
		}
		if err := s.Create(c.Request.Context(), t); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, t)
	}
}

func GetTenant(s *service.TenantService) gin.HandlerFunc {
	return func(c *gin.Context) {
		t, err := s.Get(c.Request.Context(), c.Param("id"))
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "tenant not found"})
			return
		}
		c.JSON(http.StatusOK, t)
	}
}
