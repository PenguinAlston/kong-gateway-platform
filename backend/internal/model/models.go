package model

import "time"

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
