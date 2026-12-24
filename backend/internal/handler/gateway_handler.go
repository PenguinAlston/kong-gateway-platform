package handler

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func GetService(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		svc, err := s.GetService(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, svc)
	}
}

func ServiceImpact(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		impact, err := s.ServiceImpact(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, impact)
	}
}

func GetServiceEffectivePolicies(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		view, err := s.EffectiveServicePolicies(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, view)
	}
}

func ListServices(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var list []model.Service
		if platformAdminGlobal(c) {
			list, err = s.ListAllServices(requestContext(c), c.Query("environment"))
		} else {
			list, err = s.ListServices(requestContext(c), tenantID, c.Query("environment"))
		}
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
			TenantID       string `json:"tenant_id"`
			Name           string `json:"name"`
			Protocol       string `json:"protocol"`
			Host           string `json:"host"`
			Port           int    `json:"port"`
			Path           string `json:"path"`
			Environment    string `json:"environment"`
			ConnectTimeout int    `json:"connect_timeout"`
			WriteTimeout   int    `json:"write_timeout"`
			ReadTimeout    int    `json:"read_timeout"`
			Retries        int    `json:"retries"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		tenantID, err = scopedTenant(c, req.TenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		svc := &model.Service{
			TenantID: tenantID, Name: req.Name, Protocol: req.Protocol, Host: req.Host,
			Port: req.Port, Path: req.Path, Environment: req.Environment, Status: "active",
			ConnectTimeout: req.ConnectTimeout, WriteTimeout: req.WriteTimeout, ReadTimeout: req.ReadTimeout, Retries: req.Retries,
		}
		if err := s.CreateService(requestContext(c), svc); err != nil {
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
			writeBindError(c, err)
			return
		}
		req.ID = c.Param("id")
		if err := s.UpdateService(requestContext(c), &req, tenantID); err != nil {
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
		if err := s.DeleteService(requestContext(c), c.Param("id"), tenantID); err != nil {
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
		var list []model.Route
		if platformAdminGlobal(c) {
			list, err = s.ListAllRoutes(requestContext(c), c.Query("environment"))
		} else {
			list, err = s.ListRoutes(requestContext(c), tenantID, c.Query("environment"))
		}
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
			writeBindError(c, err)
			return
		}
		tenantID, err = scopedTenant(c, req.TenantID)
		if err != nil {
			writeError(c, err)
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
		if err := s.CreateRoute(requestContext(c), rt, req.Paths, req.Methods); err != nil {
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
			writeBindError(c, err)
			return
		}
		rt := &model.Route{
			ID: c.Param("id"), ServiceID: req.ServiceID, Name: req.Name,
			Environment: req.Environment, Status: req.Status,
		}
		if req.Paths != nil {
			encoded, err := json.Marshal(req.Paths)
			if err != nil {
				writeBindError(c, err)
				return
			}
			rt.Paths = string(encoded)
		}
		if req.Methods != nil {
			encoded, err := json.Marshal(req.Methods)
			if err != nil {
				writeBindError(c, err)
				return
			}
			rt.Methods = string(encoded)
		}
		if err := s.UpdateRoute(requestContext(c), rt, tenantID, req.StripPath); err != nil {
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
		if err := s.DeleteRoute(requestContext(c), c.Param("id"), tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "deleted"})
	}
}
