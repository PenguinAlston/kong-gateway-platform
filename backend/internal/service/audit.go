package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log"
	"sort"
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

type auditCounter interface {
	Count(ctx context.Context, filter model.AuditFilter) (int, error)
}

func (s *AuditService) List(ctx context.Context, filter model.AuditFilter) ([]model.AuditLog, error) {
	return s.repo.List(ctx, filter)
}

func (s *AuditService) Page(ctx context.Context, filter model.AuditFilter) (model.AuditPage, error) {
	if filter.Limit <= 0 {
		filter.Limit = 50
	}
	if filter.Limit > 200 {
		filter.Limit = 200
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	items, err := s.repo.List(ctx, filter)
	if err != nil {
		return model.AuditPage{}, err
	}
	if items == nil {
		items = []model.AuditLog{}
	}
	for i := range items {
		items[i].Changes = DiffAudit(items[i].Before, items[i].After)
	}
	total := len(items)
	if counter, ok := s.repo.(auditCounter); ok {
		total, err = counter.Count(ctx, filter)
		if err != nil {
			return model.AuditPage{}, err
		}
	}
	return model.AuditPage{Items: items, Total: total, Limit: filter.Limit, Offset: filter.Offset}, nil
}

func (s *AuditService) Export(ctx context.Context, filter model.AuditFilter, format string) (model.AuditExport, error) {
	if format != "csv" && format != "json" {
		return model.AuditExport{}, fmt.Errorf("%w: format must be csv or json", ErrInvalid)
	}
	filter.Limit = 5000
	filter.Offset = 0
	items, err := s.repo.List(ctx, filter)
	if err != nil {
		return model.AuditExport{}, err
	}
	for i := range items {
		items[i].Changes = DiffAudit(items[i].Before, items[i].After)
	}
	if format == "json" {
		raw, err := json.MarshalIndent(items, "", "  ")
		if err != nil {
			return model.AuditExport{}, err
		}
		return model.AuditExport{Format: "json", Filename: "audit-logs.json", Content: string(raw)}, nil
	}
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	if err := writer.Write([]string{"created_at", "username", "user_id", "action", "resource_type", "resource_id", "changes"}); err != nil {
		return model.AuditExport{}, err
	}
	for _, item := range items {
		changes, err := json.Marshal(item.Changes)
		if err != nil {
			return model.AuditExport{}, err
		}
		if err := writer.Write([]string{
			item.CreatedAt.Format(time.RFC3339),
			item.Username,
			item.UserID,
			item.Action,
			item.ResourceType,
			item.ResourceID,
			string(changes),
		}); err != nil {
			return model.AuditExport{}, err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return model.AuditExport{}, err
	}
	return model.AuditExport{Format: "csv", Filename: "audit-logs.csv", Content: buf.String()}, nil
}

func DiffAudit(before, after json.RawMessage) []model.FieldChange {
	left := decodeAuditValue(before)
	right := decodeAuditValue(after)
	leftMap, leftOK := left.(map[string]any)
	rightMap, rightOK := right.(map[string]any)
	if !leftOK && !rightOK {
		if sameValue(left, right) {
			return []model.FieldChange{}
		}
		return []model.FieldChange{{Field: "$", Before: left, After: right}}
	}
	if leftMap == nil {
		leftMap = map[string]any{}
	}
	if rightMap == nil {
		rightMap = map[string]any{}
	}
	keys := make([]string, 0, len(leftMap)+len(rightMap))
	seen := map[string]bool{}
	for key := range leftMap {
		seen[key] = true
		keys = append(keys, key)
	}
	for key := range rightMap {
		if !seen[key] {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	changes := make([]model.FieldChange, 0)
	for _, key := range keys {
		if key == "password_hash" || key == "key_hash" {
			continue
		}
		if sameValue(leftMap[key], rightMap[key]) {
			continue
		}
		changes = append(changes, model.FieldChange{Field: key, Before: leftMap[key], After: rightMap[key]})
	}
	return changes
}

func decodeAuditValue(raw json.RawMessage) any {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return string(raw)
	}
	return value
}

func recordChange(ctx context.Context, auditor Auditor, action, resourceType, resourceID, tenantID string, before, after any) error {
	if err := recordChangeStrict(ctx, auditor, action, resourceType, resourceID, tenantID, before, after); err != nil {
		log.Printf("audit record failed after successful %s %s %s: %v", action, resourceType, resourceID, err)
	}
	return nil
}

func recordChangeStrict(ctx context.Context, auditor Auditor, action, resourceType, resourceID, tenantID string, before, after any) error {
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
