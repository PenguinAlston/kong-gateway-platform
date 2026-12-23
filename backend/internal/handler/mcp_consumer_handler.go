package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func ListMCPConsumers(s *service.MCPConsumerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var list []model.MCPConsumer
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
			list = []model.MCPConsumer{}
		}
		c.JSON(http.StatusOK, list)
	}
}

func GetMCPConsumer(s *service.MCPConsumerService) gin.HandlerFunc {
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

func CreateMCPConsumer(s *service.MCPConsumerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			TenantID    string `json:"tenant_id"`
			AppID       string `json:"app_id"`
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
		item, err := s.Create(requestContext(c), &model.MCPConsumer{
			TenantID: tenantID, AppID: req.AppID, Name: req.Name, Slug: req.Slug, Description: req.Description, Status: req.Status,
		})
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, item)
	}
}

func UpdateMCPConsumer(s *service.MCPConsumerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			AppID       string `json:"app_id"`
			Name        string `json:"name"`
			Slug        string `json:"slug"`
			Description string `json:"description"`
			Status      string `json:"status"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		item, err := s.Update(requestContext(c), &model.MCPConsumer{
			ID: c.Param("id"), AppID: req.AppID, Name: req.Name, Slug: req.Slug, Description: req.Description, Status: req.Status,
		}, tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func DeleteMCPConsumer(s *service.MCPConsumerService) gin.HandlerFunc {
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

func IssueMCPConsumerCredential(consumers *service.MCPConsumerService, credentials *service.CredentialService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, userID, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		consumer, err := consumers.Get(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		if tenantID == "" {
			tenantID = consumer.TenantID
		}
		if consumer.TenantID != tenantID {
			writeError(c, service.ErrForbidden)
			return
		}
		var req struct {
			Name      string  `json:"name"`
			Type      string  `json:"type"`
			ExpiresAt *string `json:"expires_at"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		var exp *time.Time
		if req.ExpiresAt != nil && *req.ExpiresAt != "" {
			parsed, err := time.Parse(time.RFC3339, *req.ExpiresAt)
			if err != nil {
				writeJSONError(c, http.StatusBadRequest, "invalid", "expires_at must be RFC3339")
				return
			}
			exp = &parsed
		}
		issued, err := credentials.CreateForApp(requestContext(c), consumer.TenantID, consumer.AppID, req.Name, req.Type, userID, exp)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, issued)
	}
}

func GetMCPClientConfig(s *service.MCPConsumerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		cfg, err := s.ClientConfig(requestContext(c), c.Param("id"), c.Query("consumer_id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, cfg)
	}
}

func GetMCPToolAuth(s *service.MCPConsumerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		item, err := s.GetToolAuth(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func UpdateMCPToolAuth(s *service.MCPConsumerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			Mode         string `json:"mode"`
			ToolAuthMode string `json:"tool_auth_mode"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		mode := req.Mode
		if mode == "" {
			mode = req.ToolAuthMode
		}
		item, err := s.SetToolAuth(requestContext(c), c.Param("id"), mode, tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func ListMCPConsumerGrants(s *service.MCPConsumerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		list, err := s.ListGrants(requestContext(c), c.Param("id"), c.Query("server_id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func ReplaceMCPConsumerGrants(s *service.MCPConsumerService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			ServerID string   `json:"server_id"`
			ToolIDs  []string `json:"tool_ids"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		list, err := s.ReplaceGrants(requestContext(c), c.Param("id"), req.ServerID, req.ToolIDs, tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		if list == nil {
			list = []model.MCPToolGrant{}
		}
		c.JSON(http.StatusOK, list)
	}
}
