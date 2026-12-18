package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/penguinalston/kong-gateway-platform/internal/model"
	"github.com/penguinalston/kong-gateway-platform/internal/repository"
	"github.com/penguinalston/kong-gateway-platform/internal/service"
	"github.com/penguinalston/kong-gateway-platform/pkg/response"
)

// AuthHandler handles authentication endpoints.
type AuthHandler struct {
	authService *service.AuthService
	userRepo    *repository.UserRepository
	auditRepo   *repository.AuditRepository
}

// NewAuthHandler creates a new AuthHandler.
func NewAuthHandler(authService *service.AuthService, userRepo *repository.UserRepository, auditRepo *repository.AuditRepository) *AuthHandler {
	return &AuthHandler{
		authService: authService,
		userRepo:    userRepo,
		auditRepo:   auditRepo,
	}
}

// LoginRequest is the request body for login.
type LoginRequest struct {
	TenantSlug string `json:"tenant_slug" binding:"required"`
	Username   string `json:"username" binding:"required"`
	Password   string `json:"password" binding:"required,min=6"`
}

// RegisterRequest is the request body for tenant self-registration.
type RegisterRequest struct {
	TenantName  string `json:"tenant_name" binding:"required,min=2,max=128"`
	TenantSlug  string `json:"tenant_slug" binding:"required,min=2,max=64"`
	Username    string `json:"username" binding:"required,min=2,max=64"`
	Email       string `json:"email" binding:"required,email"`
	Password    string `json:"password" binding:"required,min=8"`
	DisplayName string `json:"display_name"`
}

// Login handles POST /api/v1/auth/login.
func (h *AuthHandler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid request: "+err.Error())
		return
	}

	user, token, err := h.authService.Login(c.Request.Context(), req.TenantSlug, req.Username, req.Password)
	if err != nil {
		response.Error(c, http.StatusUnauthorized, err.Error())
		return
	}

	// Audit log (best-effort, non-blocking)
	go h.auditRepo.Create(c.Request.Context(), &model.AuditLog{
		TenantID:     user.TenantID,
		UserID:       user.ID,
		Action:       "user.login",
		ResourceType: "user",
		ResourceID:   user.ID.String(),
		IPAddress:    c.ClientIP(),
		UserAgent:    c.Request.UserAgent(),
	})

	response.Success(c, gin.H{
		"token": token,
		"user": gin.H{
			"id":           user.ID,
			"username":     user.Username,
			"email":        user.Email,
			"display_name": user.DisplayName,
			"role":         user.Role,
			"tenant_id":    user.TenantID,
		},
	})
}

// Register handles POST /api/v1/auth/register.
// Creates a new tenant + first tenant_admin user in one transaction.
func (h *AuthHandler) Register(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, http.StatusBadRequest, "invalid request: "+err.Error())
		return
	}

	tenant, user, err := h.authService.Register(c.Request.Context(), service.RegisterInput{
		TenantName:  req.TenantName,
		TenantSlug:  req.TenantSlug,
		Username:    req.Username,
		Email:       req.Email,
		Password:    req.Password,
		DisplayName: req.DisplayName,
	})
	if err != nil {
		response.Error(c, http.StatusConflict, err.Error())
		return
	}

	response.Success(c, gin.H{
		"tenant": gin.H{
			"id":   tenant.ID,
			"name": tenant.Name,
			"slug": tenant.Slug,
		},
		"user": gin.H{
			"id":       user.ID,
			"username": user.Username,
			"role":     user.Role,
		},
		"message": "registration successful, please login",
	})
}

// Me handles GET /api/v1/auth/me.
func (h *AuthHandler) Me(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		response.Error(c, http.StatusUnauthorized, "not authenticated")
		return
	}

	uid, ok := userID.(uuid.UUID)
	if !ok {
		response.Error(c, http.StatusInternalServerError, "invalid user context")
		return
	}

	user, err := h.userRepo.FindByID(c.Request.Context(), uid)
	if err != nil {
		response.Error(c, http.StatusNotFound, "user not found")
		return
	}

	response.Success(c, gin.H{
		"id":           user.ID,
		"username":     user.Username,
		"email":        user.Email,
		"display_name": user.DisplayName,
		"role":         user.Role,
		"tenant_id":    user.TenantID,
		"last_login":  user.LastLoginAt,
	})
}

// Ensure unused import doesn't break build in skeleton phase.
var _ = time.Now