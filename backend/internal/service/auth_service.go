package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

const (
	minPasswordLength = 8
	tokenTTL          = 24 * time.Hour
)

type TokenRevoker interface {
	Revoke(ctx context.Context, jti string, ttl time.Duration) error
	Revoked(ctx context.Context, jti string) (bool, error)
}

type UserStore interface {
	FindByUsername(ctx context.Context, username string) (*model.User, error)
	Create(ctx context.Context, u *model.User) error
}

type AuthService struct {
	userRepo  UserStore
	jwtSecret string
	issuer    string
	audience  string
	revoker   TokenRevoker
	auditor   Auditor
}

func NewAuthService(userRepo UserStore, secret, issuer, audience string) *AuthService {
	if issuer == "" {
		issuer = "kong-gateway-platform"
	}
	if audience == "" {
		audience = "kong-gateway-console"
	}
	return &AuthService{userRepo: userRepo, jwtSecret: secret, issuer: issuer, audience: audience}
}

func (s *AuthService) SetAuditor(auditor Auditor) {
	s.auditor = auditor
}

func (s *AuthService) SetRevoker(revoker TokenRevoker) {
	s.revoker = revoker
}

func (s *AuthService) Issuer() string   { return s.issuer }
func (s *AuthService) Audience() string { return s.audience }

type LoginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type LoginResponse struct {
	Token string      `json:"token"`
	User  *model.User `json:"user"`
}

func (s *AuthService) Login(ctx context.Context, req LoginRequest) (*LoginResponse, error) {
	u, err := s.userRepo.FindByUsername(ctx, req.Username)
	if err != nil {
		return nil, errors.New("invalid credentials")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)); err != nil {
		return nil, errors.New("invalid credentials")
	}
	if u.Status != "active" {
		return nil, errors.New("account disabled")
	}
	tenantID := ""
	if u.TenantID != nil {
		tenantID = *u.TenantID
	}
	now := time.Now()
	claims := jwt.MapClaims{
		"sub":       u.ID,
		"username":  u.Username,
		"role":      u.Role,
		"tenant_id": tenantID,
		"iss":       s.issuer,
		"aud":       s.audience,
		"jti":       uuid.NewString(),
		"iat":       now.Unix(),
		"nbf":       now.Unix(),
		"exp":       now.Add(tokenTTL).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(s.jwtSecret))
	if err != nil {
		return nil, err
	}
	return &LoginResponse{Token: signed, User: u}, nil
}

func (s *AuthService) Logout(ctx context.Context, jti string, expiresAt time.Time) error {
	if s.revoker == nil || jti == "" {
		return nil
	}
	ttl := time.Until(expiresAt)
	if ttl <= 0 {
		ttl = time.Minute
	}
	return s.revoker.Revoke(ctx, jti, ttl)
}

func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(b), err
}

func ValidatePassword(password string) error {
	if len(password) < minPasswordLength {
		return fmt.Errorf("%w: password must be at least %d characters", ErrInvalid, minPasswordLength)
	}
	return nil
}

func (s *AuthService) EnsureAdmin(ctx context.Context, username, password string) error {
	if err := ValidatePassword(password); err != nil {
		return err
	}
	_, err := s.userRepo.FindByUsername(ctx, username)
	if err == nil {
		return nil
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	return s.userRepo.Create(ctx, &model.User{
		ID: uuid.NewString(), Username: username, PasswordHash: hash, Role: "platform_admin", Status: "active", CreatedAt: time.Now(),
	})
}

func (s *AuthService) CreateUser(ctx context.Context, username, password, role string, tenantID *string) (*model.User, error) {
	switch role {
	case "tenant_admin", "tenant_user":
	default:
		return nil, fmt.Errorf("%w: role must be tenant_admin or tenant_user", ErrInvalid)
	}
	if tenantID == nil || *tenantID == "" {
		return nil, fmt.Errorf("%w: tenant_id is required", ErrInvalid)
	}
	if err := ValidatePassword(password); err != nil {
		return nil, err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}
	user := &model.User{
		Username: username, PasswordHash: hash, Role: role, TenantID: tenantID, Status: "active",
	}
	if err := s.userRepo.Create(ctx, user); err != nil {
		return nil, err
	}
	if err := recordChange(ctx, s.auditor, "user.create", "user", user.ID, *tenantID, nil, user); err != nil {
		return nil, err
	}
	return user, nil
}
