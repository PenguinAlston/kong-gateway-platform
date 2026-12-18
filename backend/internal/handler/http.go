package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func stringFrom(c *gin.Context, key string) string {
	value, ok := c.Get(key)
	if !ok || value == nil {
		return ""
	}
	text, ok := value.(string)
	if !ok {
		return ""
	}
	return text
}

func caller(c *gin.Context) (tenantID, userID string, err error) {
	role := stringFrom(c, "role")
	own := stringFrom(c, "tenant_id")
	userID = stringFrom(c, "user_id")
	if role == "platform_admin" {
		if header := strings.TrimSpace(c.GetHeader("X-Tenant-ID")); header != "" {
			return header, userID, nil
		}
		if query := strings.TrimSpace(c.Query("tenant_id")); query != "" {
			return query, userID, nil
		}
		return "", userID, nil
	}
	if own == "" {
		return "", userID, service.ErrInvalid
	}
	return own, userID, nil
}

func requestContext(c *gin.Context) context.Context {
	return service.WithActor(c.Request.Context(), service.Actor{
		UserID:    stringFrom(c, "user_id"),
		Username:  stringFrom(c, "username"),
		Role:      stringFrom(c, "role"),
		TenantID:  stringFrom(c, "tenant_id"),
		IP:        c.ClientIP(),
		UserAgent: c.Request.UserAgent(),
	})
}

func writeError(c *gin.Context, err error) {
	var pgErr *pgconn.PgError
	var apiErr *kong.APIError
	switch {
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	case errors.Is(err, service.ErrForbidden):
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
	case errors.Is(err, service.ErrConflict):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, service.ErrInvalid):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.As(err, &pgErr) && pgErr.Code == "23505":
		c.JSON(http.StatusConflict, gin.H{"error": "resource already exists"})
	case errors.As(err, &apiErr):
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}
