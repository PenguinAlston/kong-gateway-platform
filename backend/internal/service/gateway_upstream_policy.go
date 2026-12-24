package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

const (
	defaultKongTimeoutMs = 60000
	defaultKongRetries   = 5
	maxKongRetries       = 10
	kongOSSVersion       = "3.9.5"
)

// GatewayUpstreamCapabilities reports what Kong 3.9.5 OSS can execute.
func GatewayUpstreamCapabilities() model.GatewayUpstreamCapabilities {
	return model.GatewayUpstreamCapabilities{
		KongVersion: kongOSSVersion,
		Algorithms: []model.GatewayCapability{
			{ID: "round-robin", Supported: true},
			{ID: "consistent-hashing", Supported: true},
			{ID: "least-connections", Supported: true},
			{ID: "latency", Supported: true, Reason: "Kong ignores Target weights for latency"},
			{ID: "sticky-sessions", Supported: false, Reason: "Kong 3.9.5 OSS rejects sticky-sessions; it requires 3.11+"},
		},
		ActiveHealthChecks:  true,
		PassiveHealthChecks: true,
		TargetHealth:        true,
		ServiceTimeouts:     true,
		ServiceRetries:      true,
		MethodAwareRetries:  false,
		Draining:            false,
		TargetMetrics:       false,
	}
}

func kongAlgorithmSupported(algorithm string) bool {
	switch algorithm {
	case "round-robin", "consistent-hashing", "least-connections", "latency":
		return true
	default:
		return false
	}
}

func validateHashField(value, field string) error {
	switch value {
	case "none", "consumer", "ip", "header", "cookie":
		return nil
	default:
		return fmt.Errorf("%w: %s must be none, consumer, ip, header, or cookie", ErrInvalid, field)
	}
}

func prepareHealthCheck(item *model.GatewayHealthCheck) error {
	if item.ActiveType == "" {
		item.ActiveType = "http"
	}
	switch item.ActiveType {
	case "http", "https", "tcp":
	default:
		return fmt.Errorf("%w: active health check type must be http, https, or tcp", ErrInvalid)
	}
	if item.ActiveHTTPPath == "" {
		item.ActiveHTTPPath = "/"
	}
	if !strings.HasPrefix(item.ActiveHTTPPath, "/") {
		return fmt.Errorf("%w: active_http_path must start with /", ErrInvalid)
	}
	if item.ActiveTimeout == 0 {
		item.ActiveTimeout = 1
	}
	if item.ActiveEnabled {
		if item.HealthyInterval <= 0 {
			item.HealthyInterval = 5
		}
		if item.UnhealthyInterval <= 0 {
			item.UnhealthyInterval = 5
		}
		if item.HealthySuccesses <= 0 {
			item.HealthySuccesses = 2
		}
		if item.UnhealthyHTTPFailures <= 0 {
			item.UnhealthyHTTPFailures = 3
		}
		if item.UnhealthyTCPFailures <= 0 {
			item.UnhealthyTCPFailures = 3
		}
		if item.UnhealthyTimeouts <= 0 {
			item.UnhealthyTimeouts = 3
		}
	}
	if item.PassiveEnabled {
		if item.PassiveSuccesses <= 0 {
			item.PassiveSuccesses = 2
		}
		if item.PassiveHTTPFailures <= 0 {
			item.PassiveHTTPFailures = 3
		}
		if item.PassiveTCPFailures <= 0 {
			item.PassiveTCPFailures = 3
		}
		if item.PassiveTimeouts <= 0 {
			item.PassiveTimeouts = 3
		}
	}
	if err := validateTimeoutSeconds(item.ActiveTimeout, "active_timeout"); err != nil {
		return err
	}
	if item.ActiveEnabled {
		if err := validateTimeoutSeconds(item.HealthyInterval, "healthy_interval"); err != nil {
			return err
		}
		if err := validateTimeoutSeconds(item.UnhealthyInterval, "unhealthy_interval"); err != nil {
			return err
		}
	}
	return nil
}

func prepareFailoverTimeouts(connect, write, read, retries *int) error {
	if *connect == 0 {
		*connect = defaultKongTimeoutMs
	}
	if *write == 0 {
		*write = defaultKongTimeoutMs
	}
	if *read == 0 {
		*read = defaultKongTimeoutMs
	}
	if *retries == 0 {
		*retries = defaultKongRetries
	}
	if err := validateTimeoutMs(*connect, "connect_timeout"); err != nil {
		return err
	}
	if err := validateTimeoutMs(*write, "write_timeout"); err != nil {
		return err
	}
	if err := validateTimeoutMs(*read, "read_timeout"); err != nil {
		return err
	}
	if *retries < 0 || *retries > maxKongRetries {
		return fmt.Errorf("%w: retries must be between 0 and %d", ErrInvalid, maxKongRetries)
	}
	return nil
}

func validateTimeoutMs(value int, field string) error {
	if value < 1 || value > 600000 {
		return fmt.Errorf("%w: %s must be between 1 and 600000 milliseconds", ErrInvalid, field)
	}
	return nil
}

func validateTimeoutSeconds(value int, field string) error {
	if value < 1 || value > 65535 {
		return fmt.Errorf("%w: %s must be between 1 and 65535 seconds", ErrInvalid, field)
	}
	return nil
}

func kongTargetWeight(item *model.GatewayTarget) int {
	if item == nil || !item.Enabled || item.Status == "disabled" {
		return 0
	}
	return item.Weight
}

func kongUpstreamBody(item *model.GatewayUpstream) kong.Upstream {
	body := kong.Upstream{
		Name:             KongObjectName(item.TenantID, item.Environment, item.Name),
		Algorithm:        item.Algorithm,
		Slots:            item.Slots,
		HashOn:           item.HashOn,
		HashOnHeader:     item.HashOnHeader,
		HashFallback:     item.HashFallback,
		HashOnCookie:     item.HashOnCookie,
		HashOnCookiePath: item.HashOnCookiePath,
		HostHeader:       item.HostHeader,
		Healthchecks:     kongHealthchecks(item.HealthCheck),
		Tags:             ownershipTags(item.TenantID, item.Environment, item.ID, item.UpdatedAt),
	}
	return body
}

func kongHealthchecks(item model.GatewayHealthCheck) *kong.Healthchecks {
	activeIntervalHealthy, activeIntervalUnhealthy := 0, 0
	activeSuccesses, httpFailures, tcpFailures, timeouts := 0, 0, 0, 0
	if item.ActiveEnabled {
		activeIntervalHealthy = item.HealthyInterval
		activeIntervalUnhealthy = item.UnhealthyInterval
		activeSuccesses = item.HealthySuccesses
		httpFailures = item.UnhealthyHTTPFailures
		tcpFailures = item.UnhealthyTCPFailures
		timeouts = item.UnhealthyTimeouts
	}
	passiveSuccesses, passiveHTTP, passiveTCP, passiveTimeouts := 0, 0, 0, 0
	if item.PassiveEnabled {
		passiveSuccesses = item.PassiveSuccesses
		passiveHTTP = item.PassiveHTTPFailures
		passiveTCP = item.PassiveTCPFailures
		passiveTimeouts = item.PassiveTimeouts
	}
	verify := true
	return &kong.Healthchecks{
		Active: &kong.ActiveHealthcheck{
			Type:                   item.ActiveType,
			Timeout:                item.ActiveTimeout,
			Concurrency:            10,
			HTTPPath:               item.ActiveHTTPPath,
			HTTPSVerifyCertificate: &verify,
			Healthy: kong.ActiveHealthThreshold{
				Interval:     activeIntervalHealthy,
				Successes:    activeSuccesses,
				HTTPStatuses: defaultInts(item.ActiveHealthyHTTPStatuses, []int{200, 302}),
			},
			Unhealthy: kong.ActiveHealthThreshold{
				Interval:     activeIntervalUnhealthy,
				HTTPFailures: httpFailures,
				TCPFailures:  tcpFailures,
				Timeouts:     timeouts,
				HTTPStatuses: defaultInts(item.ActiveUnhealthyHTTPStatuses, []int{429, 404, 500, 501, 502, 503, 504, 505}),
			},
		},
		Passive: &kong.PassiveHealthcheck{
			Type: "http",
			Healthy: kong.PassiveHealthThreshold{
				Successes:    passiveSuccesses,
				HTTPStatuses: defaultInts(item.PassiveHealthyHTTPStatuses, []int{200, 201, 202, 203, 204, 205, 206, 207, 208, 226, 300, 301, 302, 303, 304, 305, 306, 307, 308}),
			},
			Unhealthy: kong.PassiveHealthThreshold{
				HTTPFailures: passiveHTTP,
				TCPFailures:  passiveTCP,
				Timeouts:     passiveTimeouts,
				HTTPStatuses: defaultInts(item.PassiveUnhealthyHTTPStatuses, []int{429, 500, 503}),
			},
		},
	}
}

func defaultIfZero(value, fallback int) int {
	if value == 0 {
		return fallback
	}
	return value
}

func defaultInts(value, fallback []int) []int {
	if len(value) == 0 {
		return fallback
	}
	return value
}

func mapKongHealth(value string) (status, reason string) {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case "HEALTHY":
		return "healthy", ""
	case "UNHEALTHY":
		return "unhealthy", "Kong marked the target unhealthy"
	case "DNS_ERROR":
		return "unhealthy", "Kong could not resolve the target hostname"
	case "HEALTHCHECKS_OFF":
		return "unknown", "Health checks are disabled on this Upstream"
	default:
		return "unknown", "Kong has not reported a health status"
	}
}

func (s *GatewayService) ListGatewayUpstreamSummaries(ctx context.Context, tenantID, env string, allTenants bool) ([]model.GatewayUpstreamSummary, error) {
	var (
		list []model.GatewayUpstream
		err  error
	)
	if allTenants {
		list, err = s.ListAllGatewayUpstreams(ctx, env)
	} else {
		list, err = s.ListGatewayUpstreams(ctx, tenantID, env)
	}
	if err != nil {
		return nil, err
	}
	out := make([]model.GatewayUpstreamSummary, 0, len(list))
	for i := range list {
		summary, err := s.summarizeGatewayUpstream(ctx, &list[i])
		if err != nil {
			return nil, err
		}
		out = append(out, summary)
	}
	return out, nil
}

func (s *GatewayService) GetGatewayUpstreamSummary(ctx context.Context, id, callerTenant string) (*model.GatewayUpstreamSummary, error) {
	item, err := s.GetGatewayUpstream(ctx, id, callerTenant)
	if err != nil {
		return nil, err
	}
	summary, err := s.summarizeGatewayUpstream(ctx, item)
	if err != nil {
		return nil, err
	}
	return &summary, nil
}

func (s *GatewayService) summarizeGatewayUpstream(ctx context.Context, item *model.GatewayUpstream) (model.GatewayUpstreamSummary, error) {
	summary := model.GatewayUpstreamSummary{GatewayUpstream: *item, Services: []string{}, SyncState: upstreamSyncState(item)}
	targets, err := s.upstreams.ListTargetsByUpstream(ctx, item.ID)
	if err != nil {
		return summary, err
	}
	summary.TargetCount = len(targets)
	services, err := s.services.List(ctx, item.TenantID, item.Environment)
	if err != nil {
		return summary, err
	}
	for _, svc := range services {
		if svc.UpstreamID == item.ID {
			summary.Services = append(summary.Services, svc.Name)
		}
	}
	health, err := s.observeGatewayUpstreamHealth(ctx, item, targets)
	if err != nil {
		return summary, err
	}
	summary.HealthObserved = health.Observed
	summary.HealthyCount = health.HealthyCount
	summary.UnhealthyCount = health.UnhealthyCount
	return summary, nil
}

func upstreamSyncState(item *model.GatewayUpstream) string {
	if item == nil {
		return "unknown"
	}
	if !LiveSync(item.Environment) && item.KongID == "" {
		return "draft"
	}
	if item.KongID == "" {
		return "unsynced"
	}
	return "synced"
}

func (s *GatewayService) GetGatewayUpstreamHealth(ctx context.Context, id, callerTenant string) (*model.GatewayUpstreamHealth, error) {
	item, err := s.GetGatewayUpstream(ctx, id, callerTenant)
	if err != nil {
		return nil, err
	}
	targets, err := s.upstreams.ListTargetsByUpstream(ctx, item.ID)
	if err != nil {
		return nil, err
	}
	health, err := s.observeGatewayUpstreamHealth(ctx, item, targets)
	if err != nil {
		return nil, err
	}
	return health, nil
}

func (s *GatewayService) observeGatewayUpstreamHealth(ctx context.Context, item *model.GatewayUpstream, targets []model.GatewayTarget) (*model.GatewayUpstreamHealth, error) {
	health := &model.GatewayUpstreamHealth{
		UpstreamID: item.ID,
		SyncState:  upstreamSyncState(item),
		Targets:    make([]model.GatewayTargetHealth, 0, len(targets)),
	}
	live := map[string]kong.UpstreamHealth{}
	if item.KongID != "" && s.kong != nil {
		rows, err := s.kong.ListUpstreamHealth(ctx, item.KongID)
		if err != nil {
			health.Reason = "Kong health could not be read"
		} else {
			health.Observed = true
			for _, row := range rows {
				live[row.Target] = row
			}
		}
	} else if item.KongID == "" {
		health.Reason = "Upstream is not applied to Kong yet"
	}
	now := time.Now().UTC()
	for i := range targets {
		target := targets[i]
		row := model.GatewayTargetHealth{
			TargetID:          target.ID,
			Name:              target.Name,
			Target:            target.Target,
			Weight:            target.Weight,
			Enabled:           target.Enabled,
			ManagementStatus:  target.Status,
			HealthStatus:      "unknown",
			LastHealthCheckAt: target.LastHealthCheckAt,
		}
		if observed, ok := live[target.Target]; ok {
			status, reason := mapKongHealth(observed.Health)
			row.HealthStatus = status
			row.KongHealth = observed.Health
			row.Reason = reason
			row.Observed = true
			row.LastHealthCheckAt = &now
			target.LastHealthStatus = status
			target.LastHealthCheckAt = &now
			if err := s.upstreams.UpdateTarget(ctx, &target); err != nil {
				return nil, err
			}
		} else if !health.Observed {
			row.Reason = health.Reason
			if target.LastHealthStatus != "" {
				row.HealthStatus = target.LastHealthStatus
			}
		}
		if row.HealthStatus == "healthy" {
			health.HealthyCount++
		}
		if row.HealthStatus == "unhealthy" {
			health.UnhealthyCount++
		}
		health.Targets = append(health.Targets, row)
	}
	return health, nil
}

func (s *GatewayService) UpdateGatewayHealthCheck(ctx context.Context, id string, check model.GatewayHealthCheck, callerTenant string) (*model.GatewayUpstream, error) {
	item, err := s.upstreams.GetUpstream(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := authorize(item.TenantID, callerTenant); err != nil {
		return nil, err
	}
	prev := *item
	item.HealthCheck = check
	if err := prepareGatewayUpstream(item); err != nil {
		return nil, err
	}
	if err := s.upstreams.UpdateUpstream(ctx, item); err != nil {
		return nil, err
	}
	if LiveSync(item.Environment) {
		if err := s.pushGatewayUpstream(ctx, item); err != nil {
			return nil, rolledBack(err, s.upstreams.UpdateUpstream(ctx, &prev))
		}
	}
	if err := recordChange(ctx, s.auditor, "upstream.health_check", "gateway_upstream", item.ID, item.TenantID, prev, item); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *GatewayService) UpdateGatewayFailoverPolicy(ctx context.Context, id string, policy model.GatewayUpstream, callerTenant string) (*model.GatewayUpstream, error) {
	item, err := s.upstreams.GetUpstream(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := authorize(item.TenantID, callerTenant); err != nil {
		return nil, err
	}
	prev := *item
	item.ConnectTimeout = policy.ConnectTimeout
	item.WriteTimeout = policy.WriteTimeout
	item.ReadTimeout = policy.ReadTimeout
	item.Retries = policy.Retries
	if err := prepareGatewayUpstream(item); err != nil {
		return nil, err
	}
	if err := s.upstreams.UpdateUpstream(ctx, item); err != nil {
		return nil, err
	}
	if err := s.applyFailoverToServices(ctx, item); err != nil {
		return nil, rolledBack(err, s.upstreams.UpdateUpstream(ctx, &prev))
	}
	if err := recordChange(ctx, s.auditor, "upstream.failover", "gateway_upstream", item.ID, item.TenantID, prev, item); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *GatewayService) applyFailoverToServices(ctx context.Context, upstream *model.GatewayUpstream) error {
	services, err := s.services.List(ctx, upstream.TenantID, upstream.Environment)
	if err != nil {
		return err
	}
	for i := range services {
		if services[i].UpstreamID != upstream.ID {
			continue
		}
		services[i].ConnectTimeout = upstream.ConnectTimeout
		services[i].WriteTimeout = upstream.WriteTimeout
		services[i].ReadTimeout = upstream.ReadTimeout
		services[i].Retries = upstream.Retries
		if err := s.services.Update(ctx, &services[i]); err != nil {
			return err
		}
		if LiveSync(services[i].Environment) {
			if err := s.pushService(ctx, &services[i]); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *GatewayService) ValidateGatewayUpstream(ctx context.Context, id, callerTenant string) (model.ValidateResult, error) {
	item, err := s.GetGatewayUpstream(ctx, id, callerTenant)
	if err != nil {
		return model.ValidateResult{}, err
	}
	result := emptyValidateResult(item.Environment, "")
	if err := prepareGatewayUpstream(item); err != nil {
		addFieldError(&result, "gateway_upstream", item.ID, "config", err.Error())
	}
	targets, err := s.upstreams.ListTargetsByUpstream(ctx, item.ID)
	if err != nil {
		return result, err
	}
	enabled := 0
	seen := map[string]string{}
	for _, target := range targets {
		if prev, ok := seen[target.Target]; ok {
			addFieldError(&result, "gateway_target", target.ID, "target", "duplicate target also used by "+prev)
		} else {
			seen[target.Target] = target.ID
		}
		if target.Enabled {
			enabled++
		}
	}
	count, err := s.upstreams.CountServicesByUpstream(ctx, item.ID)
	if err != nil {
		return result, err
	}
	if count > 0 && enabled == 0 {
		addFieldError(&result, "gateway_upstream", item.ID, "targets", "an attached upstream needs at least one enabled target")
	}
	result.Valid = len(result.Errors) == 0
	return result, nil
}

func (s *GatewayService) GatewayUpstreamMetrics() model.GatewayUpstreamMetrics {
	return model.GatewayUpstreamMetrics{
		Available: false,
		Reason:    "Kong 3.9.5 OSS Admin API does not expose per-target request counts, error rates, or latency. Node metrics need request logs, tracing, or Prometheus.",
	}
}
