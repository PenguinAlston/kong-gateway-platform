package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

type AlertStore interface {
	Create(ctx context.Context, rule *model.AlertRule) error
	Update(ctx context.Context, rule *model.AlertRule) error
	Delete(ctx context.Context, id string) error
	Get(ctx context.Context, id string) (*model.AlertRule, error)
	List(ctx context.Context, tenantID string) ([]model.AlertRule, error)
	ListAll(ctx context.Context) ([]model.AlertRule, error)
}

type UsageSnapshot interface {
	Today(ctx context.Context, tenantID string) (requests, errors, latency int64, err error)
}

type AlertEventStore interface {
	InsertEvent(ctx context.Context, event *model.AlertEvent) error
	ListEvents(ctx context.Context, tenantID string, limit, offset int) ([]model.AlertEvent, int, error)
	ListAllEvents(ctx context.Context, limit, offset int) ([]model.AlertEvent, int, error)
	RecentEvents(ctx context.Context, tenantID string, since time.Time, limit int) ([]model.AlertEvent, int, error)
	RecentAllEvents(ctx context.Context, since time.Time, limit int) ([]model.AlertEvent, int, error)
	FiredSince(ctx context.Context, ruleID string, since time.Time) (bool, error)
}

type AlertService struct {
	repo    AlertStore
	events  AlertEventStore
	usage   UsageSnapshot
	auditor Auditor
	client  *http.Client
	mu      sync.Mutex
	fired   map[string]time.Time
}

func NewAlertService(repo AlertStore, usage UsageSnapshot) *AlertService {
	return &AlertService{
		repo:   repo,
		usage:  usage,
		client: &http.Client{Timeout: 5 * time.Second},
		fired:  map[string]time.Time{},
	}
}

func (s *AlertService) SetEventStore(events AlertEventStore) {
	s.events = events
}

func (s *AlertService) SetAuditor(auditor Auditor) {
	s.auditor = auditor
}

func (s *AlertService) List(ctx context.Context, tenantID string) ([]model.AlertRule, error) {
	if err := requireTenantID(tenantID); err != nil {
		return nil, err
	}
	return s.repo.List(ctx, tenantID)
}

func (s *AlertService) ListAll(ctx context.Context) ([]model.AlertRule, error) {
	return s.repo.ListAll(ctx)
}

func (s *AlertService) Create(ctx context.Context, rule *model.AlertRule) error {
	if err := prepareAlert(rule); err != nil {
		return err
	}
	if err := s.repo.Create(ctx, rule); err != nil {
		return err
	}
	return recordChange(ctx, s.auditor, "alert.create", "alert_rule", rule.ID, rule.TenantID, nil, rule)
}

func (s *AlertService) Update(ctx context.Context, incoming *model.AlertRule, callerTenant string, enabled *bool) error {
	current, err := s.repo.Get(ctx, incoming.ID)
	if err != nil {
		return err
	}
	if err := authorize(current.TenantID, callerTenant); err != nil {
		return err
	}
	next := *current
	if incoming.Name != "" {
		next.Name = incoming.Name
	}
	if incoming.Metric != "" {
		next.Metric = incoming.Metric
	}
	if incoming.Threshold != 0 {
		next.Threshold = incoming.Threshold
	}
	if incoming.WindowMinutes != 0 {
		next.WindowMinutes = incoming.WindowMinutes
	}
	if incoming.WebhookURL != "" {
		next.WebhookURL = incoming.WebhookURL
	}
	if enabled != nil {
		next.Enabled = *enabled
	}
	if err := prepareAlert(&next); err != nil {
		return err
	}
	if err := s.repo.Update(ctx, &next); err != nil {
		return err
	}
	*incoming = next
	return recordChange(ctx, s.auditor, "alert.update", "alert_rule", next.ID, next.TenantID, current, &next)
}

func (s *AlertService) Delete(ctx context.Context, id, callerTenant string) error {
	current, err := s.repo.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := authorize(current.TenantID, callerTenant); err != nil {
		return err
	}
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	return recordChange(ctx, s.auditor, "alert.delete", "alert_rule", current.ID, current.TenantID, current, nil)
}

func (s *AlertService) History(ctx context.Context, tenantID string, limit, offset int) ([]model.AlertEvent, int, error) {
	if s.events == nil {
		return []model.AlertEvent{}, 0, nil
	}
	if err := requireTenantID(tenantID); err != nil {
		return nil, 0, err
	}
	return s.events.ListEvents(ctx, tenantID, limit, offset)
}

func (s *AlertService) HistoryAll(ctx context.Context, limit, offset int) ([]model.AlertEvent, int, error) {
	if s.events == nil {
		return []model.AlertEvent{}, 0, nil
	}
	return s.events.ListAllEvents(ctx, limit, offset)
}

func (s *AlertService) Summary(ctx context.Context, tenantID string) (model.AlertSummary, error) {
	if s.events == nil {
		return model.AlertSummary{Items: []model.AlertEvent{}}, nil
	}
	var items []model.AlertEvent
	var total int
	var err error
	if tenantID == "" {
		items, total, err = s.events.RecentAllEvents(ctx, time.Now().UTC().Add(-24*time.Hour), 10)
	} else {
		items, total, err = s.events.RecentEvents(ctx, tenantID, time.Now().UTC().Add(-24*time.Hour), 10)
	}
	if err != nil {
		return model.AlertSummary{}, err
	}
	if items == nil {
		items = []model.AlertEvent{}
	}
	return model.AlertSummary{ActiveCount: total, Items: items}, nil
}

func (s *AlertService) Evaluate(ctx context.Context, rule *model.AlertRule) (bool, error) {
	requests, errors, latency, err := s.usage.Today(ctx, rule.TenantID)
	if err != nil {
		return false, err
	}
	fired, value, err := ShouldAlert(rule.Metric, rule.Threshold, requests, errors, latency)
	if err != nil || !fired {
		return fired, err
	}
	if s.recentlyFired(rule) {
		return false, nil
	}
	windowStart := time.Now().UTC().Add(-time.Duration(rule.WindowMinutes) * time.Minute)
	if s.events != nil && rule.ID != "" {
		fired, err := s.events.FiredSince(ctx, rule.ID, windowStart)
		if err != nil {
			return false, err
		}
		if fired {
			s.markFired(rule)
			return false, nil
		}
	}
	payload, err := json.Marshal(map[string]any{
		"rule_id": rule.ID, "name": rule.Name, "metric": rule.Metric,
		"threshold": rule.Threshold, "value": value, "tenant_id": rule.TenantID,
		"window_minutes": rule.WindowMinutes, "fired_at": time.Now().UTC(),
	})
	if err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rule.WebhookURL, bytes.NewReader(payload))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return false, err
	}
	if closeErr := resp.Body.Close(); closeErr != nil {
		return false, closeErr
	}
	if resp.StatusCode >= 300 {
		return false, fmt.Errorf("webhook status %d", resp.StatusCode)
	}
	s.markFired(rule)
	if s.events != nil {
		event := &model.AlertEvent{
			RuleID: rule.ID, TenantID: rule.TenantID, RuleName: rule.Name, Metric: rule.Metric,
			Threshold: rule.Threshold, Value: value, Status: "firing",
			Message: fmt.Sprintf("%s %s is %.2f (threshold %.2f)", rule.Name, rule.Metric, value, rule.Threshold),
			FiredAt: time.Now().UTC(),
		}
		if err := s.events.InsertEvent(ctx, event); err != nil {
			return false, err
		}
	}
	return true, nil
}

func (s *AlertService) EvaluateAll(ctx context.Context) error {
	rules, err := s.repo.ListAll(ctx)
	if err != nil {
		return err
	}
	for _, rule := range rules {
		if !rule.Enabled {
			continue
		}
		if _, err := s.Evaluate(ctx, &rule); err != nil {
			return err
		}
	}
	return nil
}

func ShouldAlert(metric string, threshold float64, requests, errors, latency int64) (bool, float64, error) {
	if requests <= 0 {
		return false, 0, nil
	}
	switch metric {
	case "error_rate":
		value := float64(errors) / float64(requests) * 100
		return value >= threshold, value, nil
	case "latency_ms":
		value := float64(latency) / float64(requests)
		return value >= threshold, value, nil
	default:
		return false, 0, fmt.Errorf("%w: metric must be error_rate or latency_ms", ErrInvalid)
	}
}

func prepareAlert(rule *model.AlertRule) error {
	if rule.TenantID == "" || rule.Name == "" || rule.WebhookURL == "" {
		return fmt.Errorf("%w: tenant_id, name, and webhook_url are required", ErrInvalid)
	}
	if rule.Metric != "error_rate" && rule.Metric != "latency_ms" {
		return fmt.Errorf("%w: metric must be error_rate or latency_ms", ErrInvalid)
	}
	if rule.WindowMinutes <= 0 {
		rule.WindowMinutes = 5
	}
	return nil
}

func (s *AlertService) recentlyFired(rule *model.AlertRule) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	last, ok := s.fired[rule.ID]
	if !ok {
		return false
	}
	return time.Since(last) < time.Duration(rule.WindowMinutes)*time.Minute
}

func (s *AlertService) markFired(rule *model.AlertRule) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fired[rule.ID] = time.Now()
}
