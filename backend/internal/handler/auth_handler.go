package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

// Login handles POST /api/v1/auth/login.
func Login(authService *service.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req service.LoginRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "error": "invalid request: " + err.Error()})
			return
		}

		resp, err := authService.Login(c.Request.Context(), req)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"code": 401, "error": err.Error()})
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
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if role != "platform_admin" {
			req.TenantID = tenantID
		} else if req.TenantID == "" {
			req.TenantID = tenantID
		}
		if req.Role == "" {
			req.Role = "tenant_user"
		}
		if req.Role == "platform_admin" {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return
		}
		user, err := authService.CreateUser(c.Request.Context(), req.Username, req.Password, req.Role, &req.TenantID)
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
		list, err := userRepo.List(c.Request.Context(), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

// Me handles GET /api/v1/auth/me.
func Me(userRepo *repository.UserRepo) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, exists := c.Get("user_id")
		if !exists {
			c.JSON(http.StatusUnauthorized, gin.H{"code": 401, "error": "not authenticated"})
			return
		}

		uid, ok := userID.(string)
		if !ok {
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "error": "invalid user context"})
			return
		}

		user, err := userRepo.FindByID(c.Request.Context(), uid)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"code": 404, "error": "user not found"})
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
