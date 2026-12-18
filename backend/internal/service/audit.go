package service

import (
	"context"
	"encoding/json"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type Actor struct {
	UserID    string
	Username  string
	Role      string
	TenantID  string
	IP        string
	UserAgent string
}

type actorContextKey struct{}

func WithActor(ctx context.Context, actor Actor) context.Context {
	return context.WithValue(ctx, actorContextKey{}, actor)
}

func ActorFrom(ctx context.Context) Actor {
	actor, _ := ctx.Value(actorContextKey{}).(Actor)
	return actor
}

type Auditor interface {
	Record(ctx context.Context, entry model.AuditLog) error
}

type AuditStore interface {
	Create(ctx context.Context, entry *model.AuditLog) error
	List(ctx context.Context, filter model.AuditFilter) ([]model.AuditLog, error)
}

type AuditService struct {
	repo AuditStore
}

func NewAuditService(repo AuditStore) *AuditService {
	return &AuditService{repo: repo}
}

func (s *AuditService) Record(ctx context.Context, entry model.AuditLog) error {
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now().UTC()
	}
	return s.repo.Create(ctx, &entry)
}

func (s *AuditService) List(ctx context.Context, filter model.AuditFilter) ([]model.AuditLog, error) {
	return s.repo.List(ctx, filter)
}

func recordChange(ctx context.Context, auditor Auditor, action, resourceType, resourceID, tenantID string, before, after any) error {
	if auditor == nil {
		return nil
	}
	actor := ActorFrom(ctx)
	if tenantID == "" {
		tenantID = actor.TenantID
	}
	beforeRaw, err := json.Marshal(before)
	if err != nil {
		return err
	}
	afterRaw, err := json.Marshal(after)
	if err != nil {
		return err
	}
	return auditor.Record(ctx, model.AuditLog{
		TenantID:     tenantID,
		UserID:       actor.UserID,
		Username:     actor.Username,
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		Before:       beforeRaw,
		After:        afterRaw,
		IP:           actor.IP,
		UserAgent:    actor.UserAgent,
	})
}
