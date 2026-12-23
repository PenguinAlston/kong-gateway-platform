package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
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

const hmacHashPrefix = "hmac-sha256:"

type CredentialStore interface {
	Create(ctx context.Context, c *model.Credential) error
	Update(ctx context.Context, c *model.Credential) error
	Delete(ctx context.Context, id string) error
	GetByID(ctx context.Context, id string) (*model.Credential, error)
	List(ctx context.Context, tenantID string) ([]model.Credential, error)
	ListAll(ctx context.Context) ([]model.Credential, error)
	ActiveTypes(ctx context.Context, tenantID string) (map[string]bool, error)
	CountActiveByApp(ctx context.Context, appID string) (int, error)
}

// AppIssuer resolves the App that should own a newly issued credential.
type AppIssuer interface {
	ResolveForIssue(ctx context.Context, tenantID, appID string) (*model.ConsumerApp, error)
	EnsureKongConsumer(ctx context.Context, item *model.ConsumerApp) (*kong.Consumer, bool, error)
}

type CredentialKong interface {
	GetConsumer(ctx context.Context, usernameOrID string) (*kong.Consumer, error)
	CreateConsumer(ctx context.Context, username, customID string) (*kong.Consumer, error)
	CreateConsumerTagged(ctx context.Context, username, customID string, tags []string) (*kong.Consumer, error)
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
	AppID      string `json:"app_id,omitempty"`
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
	apps    AppIssuer
	hashKey []byte
	auditor Auditor
}

func NewCredentialService(repo CredentialStore, k CredentialKong, plugins PluginEnsurer, hashSecret string) *CredentialService {
	return &CredentialService{repo: repo, kong: k, plugins: plugins, hashKey: []byte(hashSecret)}
}

func (s *CredentialService) SetAuditor(auditor Auditor) {
	s.auditor = auditor
}

func (s *CredentialService) SetApps(apps AppIssuer) {
	s.apps = apps
}

func (s *CredentialService) CountActiveByApp(ctx context.Context, appID string) (int, error) {
	return s.repo.CountActiveByApp(ctx, appID)
}

func (s *CredentialService) ActiveTypes(ctx context.Context, tenantID string) (map[string]bool, error) {
	return s.repo.ActiveTypes(ctx, tenantID)
}

func (s *CredentialService) List(ctx context.Context, tenantID string) ([]model.Credential, error) {
	if err := requireTenantID(tenantID); err != nil {
		return nil, err
	}
	return s.repo.List(ctx, tenantID)
}

func (s *CredentialService) ListAll(ctx context.Context) ([]model.Credential, error) {
	return s.repo.ListAll(ctx)
}

func (s *CredentialService) Create(ctx context.Context, tenantID, name, typ, createdBy string, expiresAt *time.Time) (*IssuedCredential, error) {
	return s.CreateForApp(ctx, tenantID, "", name, typ, createdBy, expiresAt)
}

func (s *CredentialService) CreateForApp(ctx context.Context, tenantID, appID, name, typ, createdBy string, expiresAt *time.Time) (*IssuedCredential, error) {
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
	var app *model.ConsumerApp
	if s.apps != nil {
		app, err = s.apps.ResolveForIssue(ctx, tenantID, appID)
		if err != nil {
			return nil, err
		}
	}
	cred := &model.Credential{
		TenantID:   tenantID,
		Type:       typ,
		Name:       name,
		KeyHash:    s.hashSecret(secret),
		KeyPrefix:  prefix,
		SecretHint: hint,
		Status:     "pending",
		CreatedBy:  createdBy,
		ExpiresAt:  expiresAt,
	}
	if app != nil {
		cred.AppID = app.ID
		cred.AppName = app.Name
	}
	if err := s.repo.Create(ctx, cred); err != nil {
		return nil, err
	}
	var consumer *kong.Consumer
	var createdConsumer bool
	if app != nil {
		consumer, createdConsumer, err = s.apps.EnsureKongConsumer(ctx, app)
	} else {
		consumerName := DefaultConsumerUsername(tenantID)
		consumer, createdConsumer, err = s.ensureConsumer(ctx, consumerName, tenantID)
	}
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
		ID: cred.ID, AppID: cred.AppID, Type: typ, Name: name, Secret: secret, Key: keyID, KeyPrefix: prefix, SecretHint: hint,
	}
	if err := recordChange(ctx, s.auditor, "credential.create", "credential", cred.ID, tenantID, nil, map[string]string{
		"id": cred.ID, "app_id": cred.AppID, "type": typ, "name": name, "key_prefix": prefix,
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
	issued, err := s.CreateForApp(ctx, current.TenantID, current.AppID, current.Name, current.Type, createdBy, current.ExpiresAt)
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
		if ownErr := kongOwned(existing.Tags, tenantID, tenantID); ownErr != nil {
			return nil, false, ownErr
		}
		return existing, false, nil
	}
	var apiErr *kong.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusNotFound {
		return nil, false, err
	}
	created, err := s.kong.CreateConsumerTagged(ctx, name, tenantID, ownershipTags(tenantID, "consumer", tenantID, time.Now().UTC()))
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

func (s *CredentialService) hashSecret(secret string) string {
	return HashAPIKey(s.hashKey, secret)
}

// HashAPIKey returns a server-keyed HMAC-SHA256 digest for newly issued secrets.
func HashAPIKey(key []byte, secret string) string {
	mac := hmac.New(sha256.New, key)
	if _, err := mac.Write([]byte(secret)); err != nil {
		return ""
	}
	return hmacHashPrefix + hex.EncodeToString(mac.Sum(nil))
}

// VerifyAPIKey accepts current HMAC digests and legacy unsalted SHA-256 hashes.
func VerifyAPIKey(key []byte, stored, secret string) bool {
	if stored == "" || secret == "" {
		return false
	}
	if strings.HasPrefix(stored, hmacHashPrefix) {
		want := HashAPIKey(key, secret)
		return hmac.Equal([]byte(stored), []byte(want))
	}
	sum := sha256.Sum256([]byte(secret))
	legacy := hex.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(stored), []byte(legacy)) == 1
}
