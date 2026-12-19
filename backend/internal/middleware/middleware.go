package middleware

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const (
	activeTenantKey    = "active_tenant_id"
	maxRequestIDLen    = 128
	loginRateLimit     = 10
	loginRateWindow    = time.Minute
	DefaultJWTIssuer   = "kong-gateway-platform"
	DefaultJWTAudience = "kong-gateway-console"
)

// TokenRevoker reports whether a JWT ID has been revoked.
type TokenRevoker interface {
	Revoked(ctx context.Context, jti string) (bool, error)
}

// AuthOptions configures JWT verification.
type AuthOptions struct {
	Secret   string
	Issuer   string
	Audience string
	Revoker  TokenRevoker
}

// CORS enforces an explicit origin allowlist. Wildcard origins are never emitted.
func CORS(allowed []string) gin.HandlerFunc {
	allow := make(map[string]struct{}, len(allowed))
	for _, origin := range allowed {
		origin = strings.TrimRight(strings.TrimSpace(origin), "/")
		if origin == "" || origin == "*" {
			continue
		}
		allow[origin] = struct{}{}
	}
	return func(c *gin.Context) {
		c.Header("Vary", "Origin")
		origin := strings.TrimSpace(c.GetHeader("Origin"))
		if origin == "" {
			if c.Request.Method == http.MethodOptions {
				c.AbortWithStatus(http.StatusNoContent)
				return
			}
			c.Next()
			return
		}
		if _, ok := allow[origin]; !ok {
			Abort(c, http.StatusForbidden, "cors_forbidden", "origin not allowed")
			return
		}
		c.Header("Access-Control-Allow-Origin", origin)
		c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Authorization,Content-Type,X-Tenant-ID,X-Request-ID")
		c.Header("Access-Control-Expose-Headers", "X-Request-ID")
		c.Header("Access-Control-Max-Age", "600")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := sanitizeRequestID(c.GetHeader("X-Request-ID"))
		if id == "" {
			id = uuid.NewString()
		}
		c.Set("request_id", id)
		c.Header("X-Request-ID", id)
		c.Next()
	}
}

func sanitizeRequestID(raw string) string {
	id := strings.TrimSpace(raw)
	if id == "" || len(id) > maxRequestIDLen {
		return ""
	}
	for _, r := range id {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.' {
			continue
		}
		return ""
	}
	return id
}

func Auth(opts AuthOptions) gin.HandlerFunc {
	issuer := opts.Issuer
	if issuer == "" {
		issuer = DefaultJWTIssuer
	}
	audience := opts.Audience
	if audience == "" {
		audience = DefaultJWTAudience
	}
	return func(c *gin.Context) {
		h := c.GetHeader("Authorization")
		if h == "" || !strings.HasPrefix(h, "Bearer ") {
			Abort(c, http.StatusUnauthorized, "unauthorized", "missing token")
			return
		}
		tokenStr := strings.TrimPrefix(h, "Bearer ")
		token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
			if t.Method != jwt.SigningMethodHS256 {
				return nil, fmt.Errorf("unexpected signing method")
			}
			return []byte(opts.Secret), nil
		}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithIssuer(issuer), jwt.WithAudience(audience))
		if err != nil || !token.Valid {
			Abort(c, http.StatusUnauthorized, "unauthorized", "invalid token")
			return
		}
		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			Abort(c, http.StatusUnauthorized, "unauthorized", "invalid token")
			return
		}
		jti := claimString(claims, "jti")
		if jti == "" {
			Abort(c, http.StatusUnauthorized, "unauthorized", "invalid token")
			return
		}
		if opts.Revoker != nil {
			revoked, revErr := opts.Revoker.Revoked(c.Request.Context(), jti)
			if revErr != nil {
				Abort(c, http.StatusUnauthorized, "unauthorized", "invalid token")
				return
			}
			if revoked {
				Abort(c, http.StatusUnauthorized, "unauthorized", "token revoked")
				return
			}
		}
		c.Set("user_id", claimString(claims, "sub"))
		c.Set("username", claimString(claims, "username"))
		c.Set("role", claimString(claims, "role"))
		c.Set("tenant_id", claimString(claims, "tenant_id"))
		c.Set("jti", jti)
		if exp, ok := claimUnix(claims, "exp"); ok {
			c.Set("token_exp", exp)
		}
		c.Next()
	}
}

// LoginRateLimit caps POST /auth/login attempts per client IP.
func LoginRateLimit() gin.HandlerFunc {
	limiter := newIPLimiter(loginRateLimit, loginRateWindow)
	return func(c *gin.Context) {
		if !limiter.allow(c.ClientIP()) {
			Abort(c, http.StatusTooManyRequests, "rate_limited", "too many login attempts")
			return
		}
		c.Next()
	}
}

type ipLimiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	hits   map[string][]time.Time
}

func newIPLimiter(limit int, window time.Duration) *ipLimiter {
	return &ipLimiter{limit: limit, window: window, hits: map[string][]time.Time{}}
}

func (l *ipLimiter) allow(ip string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-l.window)
	kept := l.hits[ip][:0]
	for _, ts := range l.hits[ip] {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= l.limit {
		l.hits[ip] = kept
		return false
	}
	l.hits[ip] = append(kept, now)
	return true
}

// TenantScope resolves and validates the active tenant for the request.
// Tenant users cannot override their JWT tenant. Platform admins select a tenant
// through X-Tenant-ID or tenant_id; mismatched header/query/path values are rejected.
func TenantScope() gin.HandlerFunc {
	return func(c *gin.Context) {
		role := c.GetString("role")
		header := strings.TrimSpace(c.GetHeader("X-Tenant-ID"))
		query := strings.TrimSpace(c.Query("tenant_id"))
		if header != "" && query != "" && header != query {
			Abort(c, http.StatusBadRequest, "invalid", "X-Tenant-ID and tenant_id do not match")
			return
		}
		requested := header
		if requested == "" {
			requested = query
		}

		switch role {
		case "platform_admin":
			if pathTenant := tenantPathID(c); pathTenant != "" && requested != "" && pathTenant != requested {
				Abort(c, http.StatusForbidden, "forbidden", "tenant path does not match the selected tenant")
				return
			}
			if requested == "" {
				requested = tenantPathID(c)
			}
			c.Set(activeTenantKey, requested)
		case "tenant_admin", "tenant_user":
			own := strings.TrimSpace(c.GetString("tenant_id"))
			if own == "" {
				Abort(c, http.StatusForbidden, "forbidden", "tenant context is required")
				return
			}
			if requested != "" && requested != own {
				Abort(c, http.StatusForbidden, "forbidden", "tenant override is not allowed")
				return
			}
			if pathTenant := tenantPathID(c); pathTenant != "" && pathTenant != own {
				Abort(c, http.StatusForbidden, "forbidden", "tenant path does not match the authenticated tenant")
				return
			}
			c.Set(activeTenantKey, own)
		default:
			Abort(c, http.StatusForbidden, "forbidden", "forbidden")
			return
		}
		c.Next()
	}
}

func tenantPathID(c *gin.Context) string {
	path := c.FullPath()
	if path == "/api/v1/tenants/:id" || path == "/api/v1/tenants/:id/quota" {
		return strings.TrimSpace(c.Param("id"))
	}
	return ""
}

// ActiveTenant returns the tenant verified by TenantScope.
func ActiveTenant(c *gin.Context) string {
	return strings.TrimSpace(c.GetString(activeTenantKey))
}

func claimString(claims jwt.MapClaims, key string) string {
	value, ok := claims[key]
	if !ok || value == nil {
		return ""
	}
	text, ok := value.(string)
	if !ok {
		return ""
	}
	return text
}

func claimUnix(claims jwt.MapClaims, key string) (time.Time, bool) {
	value, ok := claims[key]
	if !ok || value == nil {
		return time.Time{}, false
	}
	switch typed := value.(type) {
	case float64:
		return time.Unix(int64(typed), 0), true
	case int64:
		return time.Unix(typed, 0), true
	default:
		return time.Time{}, false
	}
}

func RequireRole(roles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		role, _ := c.Get("role")
		for _, r := range roles {
			if role == r {
				c.Next()
				return
			}
		}
		Abort(c, http.StatusForbidden, "forbidden", "forbidden")
	}
}

// RequireWriter blocks read-only tenant users and platform admins who have not selected a tenant.
func RequireWriter() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !AllowWrite(c) {
			return
		}
		c.Next()
	}
}

// AllowWrite reports whether the caller may mutate resources.
// tenant_user is always forbidden. platform_admin must have a verified active tenant.
func AllowWrite(c *gin.Context) bool {
	role := c.GetString("role")
	switch role {
	case "tenant_admin":
		if ActiveTenant(c) == "" && strings.TrimSpace(c.GetString("tenant_id")) == "" {
			Abort(c, http.StatusForbidden, "forbidden", "tenant context is required")
			return false
		}
		return true
	case "platform_admin":
		if ActiveTenant(c) == "" && strings.TrimSpace(c.GetHeader("X-Tenant-ID")) == "" && strings.TrimSpace(c.Query("tenant_id")) == "" {
			Abort(c, http.StatusBadRequest, "invalid", "select a tenant before writing")
			return false
		}
		return true
	default:
		Abort(c, http.StatusForbidden, "forbidden", "forbidden")
		return false
	}
}
