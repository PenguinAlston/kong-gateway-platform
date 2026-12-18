package handler

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func ListServices(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		list, err := s.ListServices(c.Request.Context(), tenantID, c.Query("environment"))
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func CreateService(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			TenantID    string `json:"tenant_id"`
			Name        string `json:"name"`
			Protocol    string `json:"protocol"`
			Host        string `json:"host"`
			Port        int    `json:"port"`
			Path        string `json:"path"`
			Environment string `json:"environment"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if tenantID == "" {
			tenantID = req.TenantID
		}
		if tenantID == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "tenant required"})
			return
		}
		svc := &model.Service{
			TenantID: tenantID, Name: req.Name, Protocol: req.Protocol, Host: req.Host,
			Port: req.Port, Path: req.Path, Environment: req.Environment, Status: "active",
		}
		if err := s.CreateService(c.Request.Context(), svc); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, svc)
	}
}

func UpdateService(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req model.Service
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		req.ID = c.Param("id")
		if err := s.UpdateService(c.Request.Context(), &req, tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, req)
	}
}

func DeleteService(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if err := s.DeleteService(c.Request.Context(), c.Param("id"), tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "deleted"})
	}
}

func ListRoutes(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		list, err := s.ListRoutes(c.Request.Context(), tenantID, c.Query("environment"))
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func CreateRoute(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			TenantID    string   `json:"tenant_id"`
			ServiceID   string   `json:"service_id"`
			Name        string   `json:"name"`
			Paths       []string `json:"paths"`
			Methods     []string `json:"methods"`
			Environment string   `json:"environment"`
			StripPath   *bool    `json:"strip_path"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if tenantID == "" {
			tenantID = req.TenantID
		}
		if tenantID == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "tenant required"})
			return
		}
		strip := true
		if req.StripPath != nil {
			strip = *req.StripPath
		}
		rt := &model.Route{
			TenantID: tenantID, ServiceID: req.ServiceID, Name: req.Name,
			Environment: req.Environment, StripPath: strip, Status: "active",
		}
		if err := s.CreateRoute(c.Request.Context(), rt, req.Paths, req.Methods); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, rt)
	}
}

func UpdateRoute(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			ServiceID   string   `json:"service_id"`
			Name        string   `json:"name"`
			Paths       []string `json:"paths"`
			Methods     []string `json:"methods"`
			Environment string   `json:"environment"`
			Status      string   `json:"status"`
			StripPath   *bool    `json:"strip_path"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		rt := &model.Route{
			ID: c.Param("id"), ServiceID: req.ServiceID, Name: req.Name,
			Environment: req.Environment, Status: req.Status,
		}
		if req.Paths != nil {
			encoded, err := json.Marshal(req.Paths)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			rt.Paths = string(encoded)
		}
		if req.Methods != nil {
			encoded, err := json.Marshal(req.Methods)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			rt.Methods = string(encoded)
		}
		if err := s.UpdateRoute(c.Request.Context(), rt, tenantID, req.StripPath); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, rt)
	}
}

func DeleteRoute(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if err := s.DeleteRoute(c.Request.Context(), c.Param("id"), tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "deleted"})
	}
}
