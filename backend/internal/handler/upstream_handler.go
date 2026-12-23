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
		var list []model.GatewayUpstream
		if platformAdminGlobal(c) {
			list, err = s.ListAllGatewayUpstreams(requestContext(c), c.Query("environment"))
		} else {
			list, err = s.ListGatewayUpstreams(requestContext(c), tenantID, c.Query("environment"))
		}
		if err != nil {
			writeError(c, err)
			return
		}
		if list == nil {
			list = []model.GatewayUpstream{}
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
		item, err := s.GetGatewayUpstream(requestContext(c), c.Param("id"), tenantID)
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
			TenantID    string `json:"tenant_id"`
			Name        string `json:"name"`
			Algorithm   string `json:"algorithm"`
			Slots       int    `json:"slots"`
			HashOn      string `json:"hash_on"`
			Environment string `json:"environment"`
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
			TenantID: tenantID, Name: req.Name, Algorithm: req.Algorithm, Slots: req.Slots,
			HashOn: req.HashOn, Environment: req.Environment, Status: "active",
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
			Target string `json:"target"`
			Weight int    `json:"weight"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		item := &model.GatewayTarget{UpstreamID: c.Param("id"), Target: req.Target, Weight: req.Weight, Status: "active"}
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
		var req model.GatewayTarget
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		req.ID = c.Param("target_id")
		req.UpstreamID = c.Param("id")
		if err := s.UpdateGatewayTarget(requestContext(c), &req, tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, req)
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
