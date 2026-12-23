package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func GetSubscriptionEnforcement(s *service.SubscriptionService) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, s.Enforcement())
	}
}

func ListSubscriptions(s *service.SubscriptionService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var list []model.APISubscription
		if catalogID := c.Query("catalog_id"); catalogID != "" {
			list, err = s.ListByCatalog(requestContext(c), catalogID, tenantID)
		} else if appID := c.Query("app_id"); appID != "" {
			list, err = s.ListByApp(requestContext(c), appID, tenantID)
		} else if platformAdminGlobal(c) {
			list, err = s.ListAll(requestContext(c))
		} else {
			list, err = s.List(requestContext(c), tenantID)
		}
		if err != nil {
			writeError(c, err)
			return
		}
		if list == nil {
			list = []model.APISubscription{}
		}
		c.JSON(http.StatusOK, list)
	}
}

func GetSubscription(s *service.SubscriptionService) gin.HandlerFunc {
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

func CreateSubscription(s *service.SubscriptionService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, userID, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			TenantID  string   `json:"tenant_id"`
			AppID     string   `json:"app_id"`
			CatalogID string   `json:"catalog_id"`
			RouteIDs  []string `json:"route_ids"`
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
		item, err := s.Create(requestContext(c), tenantID, req.AppID, req.CatalogID, userID, req.RouteIDs)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, item)
	}
}

func UpdateSubscription(s *service.SubscriptionService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			RouteIDs []string `json:"route_ids"`
			Status   string   `json:"status"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		item, err := s.Update(requestContext(c), c.Param("id"), tenantID, req.RouteIDs, req.Status)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func DeleteSubscription(s *service.SubscriptionService) gin.HandlerFunc {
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

func ListAPISubscriptions(s *service.SubscriptionService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		list, err := s.ListByCatalog(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		if list == nil {
			list = []model.APISubscription{}
		}
		c.JSON(http.StatusOK, list)
	}
}

func ListAppSubscriptions(s *service.SubscriptionService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		list, err := s.ListByApp(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		if list == nil {
			list = []model.APISubscription{}
		}
		c.JSON(http.StatusOK, list)
	}
}

func CreateAPISubscription(s *service.SubscriptionService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, userID, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			TenantID string   `json:"tenant_id"`
			AppID    string   `json:"app_id"`
			RouteIDs []string `json:"route_ids"`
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
		item, err := s.Create(requestContext(c), tenantID, req.AppID, c.Param("id"), userID, req.RouteIDs)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, item)
	}
}
