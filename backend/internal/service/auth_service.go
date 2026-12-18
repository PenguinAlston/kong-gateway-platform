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

type AuthService struct {
	userRepo  *repository.UserRepo
	jwtSecret string
	auditor   Auditor
}

func NewAuthService(userRepo *repository.UserRepo, secret string) *AuthService {
	return &AuthService{userRepo: userRepo, jwtSecret: secret}
}

func (s *AuthService) SetAuditor(auditor Auditor) {
	s.auditor = auditor
}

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
	claims := jwt.MapClaims{
		"sub":       u.ID,
		"username":  u.Username,
		"role":      u.Role,
		"tenant_id": tenantID,
		"exp":       time.Now().Add(24 * time.Hour).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(s.jwtSecret))
	if err != nil {
		return nil, err
	}
	return &LoginResponse{Token: signed, User: u}, nil
}

func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(b), err
}

func (s *AuthService) EnsureAdmin(ctx context.Context, username, password string) error {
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
	if len(password) < 8 {
		return nil, fmt.Errorf("%w: password must be at least 8 characters", ErrInvalid)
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
