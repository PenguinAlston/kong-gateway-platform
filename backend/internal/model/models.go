package model

import (
	"encoding/json"
	"time"
)

type User struct {
	ID           string    `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`
	TenantID     *string   `json:"tenant_id"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
}

type Tenant struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Code        string    `json:"code"`
	Status      string    `json:"status"`
	Plan        string    `json:"plan"`
	QuotaRoutes int       `json:"quota_routes"`
	QuotaQPS    int       `json:"quota_qps"`
	CreatedAt   time.Time `json:"created_at"`
}

type Service struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenant_id"`
	Name        string    `json:"name"`
	Protocol    string    `json:"protocol"`
	Host        string    `json:"host"`
	Port        int       `json:"port"`
	Path        string    `json:"path"`
	Status      string    `json:"status"`
	KongID      string    `json:"kong_id"`
	Environment string    `json:"environment"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Route struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenant_id"`
	ServiceID   string    `json:"service_id"`
	Name        string    `json:"name"`
	Paths       string    `json:"paths"`
	Methods     string    `json:"methods"`
	Status      string    `json:"status"`
	KongID      string    `json:"kong_id"`
	Environment string    `json:"environment"`
	StripPath   bool      `json:"strip_path"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Plugin struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenant_id"`
	Name        string    `json:"name"`
	PluginName  string    `json:"plugin_name"`
	ServiceID   string    `json:"service_id,omitempty"`
	RouteID     string    `json:"route_id,omitempty"`
	Config      string    `json:"config"`
	Enabled     bool      `json:"enabled"`
	Source      string    `json:"source"`
	KongID      string    `json:"kong_id"`
	Environment string    `json:"environment"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type ConfigVersion struct {
	ID             string     `json:"id"`
	TenantID       string     `json:"tenant_id"`
	ClusterID      string     `json:"cluster_id,omitempty"`
	Environment    string     `json:"environment"`
	VersionNumber  int        `json:"version_number"`
	Status         string     `json:"status"`
	ConfigSnapshot string     `json:"config_snapshot"`
	ChangeSummary  string     `json:"change_summary"`
	RollbackFrom   string     `json:"rollback_from,omitempty"`
	CreatedBy      string     `json:"created_by"`
	PublishedAt    *time.Time `json:"published_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

type AuditFilter struct {
	TenantID     string
	AllTenants   bool
	UserID       string
	Action       string
	ResourceType string
	From         *time.Time
	To           *time.Time
	Limit        int
	Offset       int
}

type AuditLog struct {
	ID           string          `json:"id"`
	TenantID     string          `json:"tenant_id"`
	UserID       string          `json:"user_id"`
	Username     string          `json:"username"`
	Action       string          `json:"action"`
	ResourceType string          `json:"resource_type"`
	ResourceID   string          `json:"resource_id"`
	Before       json.RawMessage `json:"before"`
	After        json.RawMessage `json:"after"`
	IP           string          `json:"ip"`
	UserAgent    string          `json:"user_agent"`
	CreatedAt    time.Time       `json:"created_at"`
	Changes      []FieldChange   `json:"changes,omitempty"`
}

type UsageBreakdown struct {
	ServiceID    string `json:"service_id,omitempty"`
	ServiceName  string `json:"service_name,omitempty"`
	RouteID      string `json:"route_id,omitempty"`
	RouteName    string `json:"route_name,omitempty"`
	RequestCount int64  `json:"request_count"`
	ErrorCount   int64  `json:"error_count"`
	AvgLatencyMs int64  `json:"avg_latency_ms"`
}

type AlertEvent struct {
	ID        string    `json:"id"`
	RuleID    string    `json:"rule_id"`
	TenantID  string    `json:"tenant_id"`
	RuleName  string    `json:"rule_name"`
	Metric    string    `json:"metric"`
	Threshold float64   `json:"threshold"`
	Value     float64   `json:"value"`
	Status    string    `json:"status"`
	Message   string    `json:"message"`
	FiredAt   time.Time `json:"fired_at"`
}

type AlertSummary struct {
	ActiveCount int          `json:"active_count"`
	Items       []AlertEvent `json:"items"`
}

type UsagePoint struct {
	Date         string `json:"date"`
	RequestCount int64  `json:"request_count"`
	ErrorCount   int64  `json:"error_count"`
	AvgLatencyMs int64  `json:"avg_latency_ms"`
}

type DashboardCounts struct {
	TenantCount     int          `json:"tenant_count"`
	ServiceCount    int          `json:"service_count"`
	RouteCount      int          `json:"route_count"`
	CredentialCount int          `json:"credential_count"`
	PluginCount     int          `json:"plugin_count"`
	UsageSeries     []UsagePoint `json:"usage_series"`
}

type AlertRule struct {
	ID            string    `json:"id"`
	TenantID      string    `json:"tenant_id"`
	Name          string    `json:"name"`
	Metric        string    `json:"metric"`
	Threshold     float64   `json:"threshold"`
	WindowMinutes int       `json:"window_minutes"`
	WebhookURL    string    `json:"webhook_url"`
	Enabled       bool      `json:"enabled"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type RateLimit struct {
	ID           string `json:"id"`
	TenantID     string `json:"tenant_id"`
	RouteID      string `json:"route_id"`
	SecondLimit  int    `json:"second_limit"`
	MinuteLimit  int    `json:"minute_limit"`
	Policy       string `json:"policy"`
	KongPluginID string `json:"kong_plugin_id"`
}

type Snapshot struct {
	Environment string    `json:"environment"`
	Services    []Service `json:"services"`
	Routes      []Route   `json:"routes"`
	Plugins     []Plugin  `json:"plugins"`
}

type Credential struct {
	ID               string     `json:"id"`
	TenantID         string     `json:"tenant_id"`
	Type             string     `json:"type"`
	Name             string     `json:"name"`
	KeyHash          string     `json:"-"`
	KeyPrefix        string     `json:"key_prefix"`
	ConsumerID       string     `json:"consumer_id"`
	KongCredentialID string     `json:"kong_credential_id"`
	SecretHint       string     `json:"secret_hint"`
	Scopes           string     `json:"scopes"`
	ExpiresAt        *time.Time `json:"expires_at"`
	Status           string     `json:"status"`
	CreatedBy        string     `json:"created_by"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
	LastUsedAt       *time.Time `json:"last_used_at"`
}
