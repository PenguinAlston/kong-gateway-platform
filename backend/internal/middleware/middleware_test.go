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
		"exp":       time.Now().Add(time.Hour).Unix(),
	})
	signed, err := token.SignedString([]byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.Use(Auth("secret"))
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
	r.Use(Auth("secret"))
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
