package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

const (
	appStatusActive   = "active"
	appStatusDisabled = "disabled"
	defaultAppSlug    = "default"
	defaultAppName    = "Default App"
)

var appSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// AppStore persists consumer application identities.
type AppStore interface {
	Create(ctx context.Context, item *model.ConsumerApp) error
	Update(ctx context.Context, item *model.ConsumerApp) error
	Delete(ctx context.Context, id string) error
	GetByID(ctx context.Context, id string) (*model.ConsumerApp, error)
	GetDefault(ctx context.Context, tenantID string) (*model.ConsumerApp, error)
	List(ctx context.Context, tenantID string) ([]model.ConsumerApp, error)
	ListAll(ctx context.Context) ([]model.ConsumerApp, error)
}

// AppCredentialCounter reports active credentials bound to an App.
type AppCredentialCounter interface {
	CountActiveByApp(ctx context.Context, appID string) (int, error)
}

// AppKong creates and deletes Kong consumers that belong to Apps.
type AppKong interface {
	GetConsumer(ctx context.Context, usernameOrID string) (*kong.Consumer, error)
	CreateConsumerTagged(ctx context.Context, username, customID string, tags []string) (*kong.Consumer, error)
	DeleteConsumer(ctx context.Context, usernameOrID string) error
}

// AppService manages application identities that own credentials.
type AppService struct {
	store       AppStore
	credentials AppCredentialCounter
	kong        AppKong
	auditor     Auditor
}

func NewAppService(store AppStore, credentials AppCredentialCounter, k AppKong) *AppService {
	return &AppService{store: store, credentials: credentials, kong: k}
}

func (s *AppService) SetAuditor(auditor Auditor) {
	s.auditor = auditor
}

func DefaultConsumerUsername(tenantID string) string {
	return KongObjectName(tenantID, "consumer", "default")
}

func AppConsumerUsername(tenantID, slug string, isDefault bool) string {
	if isDefault || slug == defaultAppSlug {
		return DefaultConsumerUsername(tenantID)
	}
	return KongObjectName(tenantID, "app", slug)
}

func AppACLGroup(tenantID, slug string) string {
	return KongObjectName(tenantID, "acl", slug)
}

func decorateApp(item model.ConsumerApp) model.ConsumerApp {
	if item.KongUsername == "" {
		item.KongUsername = AppConsumerUsername(item.TenantID, item.Slug, item.IsDefault)
	}
	item.ACLGroup = AppACLGroup(item.TenantID, item.Slug)
	return item
}

func (s *AppService) List(ctx context.Context, tenantID string) ([]model.ConsumerApp, error) {
	if err := requireTenantID(tenantID); err != nil {
		return nil, err
	}
	if _, err := s.EnsureDefault(ctx, tenantID); err != nil {
		return nil, err
	}
	list, err := s.store.List(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	return decorateApps(list), nil
}

func (s *AppService) ListAll(ctx context.Context) ([]model.ConsumerApp, error) {
	list, err := s.store.ListAll(ctx)
	if err != nil {
		return nil, err
	}
	return decorateApps(list), nil
}

func decorateApps(list []model.ConsumerApp) []model.ConsumerApp {
	out := make([]model.ConsumerApp, 0, len(list))
	for i := range list {
		out = append(out, decorateApp(list[i]))
	}
	return out
}

// PluginConsumerTenant returns the tenant that owns an App.
func (s *AppService) PluginConsumerTenant(ctx context.Context, appID string) (string, error) {
	item, err := s.store.GetByID(ctx, appID)
	if err != nil {
		return "", err
	}
	return item.TenantID, nil
}

// ResolvePluginConsumer returns the Kong consumer ID for a tenant App, creating it when needed.
func (s *AppService) ResolvePluginConsumer(ctx context.Context, appID, tenantID string) (string, error) {
	item, err := s.store.GetByID(ctx, appID)
	if err != nil {
		return "", err
	}
	if item.TenantID != tenantID {
		return "", ErrForbidden
	}
	consumer, _, err := s.EnsureKongConsumer(ctx, item)
	if err != nil {
		return "", err
	}
	if consumer == nil || consumer.ID == "" {
		return "", fmt.Errorf("%w: kong consumer is required", ErrInvalid)
	}
	return consumer.ID, nil
}

func (s *AppService) Get(ctx context.Context, id, callerTenant string) (*model.ConsumerApp, error) {
	item, err := s.store.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := authorizeRead(ctx, item.TenantID, callerTenant); err != nil {
		return nil, err
	}
	decorated := decorateApp(*item)
	return &decorated, nil
}

func (s *AppService) EnsureDefault(ctx context.Context, tenantID string) (*model.ConsumerApp, error) {
	if err := requireTenantID(tenantID); err != nil {
		return nil, err
	}
	existing, err := s.store.GetDefault(ctx, tenantID)
	if err == nil {
		decorated := decorateApp(*existing)
		if existing.KongUsername == "" {
			existing.KongUsername = decorated.KongUsername
			if updateErr := s.store.Update(ctx, existing); updateErr != nil {
				return nil, updateErr
			}
			decorated.KongUsername = existing.KongUsername
		}
		return &decorated, nil
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return nil, err
	}
	item := &model.ConsumerApp{
		ID:           uuid.NewString(),
		TenantID:     tenantID,
		Name:         defaultAppName,
		Slug:         defaultAppSlug,
		Description:  "Migrated tenant default consumer",
		Status:       appStatusActive,
		IsDefault:    true,
		KongUsername: DefaultConsumerUsername(tenantID),
	}
	if err := s.store.Create(ctx, item); err != nil {
		if existing, getErr := s.store.GetDefault(ctx, tenantID); getErr == nil {
			decorated := decorateApp(*existing)
			return &decorated, nil
		}
		return nil, err
	}
	decorated := decorateApp(*item)
	return &decorated, nil
}

func (s *AppService) ResolveForIssue(ctx context.Context, tenantID, appID string) (*model.ConsumerApp, error) {
	if err := requireTenantID(tenantID); err != nil {
		return nil, err
	}
	var item *model.ConsumerApp
	var err error
	if strings.TrimSpace(appID) == "" {
		item, err = s.EnsureDefault(ctx, tenantID)
	} else {
		item, err = s.store.GetByID(ctx, appID)
	}
	if err != nil {
		return nil, err
	}
	if item.TenantID != tenantID {
		return nil, ErrForbidden
	}
	if item.Status != appStatusActive {
		return nil, fmt.Errorf("%w: app is not active", ErrInvalid)
	}
	decorated := decorateApp(*item)
	return &decorated, nil
}

func (s *AppService) SaveKongConsumer(ctx context.Context, item *model.ConsumerApp) error {
	return s.store.Update(ctx, item)
}

// EnsureKongConsumer creates or reuses the tenant-safe Kong consumer for an App.
func (s *AppService) EnsureKongConsumer(ctx context.Context, item *model.ConsumerApp) (*kong.Consumer, bool, error) {
	if s.kong == nil {
		return nil, false, fmt.Errorf("%w: kong client is required", ErrInvalid)
	}
	if item.KongUsername == "" {
		item.KongUsername = AppConsumerUsername(item.TenantID, item.Slug, item.IsDefault)
	}
	consumer, created, err := s.ensureConsumer(ctx, item)
	if err != nil {
		return nil, false, err
	}
	if item.KongConsumerID != consumer.ID {
		item.KongConsumerID = consumer.ID
		if err := s.store.Update(ctx, item); err != nil {
			return nil, created, err
		}
	}
	return consumer, created, nil
}

func (s *AppService) Create(ctx context.Context, item *model.ConsumerApp) (*model.ConsumerApp, error) {
	if err := s.prepare(item, true); err != nil {
		return nil, err
	}
	if _, err := s.EnsureDefault(ctx, item.TenantID); err != nil {
		return nil, err
	}
	if item.Slug == defaultAppSlug {
		return nil, fmt.Errorf("%w: slug default is reserved for the tenant default App", ErrInvalid)
	}
	if item.ID == "" {
		item.ID = uuid.NewString()
	}
	item.IsDefault = false
	item.KongUsername = AppConsumerUsername(item.TenantID, item.Slug, false)
	if err := s.store.Create(ctx, item); err != nil {
		return nil, err
	}
	if s.kong != nil {
		consumer, created, err := s.ensureConsumer(ctx, item)
		if err != nil {
			return nil, rolledBack(err, s.store.Delete(ctx, item.ID))
		}
		item.KongConsumerID = consumer.ID
		if err := s.store.Update(ctx, item); err != nil {
			if created {
				if delErr := s.kong.DeleteConsumer(ctx, consumer.ID); delErr != nil {
					err = fmt.Errorf("%w; kong consumer cleanup: %v", err, delErr)
				}
			}
			return nil, rolledBack(err, s.store.Delete(ctx, item.ID))
		}
	}
	if err := recordChange(ctx, s.auditor, "app.create", "app", item.ID, item.TenantID, nil, item); err != nil {
		return nil, err
	}
	decorated := decorateApp(*item)
	return &decorated, nil
}

func (s *AppService) Update(ctx context.Context, incoming *model.ConsumerApp, callerTenant string) (*model.ConsumerApp, error) {
	prev, err := s.store.GetByID(ctx, incoming.ID)
	if err != nil {
		return nil, err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return nil, err
	}
	next := *prev
	if strings.TrimSpace(incoming.Name) != "" {
		next.Name = incoming.Name
	}
	next.Description = incoming.Description
	if incoming.Status != "" {
		next.Status = incoming.Status
	}
	if incoming.Slug != "" && incoming.Slug != prev.Slug {
		return nil, fmt.Errorf("%w: app slug cannot change after create", ErrInvalid)
	}
	if err := s.prepare(&next, false); err != nil {
		return nil, err
	}
	if err := s.store.Update(ctx, &next); err != nil {
		return nil, err
	}
	if err := recordChange(ctx, s.auditor, "app.update", "app", next.ID, next.TenantID, prev, next); err != nil {
		return nil, err
	}
	decorated := decorateApp(next)
	return &decorated, nil
}

func (s *AppService) Delete(ctx context.Context, id, callerTenant string) error {
	prev, err := s.store.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := authorize(prev.TenantID, callerTenant); err != nil {
		return err
	}
	if prev.IsDefault {
		return fmt.Errorf("%w: the default App cannot be deleted", ErrInvalid)
	}
	if s.credentials != nil {
		n, err := s.credentials.CountActiveByApp(ctx, prev.ID)
		if err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("%w: revoke active credentials before deleting the App", ErrConflict)
		}
	}
	if s.kong != nil && prev.KongConsumerID != "" {
		if err := s.kong.DeleteConsumer(ctx, prev.KongConsumerID); err != nil && !kong.NotFound(err) {
			return err
		}
	} else if s.kong != nil && prev.KongUsername != "" {
		if err := s.kong.DeleteConsumer(ctx, prev.KongUsername); err != nil && !kong.NotFound(err) {
			return err
		}
	}
	if err := s.store.Delete(ctx, prev.ID); err != nil {
		return err
	}
	return recordChange(ctx, s.auditor, "app.delete", "app", prev.ID, prev.TenantID, prev, nil)
}

func (s *AppService) prepare(item *model.ConsumerApp, creating bool) error {
	if err := requireTenantID(item.TenantID); err != nil {
		return err
	}
	item.Name = strings.TrimSpace(item.Name)
	item.Slug = strings.TrimSpace(strings.ToLower(item.Slug))
	item.Description = strings.TrimSpace(item.Description)
	if item.Name == "" {
		return fmt.Errorf("%w: name is required", ErrInvalid)
	}
	if creating {
		if item.Slug == "" {
			item.Slug = appSlugFromName(item.Name)
		}
		if !appSlugPattern.MatchString(item.Slug) {
			return fmt.Errorf("%w: slug must be lowercase letters, digits, or hyphens", ErrInvalid)
		}
	}
	if item.Status == "" {
		item.Status = appStatusActive
	}
	if item.Status != appStatusActive && item.Status != appStatusDisabled {
		return fmt.Errorf("%w: status must be active or disabled", ErrInvalid)
	}
	return nil
}

func (s *AppService) ensureConsumer(ctx context.Context, item *model.ConsumerApp) (*kong.Consumer, bool, error) {
	resourceID := item.ID
	envTag := "app"
	if item.IsDefault {
		resourceID = item.TenantID
		envTag = "consumer"
	}
	existing, err := s.kong.GetConsumer(ctx, item.KongUsername)
	if err == nil {
		if ownErr := kongOwned(existing.Tags, item.TenantID, resourceID); ownErr != nil {
			return nil, false, ownErr
		}
		return existing, false, nil
	}
	var apiErr *kong.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusNotFound {
		return nil, false, err
	}
	created, err := s.kong.CreateConsumerTagged(ctx, item.KongUsername, item.TenantID, ownershipTags(item.TenantID, envTag, resourceID, time.Now().UTC()))
	if err != nil {
		return nil, false, err
	}
	return created, true, nil
}

func appSlugFromName(name string) string {
	var b strings.Builder
	prevHyphen := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevHyphen = false
		default:
			if !prevHyphen && b.Len() > 0 {
				b.WriteByte('-')
				prevHyphen = true
			}
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		return "app"
	}
	if len(slug) > 63 {
		return slug[:63]
	}
	return slug
}
