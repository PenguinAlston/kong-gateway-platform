package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type CredentialStore interface {
	Create(ctx context.Context, c *model.Credential) error
	Update(ctx context.Context, c *model.Credential) error
	Delete(ctx context.Context, id string) error
	GetByID(ctx context.Context, id string) (*model.Credential, error)
	List(ctx context.Context, tenantID string) ([]model.Credential, error)
	ActiveTypes(ctx context.Context, tenantID string) (map[string]bool, error)
}

type CredentialKong interface {
	GetConsumer(ctx context.Context, usernameOrID string) (*kong.Consumer, error)
	CreateConsumer(ctx context.Context, username, customID string) (*kong.Consumer, error)
	DeleteConsumer(ctx context.Context, usernameOrID string) error
	CreateKeyAuth(ctx context.Context, consumer, key string) (*kong.KeyAuth, error)
	DeleteKeyAuth(ctx context.Context, consumer, idOrKey string) error
	CreateJWT(ctx context.Context, consumer string, cred kong.JWTCredential) (*kong.JWTCredential, error)
	DeleteJWT(ctx context.Context, consumer, id string) error
}

type PluginEnsurer interface {
	EnsureTenantPlugins(ctx context.Context, tenantID, typ string) error
}

type IssuedCredential struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	Name       string `json:"name"`
	Secret     string `json:"secret"`
	Key        string `json:"key,omitempty"`
	KeyPrefix  string `json:"key_prefix"`
	SecretHint string `json:"secret_hint"`
}

type CredentialService struct {
	repo    CredentialStore
	kong    CredentialKong
	plugins PluginEnsurer
	auditor Auditor
}

func NewCredentialService(repo CredentialStore, k CredentialKong, plugins PluginEnsurer) *CredentialService {
	return &CredentialService{repo: repo, kong: k, plugins: plugins}
}

func (s *CredentialService) SetAuditor(auditor Auditor) {
	s.auditor = auditor
}

func (s *CredentialService) ActiveTypes(ctx context.Context, tenantID string) (map[string]bool, error) {
	return s.repo.ActiveTypes(ctx, tenantID)
}

func (s *CredentialService) List(ctx context.Context, tenantID string) ([]model.Credential, error) {
	return s.repo.List(ctx, tenantID)
}

func (s *CredentialService) Create(ctx context.Context, tenantID, name, typ, createdBy string, expiresAt *time.Time) (*IssuedCredential, error) {
	name = strings.TrimSpace(name)
	if tenantID == "" || name == "" {
		return nil, fmt.Errorf("%w: tenant_id and name are required", ErrInvalid)
	}
	if typ == "" {
		typ = "api_key"
	}
	if _, err := pluginNameForCredential(typ); err != nil {
		return nil, err
	}
	secret, keyID, prefix, hint, err := newCredentialMaterial(typ)
	if err != nil {
		return nil, err
	}
	cred := &model.Credential{
		TenantID:   tenantID,
		Type:       typ,
		Name:       name,
		KeyHash:    hashSecret(secret),
		KeyPrefix:  prefix,
		SecretHint: hint,
		Status:     "pending",
		CreatedBy:  createdBy,
		ExpiresAt:  expiresAt,
	}
	if err := s.repo.Create(ctx, cred); err != nil {
		return nil, err
	}
	consumerName := KongObjectName(tenantID, "consumer", "default")
	consumer, createdConsumer, err := s.ensureConsumer(ctx, consumerName, tenantID)
	if err != nil {
		return nil, s.rollbackCreate(ctx, cred, "", "", false, err)
	}
	kongID, err := s.createKongCredential(ctx, consumer.ID, typ, keyID, secret)
	if err != nil {
		return nil, s.rollbackCreate(ctx, cred, consumer.ID, "", createdConsumer, err)
	}
	cred.ConsumerID = consumer.ID
	cred.KongCredentialID = kongID
	cred.Status = "active"
	if err := s.repo.Update(ctx, cred); err != nil {
		return nil, s.rollbackCreate(ctx, cred, consumer.ID, kongID, createdConsumer, err)
	}
	if s.plugins != nil {
		if err := s.plugins.EnsureTenantPlugins(ctx, tenantID, typ); err != nil {
			return nil, s.rollbackCreate(ctx, cred, consumer.ID, kongID, createdConsumer, err)
		}
	}
	issued := &IssuedCredential{
		ID: cred.ID, Type: typ, Name: name, Secret: secret, Key: keyID, KeyPrefix: prefix, SecretHint: hint,
	}
	if err := recordChange(ctx, s.auditor, "credential.create", "credential", cred.ID, tenantID, nil, map[string]string{
		"id": cred.ID, "type": typ, "name": name, "key_prefix": prefix,
	}); err != nil {
		return nil, err
	}
	return issued, nil
}

func (s *CredentialService) Rotate(ctx context.Context, id, callerTenant, createdBy string) (*IssuedCredential, error) {
	current, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := authorize(current.TenantID, callerTenant); err != nil {
		return nil, err
	}
	if current.Status != "active" {
		return nil, fmt.Errorf("%w: credential is not active", ErrInvalid)
	}
	issued, err := s.Create(ctx, current.TenantID, current.Name, current.Type, createdBy, current.ExpiresAt)
	if err != nil {
		return nil, err
	}
	if err := s.Revoke(ctx, current.ID, callerTenant); err != nil {
		return nil, fmt.Errorf("replacement %s was issued but the previous credential was not revoked: %w", issued.ID, err)
	}
	return issued, nil
}

func (s *CredentialService) Revoke(ctx context.Context, id, callerTenant string) error {
	current, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := authorize(current.TenantID, callerTenant); err != nil {
		return err
	}
	if current.Status == "revoked" {
		return nil
	}
	previous := current.Status
	current.Status = "revoked"
	if err := s.repo.Update(ctx, current); err != nil {
		return err
	}
	if current.KongCredentialID == "" || current.ConsumerID == "" {
		return nil
	}
	var delErr error
	switch current.Type {
	case "jwt":
		delErr = s.kong.DeleteJWT(ctx, current.ConsumerID, current.KongCredentialID)
	default:
		delErr = s.kong.DeleteKeyAuth(ctx, current.ConsumerID, current.KongCredentialID)
	}
	if delErr != nil && !kong.NotFound(delErr) {
		current.Status = previous
		if rbErr := s.repo.Update(ctx, current); rbErr != nil {
			return rolledBack(delErr, rbErr)
		}
		return fmt.Errorf("%w; platform state rolled back", delErr)
	}
	return recordChange(ctx, s.auditor, "credential.revoke", "credential", current.ID, current.TenantID, map[string]string{"status": previous}, map[string]string{"status": "revoked"})
}

func (s *CredentialService) ensureConsumer(ctx context.Context, name, tenantID string) (*kong.Consumer, bool, error) {
	existing, err := s.kong.GetConsumer(ctx, name)
	if err == nil {
		return existing, false, nil
	}
	var apiErr *kong.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusNotFound {
		return nil, false, err
	}
	created, err := s.kong.CreateConsumer(ctx, name, tenantID)
	if err != nil {
		return nil, false, err
	}
	return created, true, nil
}

func (s *CredentialService) createKongCredential(ctx context.Context, consumerID, typ, keyID, secret string) (string, error) {
	switch typ {
	case "jwt":
		created, err := s.kong.CreateJWT(ctx, consumerID, kong.JWTCredential{Key: keyID, Secret: secret, Algorithm: "HS256"})
		if err != nil {
			return "", err
		}
		return created.ID, nil
	default:
		created, err := s.kong.CreateKeyAuth(ctx, consumerID, secret)
		if err != nil {
			return "", err
		}
		return created.ID, nil
	}
}

func (s *CredentialService) rollbackCreate(ctx context.Context, cred *model.Credential, consumerID, kongID string, deleteConsumer bool, cause error) error {
	if kongID != "" && consumerID != "" {
		var delErr error
		if cred.Type == "jwt" {
			delErr = s.kong.DeleteJWT(ctx, consumerID, kongID)
		} else {
			delErr = s.kong.DeleteKeyAuth(ctx, consumerID, kongID)
		}
		if delErr != nil {
			cause = fmt.Errorf("%w; kong credential cleanup: %v", cause, delErr)
		}
	}
	if deleteConsumer && consumerID != "" {
		if delErr := s.kong.DeleteConsumer(ctx, consumerID); delErr != nil {
			cause = fmt.Errorf("%w; kong consumer cleanup: %v", cause, delErr)
		}
	}
	if delErr := s.repo.Delete(ctx, cred.ID); delErr != nil {
		return rolledBack(cause, delErr)
	}
	return fmt.Errorf("%w; platform state rolled back", cause)
}

func newCredentialMaterial(typ string) (secret, keyID, prefix, hint string, err error) {
	secret, err = randomHex(24)
	if err != nil {
		return "", "", "", "", err
	}
	switch typ {
	case "jwt":
		keyID = uuid.NewString()
		hint = keyID
		if len(keyID) >= 8 {
			prefix = keyID[:8]
		} else {
			prefix = keyID
		}
	default:
		if len(secret) >= 8 {
			prefix = secret[:8]
		} else {
			prefix = secret
		}
		hint = prefix
	}
	return secret, keyID, prefix, hint, nil
}

func randomHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func hashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}
