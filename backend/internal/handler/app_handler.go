package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func ListApps(s *service.AppService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var list []model.ConsumerApp
		if platformAdminGlobal(c) {
			list, err = s.ListAll(requestContext(c))
		} else {
			list, err = s.List(requestContext(c), tenantID)
		}
		if err != nil {
			writeError(c, err)
			return
		}
		if list == nil {
			list = []model.ConsumerApp{}
		}
		c.JSON(http.StatusOK, list)
	}
}

func GetApp(s *service.AppService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		item, err := s.Get(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func CreateApp(s *service.AppService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			TenantID    string `json:"tenant_id"`
			Name        string `json:"name"`
			Slug        string `json:"slug"`
			Description string `json:"description"`
			Status      string `json:"status"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		tenantID, err := scopedTenant(c, req.TenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		item, err := s.Create(requestContext(c), &model.ConsumerApp{
			TenantID: tenantID, Name: req.Name, Slug: req.Slug, Description: req.Description, Status: req.Status,
		})
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, item)
	}
}

func UpdateApp(s *service.AppService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			Name        string `json:"name"`
			Slug        string `json:"slug"`
			Description string `json:"description"`
			Status      string `json:"status"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		item, err := s.Update(requestContext(c), &model.ConsumerApp{
			ID: c.Param("id"), Name: req.Name, Slug: req.Slug, Description: req.Description, Status: req.Status,
		}, tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func DeleteApp(s *service.AppService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if err := s.Delete(requestContext(c), c.Param("id"), tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "deleted"})
	}
}
