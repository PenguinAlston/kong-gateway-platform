package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func assistantSession(c *gin.Context, environment, path string) (service.AssistantSession, error) {
	tenantID, userID, err := caller(c)
	if err != nil {
		return service.AssistantSession{}, err
	}
	role := stringFrom(c, "role")
	if environment == "" {
		environment = c.Query("environment")
	}
	if environment == "" {
		environment = "dev"
	}
	canWrite := role == "tenant_admin" || (role == "platform_admin" && tenantID != "")
	return service.AssistantSession{
		UserID:      userID,
		Username:    stringFrom(c, "username"),
		Role:        role,
		TenantID:    tenantID,
		Environment: environment,
		Path:        path,
		CanWrite:    canWrite,
		AllTenants:  platformAdminGlobal(c),
	}, nil
}

func GetAssistantStatus(s *service.AssistantService) gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, _, err := caller(c); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, s.Status())
	}
}

func ListAssistantConversations(s *service.AssistantService) gin.HandlerFunc {
	return func(c *gin.Context) {
		session, err := assistantSession(c, c.Query("environment"), "")
		if err != nil {
			writeError(c, err)
			return
		}
		items, err := s.ListConversations(requestContext(c), session)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, items)
	}
}

func GetAssistantConversation(s *service.AssistantService) gin.HandlerFunc {
	return func(c *gin.Context) {
		session, err := assistantSession(c, c.Query("environment"), "")
		if err != nil {
			writeError(c, err)
			return
		}
		item, err := s.GetConversation(requestContext(c), session, c.Param("id"))
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func ChatAssistant(s *service.AssistantService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req service.AssistantChatRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		session, err := assistantSession(c, req.Environment, req.Path)
		if err != nil {
			writeError(c, err)
			return
		}
		item, err := s.Chat(requestContext(c), session, req)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func ConfirmAssistantAction(s *service.AssistantService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			Environment string `json:"environment"`
		}
		_ = c.ShouldBindJSON(&req)
		session, err := assistantSession(c, req.Environment, "")
		if err != nil {
			writeError(c, err)
			return
		}
		item, err := s.Confirm(requestContext(c), session, c.Param("id"))
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func RejectAssistantAction(s *service.AssistantService) gin.HandlerFunc {
	return func(c *gin.Context) {
		session, err := assistantSession(c, "", "")
		if err != nil {
			writeError(c, err)
			return
		}
		item, err := s.Reject(requestContext(c), session, c.Param("id"))
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func ListAssistantMemories(s *service.AssistantService) gin.HandlerFunc {
	return func(c *gin.Context) {
		session, err := assistantSession(c, "", "")
		if err != nil {
			writeError(c, err)
			return
		}
		items, err := s.ListMemories(requestContext(c), session)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, items)
	}
}

func CreateAssistantMemory(s *service.AssistantService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			Content string `json:"content"`
			Kind    string `json:"kind"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		session, err := assistantSession(c, "", "")
		if err != nil {
			writeError(c, err)
			return
		}
		item, err := s.CreateMemory(requestContext(c), session, req.Content, req.Kind)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, item)
	}
}

func DeleteAssistantMemory(s *service.AssistantService) gin.HandlerFunc {
	return func(c *gin.Context) {
		session, err := assistantSession(c, "", "")
		if err != nil {
			writeError(c, err)
			return
		}
		if err := s.DeleteMemory(requestContext(c), session, c.Param("id")); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "deleted"})
	}
}
