package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
	"github.com/google/uuid"
)

type CredentialService struct {
	repo *repository.CredentialRepo
	kong *kong.Client
}

func NewCredentialService(repo *repository.CredentialRepo, k *kong.Client) *CredentialService {
	return &CredentialService{repo: repo, kong: k}
}

func (s *CredentialService) Create(ctx context.Context, tenantID, name, createdBy string, expiresAt *time.Time) (string, error) {
	keyBytes := make([]byte, 24)
	if _, err := rand.Read(keyBytes); err != nil {
		return "", err
	}
	key := hex.EncodeToString(keyBytes)
	consumerName := fmtUsername(tenantID, name)
	if _, err := s.kong.CreateConsumer(ctx, consumerName, tenantID); err != nil {
		return "", err
	}
	if _, err := s.kong.CreateKeyAuth(ctx, consumerName, key); err != nil {
		return "", err
	}
	c := &model.Credential{
		ID: uuid.NewString(), TenantID: tenantID, Type: "api_key", Name: name,
		KeyHash: key, ConsumerID: consumerName, Status: "active", CreatedBy: createdBy, ExpiresAt: expiresAt, CreatedAt: time.Now(),
	}
	if err := s.repo.Create(ctx, c); err != nil {
		return "", err
	}
	return key, nil
}

func (s *CredentialService) List(ctx context.Context, tenantID string) ([]model.Credential, error) {
	return s.repo.ListByTenant(ctx, tenantID)
}

func (s *CredentialService) Revoke(ctx context.Context, id string) error {
	c, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := s.repo.Revoke(ctx, id); err != nil {
		return err
	}
	return s.kong.DeleteKeyAuth(ctx, c.ConsumerID, c.KeyHash)
}

func fmtUsername(parts ...string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += "-"
		}
		out += p
	}
	return out
}
