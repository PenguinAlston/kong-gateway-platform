package handler

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func ListPlugins(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var list []model.Plugin
		if platformAdminGlobal(c) {
			list, err = s.ListAllPlugins(requestContext(c), c.Query("environment"))
		} else {
			list, err = s.ListPlugins(requestContext(c), tenantID, c.Query("environment"))
		}
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func CreatePlugin(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req pluginRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		tenantID, err = scopedTenant(c, req.TenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		plugin, err := req.model(tenantID)
		if err != nil {
			writeBindError(c, err)
			return
		}
		if err := s.CreatePlugin(requestContext(c), plugin); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, plugin)
	}
}

func UpdatePlugin(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req pluginRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		plugin, err := req.model(tenantID)
		if err != nil {
			writeBindError(c, err)
			return
		}
		plugin.ID = c.Param("id")
		if err := s.UpdatePlugin(requestContext(c), plugin, tenantID, req.Enabled); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, plugin)
	}
}

func DeletePlugin(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if err := s.DeletePlugin(requestContext(c), c.Param("id"), tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "deleted"})
	}
}

type pluginRequest struct {
	TenantID    string          `json:"tenant_id"`
	Name        string          `json:"name"`
	PluginName  string          `json:"plugin_name"`
	ServiceID   string          `json:"service_id"`
	RouteID     string          `json:"route_id"`
	ConsumerID  string          `json:"consumer_id"`
	Config      json.RawMessage `json:"config"`
	Enabled     *bool           `json:"enabled"`
	Environment string          `json:"environment"`
}

func (r pluginRequest) model(tenantID string) (*model.Plugin, error) {
	enabled := true
	if r.Enabled != nil {
		enabled = *r.Enabled
	}
	config := "{}"
	if len(r.Config) > 0 && string(r.Config) != "null" {
		config = string(r.Config)
	}
	return &model.Plugin{
		TenantID:    tenantID,
		Name:        r.Name,
		PluginName:  r.PluginName,
		ServiceID:   r.ServiceID,
		RouteID:     r.RouteID,
		ConsumerID:  r.ConsumerID,
		Config:      config,
		Enabled:     enabled,
		Environment: r.Environment,
		Source:      "user",
		Status:      "active",
	}, nil
}
