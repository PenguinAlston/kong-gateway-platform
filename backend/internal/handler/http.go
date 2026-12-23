package handler

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/middleware"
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
	userID = stringFrom(c, "user_id")
	tenantID = middleware.ActiveTenant(c)
	if tenantID == "" {
		tenantID = stringFrom(c, "tenant_id")
	}
	if role == "platform_admin" {
		return tenantID, userID, nil
	}
	if tenantID == "" {
		return "", userID, service.ErrInvalid
	}
	return tenantID, userID, nil
}

func platformAdminGlobal(c *gin.Context) bool {
	tenantID, _, err := caller(c)
	return err == nil && tenantID == "" && stringFrom(c, "role") == "platform_admin"
}

func scopedTenant(c *gin.Context, bodyTenant string) (string, error) {
	tenantID, _, err := caller(c)
	if err != nil {
		return "", err
	}
	bodyTenant = strings.TrimSpace(bodyTenant)
	if bodyTenant != "" && tenantID != "" && bodyTenant != tenantID {
		return "", service.ErrForbidden
	}
	if tenantID == "" {
		return "", fmt.Errorf("%w: tenant required", service.ErrInvalid)
	}
	return tenantID, nil
}

func requestContext(c *gin.Context) context.Context {
	tenantID, _, _ := caller(c)
	ctx := service.WithActor(c.Request.Context(), service.Actor{
		UserID:    stringFrom(c, "user_id"),
		Username:  stringFrom(c, "username"),
		Role:      stringFrom(c, "role"),
		TenantID:  tenantID,
		IP:        c.ClientIP(),
		UserAgent: c.Request.UserAgent(),
	})
	return service.WithRequestID(ctx, c.GetString("request_id"))
}

func writeJSONError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"error": message, "code": code})
}

func writeBindError(c *gin.Context, err error) {
	writeJSONError(c, http.StatusBadRequest, "invalid", err.Error())
}

func writeError(c *gin.Context, err error) {
	var pgErr *pgconn.PgError
	var apiErr *kong.APIError
	switch {
	case errors.Is(err, repository.ErrNotFound):
		writeJSONError(c, http.StatusNotFound, "not_found", "not found")
	case errors.Is(err, repository.ErrTenantRequired):
		writeJSONError(c, http.StatusBadRequest, "invalid", "tenant_id is required")
	case errors.Is(err, service.ErrForbidden):
		writeJSONError(c, http.StatusForbidden, "forbidden", "forbidden")
	case errors.Is(err, service.ErrConflict):
		writeJSONError(c, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, service.ErrInvalid):
		writeJSONError(c, http.StatusBadRequest, "invalid", err.Error())
	case errors.As(err, &pgErr) && pgErr.Code == "23505":
		writeJSONError(c, http.StatusConflict, "conflict", "resource already exists")
	case errors.As(err, &apiErr):
		writeJSONError(c, http.StatusBadGateway, "kong_error", "kong admin api request failed")
	default:
		log.Printf("internal error: %v", err)
		writeJSONError(c, http.StatusInternalServerError, "internal", "internal error")
	}
}
