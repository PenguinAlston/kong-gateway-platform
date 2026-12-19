package service

import (
	"context"
	"testing"

	"github.com/golang-jwt/jwt/v5"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

type memUsers struct {
	user *model.User
}

func (m *memUsers) FindByUsername(ctx context.Context, username string) (*model.User, error) {
	if m.user != nil && m.user.Username == username {
		copy := *m.user
		return &copy, nil
	}
	return nil, repository.ErrNotFound
}

func (m *memUsers) Create(ctx context.Context, u *model.User) error {
	copy := *u
	m.user = &copy
	return nil
}

func TestValidatePasswordRejectsShortValues(t *testing.T) {
	if err := ValidatePassword("short"); err == nil {
		t.Fatal("expected short password to fail")
	}
	if err := ValidatePassword("admin123"); err != nil {
		t.Fatalf("admin123 should pass length check: %v", err)
	}
}

func TestEnsureAdminRejectsShortPassword(t *testing.T) {
	svc := NewAuthService(&memUsers{}, "test-secret", "issuer-1", "aud-1")
	if err := svc.EnsureAdmin(context.Background(), "admin", "short"); err == nil {
		t.Fatal("expected short admin password to fail")
	}
}

func TestLoginTokenClaims(t *testing.T) {
	hash, err := HashPassword("password1")
	if err != nil {
		t.Fatal(err)
	}
	users := &memUsers{user: &model.User{
		ID: "user-1", Username: "ada", PasswordHash: hash, Role: "tenant_admin", Status: "active",
	}}
	svc := NewAuthService(users, "test-secret", "issuer-1", "aud-1")
	resp, err := svc.Login(context.Background(), LoginRequest{Username: "ada", Password: "password1"})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := jwt.Parse(resp.Token, func(token *jwt.Token) (interface{}, error) {
		return []byte("test-secret"), nil
	}, jwt.WithIssuer("issuer-1"), jwt.WithAudience("aud-1"))
	if err != nil {
		t.Fatal(err)
	}
	claims := parsed.Claims.(jwt.MapClaims)
	if claims["iss"] != "issuer-1" {
		t.Fatalf("iss = %#v", claims["iss"])
	}
	if claims["jti"] == "" || claims["jti"] == nil {
		t.Fatal("missing jti")
	}
	aud, err := claims.GetAudience()
	if err != nil {
		t.Fatal(err)
	}
	if len(aud) != 1 || aud[0] != "aud-1" {
		t.Fatalf("aud = %#v", aud)
	}
}
