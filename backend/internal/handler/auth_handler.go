package handler

import (
	"net/http"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/pkg/response"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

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
func Login(authService *service.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req LoginRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Error(c, http.StatusBadRequest, "invalid request: "+err.Error())
			return
		}

		user, token, err := authService.Login(c.Request.Context(), service.LoginRequest{
			TenantSlug: req.TenantSlug,
			Username:   req.Username,
			Password:   req.Password,
		})
		if err != nil {
			response.Error(c, http.StatusUnauthorized, err.Error())
			return
		}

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
}

// Register handles POST /api/v1/auth/register.
func Register(authService *service.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req RegisterRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			response.Error(c, http.StatusBadRequest, "invalid request: "+err.Error())
			return
		}

		tenant, user, err := authService.Register(c.Request.Context(), service.RegisterInput{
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
}

// Me handles GET /api/v1/auth/me.
func Me(userRepo *repository.UserRepo) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, exists := c.Get("user_id")
		if !exists {
			response.Error(c, http.StatusUnauthorized, "not authenticated")
			return
		}

		uid, ok := userID.(string)
		if !ok {
			response.Error(c, http.StatusInternalServerError, "invalid user context")
			return
		}

		user, err := userRepo.FindByID(c.Request.Context(), uid)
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
}

// Ensure model import is used for audit log types in future extensions.
var _ = model.User{}