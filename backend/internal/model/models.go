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
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Code       string    `json:"code"`
	Status     string    `json:"status"`
	Plan       string    `json:"plan"`
	QuotaRoutes int       `json:"quota_routes"`
	QuotaQPS   int       `json:"quota_qps"`
	CreatedAt  time.Time `json:"created_at"`
}

type Service struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenant_id"`
	Name      string    `json:"name"`
	Protocol  string    `json:"protocol"`
	Host      string    `json:"host"`
	Port      int       `json:"port"`
	Path      string    `json:"path"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

type Route struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenant_id"`
	ServiceID string    `json:"service_id"`
	Name      string    `json:"name"`
	Paths     string    `json:"paths"`
	Methods   string    `json:"methods"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

type Credential struct {
	ID         string     `json:"id"`
	TenantID   string     `json:"tenant_id"`
	Type       string     `json:"type"`
	Name       string     `json:"name"`
	KeyHash    string     `json:"-"`
	ConsumerID string     `json:"consumer_id"`
	Scopes     string     `json:"scopes"`
	ExpiresAt  *time.Time `json:"expires_at"`
	Status     string     `json:"status"`
	CreatedBy  string     `json:"created_by"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}
