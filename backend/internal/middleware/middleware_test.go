package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func TestAuthPropagatesClaims(t *testing.T) {
	gin.SetMode(gin.TestMode)
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"sub":       "user-1",
		"username":  "ada",
		"role":      "tenant_admin",
		"tenant_id": "tenant-1",
		"iss":       DefaultJWTIssuer,
		"aud":       DefaultJWTAudience,
		"jti":       "token-1",
		"exp":       time.Now().Add(time.Hour).Unix(),
	})
	signed, err := token.SignedString([]byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.Use(Auth(AuthOptions{Secret: "secret"}))
	r.GET("/protected", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"user_id":   c.GetString("user_id"),
			"username":  c.GetString("username"),
			"role":      c.GetString("role"),
			"tenant_id": c.GetString("tenant_id"),
		})
	})
	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+signed)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, part := range []string{"user-1", "ada", "tenant_admin", "tenant-1"} {
		if !strings.Contains(body, part) {
			t.Fatalf("body %s missing %s", body, part)
		}
	}
}

func TestAuthRejectsUnexpectedSigningMethod(t *testing.T) {
	gin.SetMode(gin.TestMode)
	token := jwt.NewWithClaims(jwt.SigningMethodHS384, jwt.MapClaims{
		"sub": "user-1",
		"exp": time.Now().Add(time.Hour).Unix(),
	})
	signed, err := token.SignedString([]byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.Use(Auth(AuthOptions{Secret: "secret"}))
	r.GET("/protected", func(c *gin.Context) { c.Status(http.StatusOK) })
	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+signed)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestRequireWriter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name   string
		role   string
		header string
		query  string
		want   int
	}{
		{name: "tenant user", role: "tenant_user", want: http.StatusForbidden},
		{name: "unknown role", role: "guest", want: http.StatusForbidden},
		{name: "platform admin without tenant", role: "platform_admin", want: http.StatusBadRequest},
		{name: "platform admin header", role: "platform_admin", header: "tenant-1", want: http.StatusNoContent},
		{name: "platform admin query", role: "platform_admin", query: "tenant-1", want: http.StatusNoContent},
		{name: "tenant admin", role: "tenant_admin", want: http.StatusNoContent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := gin.New()
			r.Use(func(c *gin.Context) {
				c.Set("role", tt.role)
				if tt.role == "tenant_admin" {
					c.Set("tenant_id", "tenant-1")
					c.Set("active_tenant_id", "tenant-1")
				}
				c.Next()
			})
			r.POST("/services", RequireWriter(), func(c *gin.Context) {
				c.Status(http.StatusNoContent)
			})
			target := "/services"
			if tt.query != "" {
				target += "?tenant_id=" + tt.query
			}
			req := httptest.NewRequest(http.MethodPost, target, nil)
			if tt.header != "" {
				req.Header.Set("X-Tenant-ID", tt.header)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("status = %d body %s, want %d", rec.Code, rec.Body.String(), tt.want)
			}
		})
	}
}

func TestCORSAllowlist(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(CORS([]string{"http://localhost:5173"}))
	r.GET("/healthz", func(c *gin.Context) { c.Status(http.StatusOK) })

	allowed := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	allowed.Header.Set("Origin", "http://localhost:5173")
	allowedRec := httptest.NewRecorder()
	r.ServeHTTP(allowedRec, allowed)
	if allowedRec.Code != http.StatusOK {
		t.Fatalf("allowed status = %d", allowedRec.Code)
	}
	if got := allowedRec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("allow origin = %q", got)
	}
	if got := allowedRec.Header().Get("Vary"); got != "Origin" {
		t.Fatalf("vary = %q", got)
	}

	denied := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	denied.Header.Set("Origin", "https://evil.example")
	deniedRec := httptest.NewRecorder()
	r.ServeHTTP(deniedRec, denied)
	if deniedRec.Code != http.StatusForbidden {
		t.Fatalf("denied status = %d body %s", deniedRec.Code, deniedRec.Body.String())
	}
	if deniedRec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("disallowed origin must not receive ACAO")
	}

	preflight := httptest.NewRequest(http.MethodOptions, "/healthz", nil)
	preflight.Header.Set("Origin", "http://localhost:5173")
	preflightRec := httptest.NewRecorder()
	r.ServeHTTP(preflightRec, preflight)
	if preflightRec.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d", preflightRec.Code)
	}
}

func TestTenantScopeRejectsForgedTenant(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("role", "tenant_admin")
		c.Set("tenant_id", "tenant-1")
		c.Next()
	})
	r.Use(TenantScope())
	r.GET("/services", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"tenant": ActiveTenant(c)})
	})

	req := httptest.NewRequest(http.MethodGet, "/services", nil)
	req.Header.Set("X-Tenant-ID", "tenant-2")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d body %s", rec.Code, rec.Body.String())
	}

	okReq := httptest.NewRequest(http.MethodGet, "/services", nil)
	okReq.Header.Set("X-Tenant-ID", "tenant-1")
	okRec := httptest.NewRecorder()
	r.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("matched tenant status = %d", okRec.Code)
	}
	if !strings.Contains(okRec.Body.String(), "tenant-1") {
		t.Fatalf("body = %s", okRec.Body.String())
	}
}

func TestTenantScopePlatformAdminRequiresConsistentSelection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("role", "platform_admin")
		c.Next()
	})
	r.Use(TenantScope())
	r.GET("/services", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"tenant": ActiveTenant(c)})
	})

	mismatch := httptest.NewRequest(http.MethodGet, "/services?tenant_id=tenant-2", nil)
	mismatch.Header.Set("X-Tenant-ID", "tenant-1")
	mismatchRec := httptest.NewRecorder()
	r.ServeHTTP(mismatchRec, mismatch)
	if mismatchRec.Code != http.StatusBadRequest {
		t.Fatalf("mismatch status = %d", mismatchRec.Code)
	}

	selected := httptest.NewRequest(http.MethodGet, "/services", nil)
	selected.Header.Set("X-Tenant-ID", "tenant-9")
	selectedRec := httptest.NewRecorder()
	r.ServeHTTP(selectedRec, selected)
	if selectedRec.Code != http.StatusOK || !strings.Contains(selectedRec.Body.String(), "tenant-9") {
		t.Fatalf("selected body = %s status %d", selectedRec.Body.String(), selectedRec.Code)
	}
}

func TestRequireRole(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("role", "tenant_user")
		c.Next()
	})
	r.POST("/tenants", RequireRole("platform_admin"), func(c *gin.Context) {
		c.Status(http.StatusCreated)
	})
	req := httptest.NewRequest(http.MethodPost, "/tenants", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d", rec.Code)
	}
}
