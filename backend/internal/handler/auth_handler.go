package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

// Login handles POST /api/v1/auth/login.
func Login(authService *service.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req service.LoginRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			writeJSONError(c, http.StatusBadRequest, "invalid", "invalid request: "+err.Error())
			return
		}

		resp, err := authService.Login(c.Request.Context(), req)
		if err != nil {
			writeJSONError(c, http.StatusUnauthorized, "unauthorized", err.Error())
			return
		}

		user := resp.User
		c.JSON(http.StatusOK, gin.H{
			"token": resp.Token,
			"user": gin.H{
				"id":        user.ID,
				"username":  user.Username,
				"role":      user.Role,
				"tenant_id": user.TenantID,
				"status":    user.Status,
			},
		})
	}
}

func CreateUser(authService *service.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, userID, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		role := stringFrom(c, "role")
		var req struct {
			TenantID string `json:"tenant_id"`
			Username string `json:"username"`
			Password string `json:"password"`
			Role     string `json:"role"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		if role != "platform_admin" {
			req.TenantID = tenantID
		} else if req.TenantID == "" {
			req.TenantID = tenantID
		} else if tenantID != "" && req.TenantID != tenantID {
			writeError(c, service.ErrForbidden)
			return
		}
		if req.Role == "" {
			req.Role = "tenant_user"
		}
		if req.Role == "platform_admin" {
			writeJSONError(c, http.StatusForbidden, "forbidden", "forbidden")
			return
		}
		user, err := authService.CreateUser(requestContext(c), req.Username, req.Password, req.Role, &req.TenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, gin.H{
			"id": user.ID, "username": user.Username, "role": user.Role, "tenant_id": user.TenantID, "created_by": userID,
		})
	}
}

func ListUsers(userRepo *repository.UserRepo) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var list []model.User
		if platformAdminGlobal(c) {
			list, err = userRepo.ListAll(c.Request.Context())
		} else {
			list, err = userRepo.List(c.Request.Context(), tenantID)
		}
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

// Logout handles POST /api/v1/auth/logout and revokes the current JWT ID.
func Logout(authService *service.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		jti := stringFrom(c, "jti")
		expiresAt := time.Now().Add(24 * time.Hour)
		if value, ok := c.Get("token_exp"); ok {
			if parsed, ok := value.(time.Time); ok {
				expiresAt = parsed
			}
		}
		if err := authService.Logout(c.Request.Context(), jti, expiresAt); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "logged_out"})
	}
}

// Me handles GET /api/v1/auth/me.
func Me(userRepo *repository.UserRepo) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, exists := c.Get("user_id")
		if !exists {
			writeJSONError(c, http.StatusUnauthorized, "unauthorized", "not authenticated")
			return
		}

		uid, ok := userID.(string)
		if !ok {
			writeJSONError(c, http.StatusInternalServerError, "internal", "invalid user context")
			return
		}

		user, err := userRepo.FindByID(c.Request.Context(), uid)
		if err != nil {
			writeJSONError(c, http.StatusNotFound, "not_found", "user not found")
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"code": 0,
			"data": gin.H{
				"id":         user.ID,
				"username":   user.Username,
				"role":       user.Role,
				"tenant_id":  user.TenantID,
				"status":     user.Status,
				"created_at": user.CreatedAt,
			},
		})
	}
}
