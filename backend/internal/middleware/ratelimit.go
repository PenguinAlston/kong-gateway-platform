package middleware

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
)

// RateLimiter decides whether a key is still within its quota.
type RateLimiter interface {
	Allow(ctx context.Context, key string) (bool, error)
}

type redisLimiter struct {
	client *redis.Client
	limit  int
	window time.Duration
	prefix string
}

func newRedisLimiter(client *redis.Client, limit int, window time.Duration, prefix string) *redisLimiter {
	return &redisLimiter{client: client, limit: limit, window: window, prefix: prefix}
}

func (l *redisLimiter) Allow(ctx context.Context, key string) (bool, error) {
	redisKey := l.prefix + key
	count, err := l.client.Incr(ctx, redisKey).Result()
	if err != nil {
		return false, err
	}
	if count == 1 {
		if err := l.client.Expire(ctx, redisKey, l.window).Err(); err != nil {
			return false, err
		}
	}
	return count <= int64(l.limit), nil
}

type memoryLimiter struct {
	inner *ipLimiter
}

func (l *memoryLimiter) Allow(_ context.Context, key string) (bool, error) {
	return l.inner.allow(key), nil
}

type fallbackLimiter struct {
	primary  RateLimiter
	fallback RateLimiter
}

func (l *fallbackLimiter) Allow(ctx context.Context, key string) (bool, error) {
	if l.primary != nil {
		ok, err := l.primary.Allow(ctx, key)
		if err == nil {
			return ok, nil
		}
		log.Printf("rate limiter redis unavailable, using process-local fallback: %v", err)
	}
	return l.fallback.Allow(ctx, key)
}

// NewLoginRateLimiter prefers Redis so limits are shared across replicas.
// When Redis is missing or errors, a process-local limiter is used.
func NewLoginRateLimiter(client *redis.Client) RateLimiter {
	local := &memoryLimiter{inner: newIPLimiter(loginRateLimit, loginRateWindow)}
	if client == nil {
		return local
	}
	return &fallbackLimiter{
		primary:  newRedisLimiter(client, loginRateLimit, loginRateWindow, "ratelimit:login:"),
		fallback: local,
	}
}

// LoginRateLimit caps POST /auth/login attempts per client IP.
func LoginRateLimit(limiter RateLimiter) gin.HandlerFunc {
	if limiter == nil {
		limiter = NewLoginRateLimiter(nil)
	}
	return func(c *gin.Context) {
		ok, err := limiter.Allow(c.Request.Context(), c.ClientIP())
		if err != nil {
			Abort(c, http.StatusServiceUnavailable, "rate_limited", "rate limiter unavailable")
			return
		}
		if !ok {
			Abort(c, http.StatusTooManyRequests, "rate_limited", "too many login attempts")
			return
		}
		c.Next()
	}
}
