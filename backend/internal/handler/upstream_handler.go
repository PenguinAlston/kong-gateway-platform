package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func ListGatewayUpstreams(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var list []model.GatewayUpstreamSummary
		if platformAdminGlobal(c) {
			list, err = s.ListGatewayUpstreamSummaries(requestContext(c), "", c.Query("environment"), true)
		} else {
			list, err = s.ListGatewayUpstreamSummaries(requestContext(c), tenantID, c.Query("environment"), false)
		}
		if err != nil {
			writeError(c, err)
			return
		}
		if list == nil {
			list = []model.GatewayUpstreamSummary{}
		}
		c.JSON(http.StatusOK, list)
	}
}

func GetGatewayUpstream(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		item, err := s.GetGatewayUpstreamSummary(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func CreateGatewayUpstream(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			TenantID         string                   `json:"tenant_id"`
			Name             string                   `json:"name"`
			DisplayName      string                   `json:"display_name"`
			Description      string                   `json:"description"`
			Algorithm        string                   `json:"algorithm"`
			Slots            int                      `json:"slots"`
			HashOn           string                   `json:"hash_on"`
			HashOnHeader     string                   `json:"hash_on_header"`
			HashFallback     string                   `json:"hash_fallback"`
			HashOnCookie     string                   `json:"hash_on_cookie"`
			HashOnCookiePath string                   `json:"hash_on_cookie_path"`
			HostHeader       string                   `json:"host_header"`
			HealthCheck      model.GatewayHealthCheck `json:"health_check"`
			ConnectTimeout   int                      `json:"connect_timeout"`
			WriteTimeout     int                      `json:"write_timeout"`
			ReadTimeout      int                      `json:"read_timeout"`
			Retries          int                      `json:"retries"`
			Environment      string                   `json:"environment"`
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
		item := &model.GatewayUpstream{
			TenantID: tenantID, Name: req.Name, DisplayName: req.DisplayName, Description: req.Description,
			Algorithm: req.Algorithm, Slots: req.Slots, HashOn: req.HashOn, HashOnHeader: req.HashOnHeader,
			HashFallback: req.HashFallback, HashOnCookie: req.HashOnCookie, HashOnCookiePath: req.HashOnCookiePath,
			HostHeader: req.HostHeader, HealthCheck: req.HealthCheck, ConnectTimeout: req.ConnectTimeout,
			WriteTimeout: req.WriteTimeout, ReadTimeout: req.ReadTimeout, Retries: req.Retries,
			Environment: req.Environment, Status: "enabled",
		}
		if err := s.CreateGatewayUpstream(requestContext(c), item); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, item)
	}
}

func UpdateGatewayUpstream(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req model.GatewayUpstream
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		req.ID = c.Param("id")
		if err := s.UpdateGatewayUpstream(requestContext(c), &req, tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, req)
	}
}

func DeleteGatewayUpstream(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if err := s.DeleteGatewayUpstream(requestContext(c), c.Param("id"), tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "deleted"})
	}
}

func ListGatewayTargets(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		list, err := s.ListGatewayTargets(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		if list == nil {
			list = []model.GatewayTarget{}
		}
		c.JSON(http.StatusOK, list)
	}
}

func CreateGatewayTarget(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			Name    string `json:"name"`
			Target  string `json:"target"`
			Weight  int    `json:"weight"`
			Enabled *bool  `json:"enabled"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		status := "enabled"
		if req.Enabled != nil && !*req.Enabled {
			status = "disabled"
		}
		item := &model.GatewayTarget{UpstreamID: c.Param("id"), Name: req.Name, Target: req.Target, Weight: req.Weight, Status: status, Enabled: status == "enabled"}
		if err := s.CreateGatewayTarget(requestContext(c), item, tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, item)
	}
}

func UpdateGatewayTarget(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			Name    string `json:"name"`
			Target  string `json:"target"`
			Weight  int    `json:"weight"`
			Enabled *bool  `json:"enabled"`
			Status  string `json:"status"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		item := model.GatewayTarget{
			ID: c.Param("target_id"), UpstreamID: c.Param("id"), Name: req.Name, Target: req.Target, Weight: req.Weight, Status: req.Status,
		}
		if req.Enabled != nil {
			if *req.Enabled {
				item.Status = "enabled"
			} else {
				item.Status = "disabled"
			}
		}
		if err := s.UpdateGatewayTarget(requestContext(c), &item, tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func DeleteGatewayTarget(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if err := s.DeleteGatewayTarget(requestContext(c), c.Param("target_id"), tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "deleted"})
	}
}

func AttachServiceUpstream(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			UpstreamID string `json:"upstream_id"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		svc, err := s.AttachServiceUpstream(requestContext(c), c.Param("id"), req.UpstreamID, tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, svc)
	}
}

func DetachServiceUpstream(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		svc, err := s.DetachServiceUpstream(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, svc)
	}
}

func GetGatewayUpstreamCapabilities() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, service.GatewayUpstreamCapabilities())
	}
}

func GetGatewayUpstreamHealth(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		item, err := s.GetGatewayUpstreamHealth(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func GetGatewayUpstreamMetrics(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if _, err := s.GetGatewayUpstream(requestContext(c), c.Param("id"), tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, s.GatewayUpstreamMetrics())
	}
}

func UpdateGatewayHealthCheck(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req model.GatewayHealthCheck
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		item, err := s.UpdateGatewayHealthCheck(requestContext(c), c.Param("id"), req, tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func UpdateGatewayFailoverPolicy(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req model.GatewayUpstream
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		item, err := s.UpdateGatewayFailoverPolicy(requestContext(c), c.Param("id"), req, tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func ValidateGatewayUpstream(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		result, err := s.ValidateGatewayUpstream(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

func EnableServiceLoadBalance(s *service.GatewayService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		item, err := s.EnableServiceLoadBalance(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}
