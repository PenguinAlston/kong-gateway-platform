package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

// Healthz is a liveness probe. It stays backward-compatible with earlier deploys.
func Healthz() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	}
}

// Readyz reports whether Postgres, Redis, and Kong are reachable.
func Readyz(db *repository.DB, redisClient *redis.Client, kongClient *kong.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
		defer cancel()

		checks := gin.H{}
		ready := true
		if db == nil || db.Pool == nil {
			checks["postgres"] = "unavailable"
			ready = false
		} else if err := db.Pool.Ping(ctx); err != nil {
			checks["postgres"] = "unavailable"
			ready = false
		} else {
			checks["postgres"] = "ok"
		}
		if redisClient == nil {
			checks["redis"] = "unavailable"
			ready = false
		} else if err := redisClient.Ping(ctx).Err(); err != nil {
			checks["redis"] = "unavailable"
			ready = false
		} else {
			checks["redis"] = "ok"
		}
		if kongClient == nil {
			checks["kong"] = "unavailable"
			ready = false
		} else if err := kongClient.Healthy(ctx); err != nil {
			checks["kong"] = "unavailable"
			ready = false
		} else {
			checks["kong"] = "ok"
		}
		status := http.StatusOK
		state := "ok"
		if !ready {
			status = http.StatusServiceUnavailable
			state = "unavailable"
		}
		c.JSON(status, gin.H{"status": state, "checks": checks})
	}
}
