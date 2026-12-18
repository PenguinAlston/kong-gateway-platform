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
}

type UsageSnapshot interface {
	Today(ctx context.Context, tenantID string) (requests, errors, latency int64, err error)
}

type AlertService struct {
	repo   AlertStore
	usage  UsageSnapshot
	client *http.Client
	mu     sync.Mutex
	fired  map[string]time.Time
}

func NewAlertService(repo AlertStore, usage UsageSnapshot) *AlertService {
	return &AlertService{
		repo:   repo,
		usage:  usage,
		client: &http.Client{Timeout: 5 * time.Second},
		fired:  map[string]time.Time{},
	}
}

func (s *AlertService) List(ctx context.Context, tenantID string) ([]model.AlertRule, error) {
	return s.repo.List(ctx, tenantID)
}

func (s *AlertService) Create(ctx context.Context, rule *model.AlertRule) error {
	if err := prepareAlert(rule); err != nil {
		return err
	}
	return s.repo.Create(ctx, rule)
}

func (s *AlertService) Delete(ctx context.Context, id, callerTenant string) error {
	current, err := s.repo.Get(ctx, id)
	if err != nil {
		return err
	}
	if err := authorize(current.TenantID, callerTenant); err != nil {
		return err
	}
	return s.repo.Delete(ctx, id)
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
	return true, nil
}

func (s *AlertService) EvaluateAll(ctx context.Context) error {
	rules, err := s.repo.List(ctx, "")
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
