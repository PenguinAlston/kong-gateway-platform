package handler

import (
	"net/http"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
	"github.com/gin-gonic/gin"
)

func ListServices(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _ := c.Get("tenant_id")
		if tenantID == nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "tenant required"})
			return
		}
		list, err := s.ListServices(c.Request.Context(), tenantID.(string))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func CreateService(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req model.Service
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		tenantID, _ := c.Get("tenant_id")
		if tenantID != nil {
			req.TenantID = tenantID.(string)
		}
		if req.Status == "" {
			req.Status = "active"
		}
		if err := s.CreateService(c.Request.Context(), &req); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, req)
	}
}

func UpdateService(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		var req model.Service
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		req.ID = id
		if err := s.UpdateService(c.Request.Context(), &req); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, req)
	}
}

func DeleteService(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := s.DeleteService(c.Request.Context(), c.Param("id")); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "deleted"})
	}
}

func ListRoutes(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _ := c.Get("tenant_id")
		if tenantID == nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "tenant required"})
			return
		}
		list, err := s.ListRoutes(c.Request.Context(), tenantID.(string))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func CreateRoute(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			ServiceID string   `json:"service_id" binding:"required"`
			Name      string   `json:"name" binding:"required"`
			Paths     []string `json:"paths" binding:"required"`
			Methods   []string `json:"methods"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		tenantID, _ := c.Get("tenant_id")
		rt := &model.Route{
			TenantID:  tenantID.(string),
			ServiceID: req.ServiceID,
			Name:      req.Name,
			Status:    "active",
		}
		if err := s.CreateRoute(c.Request.Context(), rt, req.Paths, req.Methods); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusCreated, rt)
	}
}

func UpdateRoute(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req model.Route
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		req.ID = c.Param("id")
		if err := s.UpdateRoute(c.Request.Context(), &req); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, req)
	}
}

func DeleteRoute(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := s.DeleteRoute(c.Request.Context(), c.Param("id")); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "deleted"})
	}
}
