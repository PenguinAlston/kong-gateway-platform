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
	ID             string    `json:"id"`
	TenantID       string    `json:"tenant_id"`
	Name           string    `json:"name"`
	Protocol       string    `json:"protocol"`
	Host           string    `json:"host"`
	Port           int       `json:"port"`
	Path           string    `json:"path"`
	Status         string    `json:"status"`
	KongID         string    `json:"kong_id"`
	Environment    string    `json:"environment"`
	UpstreamID     string    `json:"upstream_id,omitempty"`
	ConnectTimeout int       `json:"connect_timeout"`
	WriteTimeout   int       `json:"write_timeout"`
	ReadTimeout    int       `json:"read_timeout"`
	Retries        int       `json:"retries"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// GatewayHealthCheck is the Upstream-scoped probe and circuit-breaker policy.
// Kong executes these fields; the platform does not run its own target probes.
type GatewayHealthCheck struct {
	ActiveEnabled                bool   `json:"active_enabled"`
	ActiveType                   string `json:"active_type"`
	ActiveHTTPPath               string `json:"active_http_path"`
	ActiveTimeout                int    `json:"active_timeout"`
	HealthyInterval              int    `json:"healthy_interval"`
	UnhealthyInterval            int    `json:"unhealthy_interval"`
	HealthySuccesses             int    `json:"healthy_successes"`
	UnhealthyHTTPFailures        int    `json:"unhealthy_http_failures"`
	UnhealthyTCPFailures         int    `json:"unhealthy_tcp_failures"`
	UnhealthyTimeouts            int    `json:"unhealthy_timeouts"`
	ActiveHealthyHTTPStatuses    []int  `json:"active_healthy_http_statuses,omitempty"`
	ActiveUnhealthyHTTPStatuses  []int  `json:"active_unhealthy_http_statuses,omitempty"`
	PassiveEnabled               bool   `json:"passive_enabled"`
	PassiveSuccesses             int    `json:"passive_successes"`
	PassiveHTTPFailures          int    `json:"passive_http_failures"`
	PassiveTCPFailures           int    `json:"passive_tcp_failures"`
	PassiveTimeouts              int    `json:"passive_timeouts"`
	PassiveHealthyHTTPStatuses   []int  `json:"passive_healthy_http_statuses,omitempty"`
	PassiveUnhealthyHTTPStatuses []int  `json:"passive_unhealthy_http_statuses,omitempty"`
}

// GatewayUpstream is a Kong Upstream used to load-balance a Service.
type GatewayUpstream struct {
	ID               string             `json:"id"`
	TenantID         string             `json:"tenant_id"`
	Name             string             `json:"name"`
	DisplayName      string             `json:"display_name"`
	Description      string             `json:"description"`
	Algorithm        string             `json:"algorithm"`
	Slots            int                `json:"slots"`
	HashOn           string             `json:"hash_on"`
	HashOnHeader     string             `json:"hash_on_header"`
	HashFallback     string             `json:"hash_fallback"`
	HashOnCookie     string             `json:"hash_on_cookie"`
	HashOnCookiePath string             `json:"hash_on_cookie_path"`
	HostHeader       string             `json:"host_header"`
	HealthCheck      GatewayHealthCheck `json:"health_check"`
	ConnectTimeout   int                `json:"connect_timeout"`
	WriteTimeout     int                `json:"write_timeout"`
	ReadTimeout      int                `json:"read_timeout"`
	Retries          int                `json:"retries"`
	Environment      string             `json:"environment"`
	Status           string             `json:"status"`
	KongID           string             `json:"kong_id"`
	CreatedAt        time.Time          `json:"created_at"`
	UpdatedAt        time.Time          `json:"updated_at"`
}

// GatewayTarget is one backend address on a GatewayUpstream.
// Status is the management state. LastHealthStatus is the last observed Kong health.
type GatewayTarget struct {
	ID                string     `json:"id"`
	TenantID          string     `json:"tenant_id"`
	UpstreamID        string     `json:"upstream_id"`
	Name              string     `json:"name"`
	Target            string     `json:"target"`
	Weight            int        `json:"weight"`
	Enabled           bool       `json:"enabled"`
	Environment       string     `json:"environment"`
	Status            string     `json:"status"`
	KongID            string     `json:"kong_id"`
	LastHealthStatus  string     `json:"last_health_status"`
	LastHealthCheckAt *time.Time `json:"last_health_check_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

// GatewayUpstreamSummary adds list/detail counts that are not stored as desired state.
type GatewayUpstreamSummary struct {
	GatewayUpstream
	Services       []string `json:"services"`
	TargetCount    int      `json:"target_count"`
	HealthyCount   int      `json:"healthy_count"`
	UnhealthyCount int      `json:"unhealthy_count"`
	HealthObserved bool     `json:"health_observed"`
	SyncState      string   `json:"sync_state"`
}

// GatewayTargetHealth is one observed Kong health row plus the platform management state.
type GatewayTargetHealth struct {
	TargetID          string     `json:"target_id"`
	Name              string     `json:"name"`
	Target            string     `json:"target"`
	Weight            int        `json:"weight"`
	Enabled           bool       `json:"enabled"`
	ManagementStatus  string     `json:"management_status"`
	HealthStatus      string     `json:"health_status"`
	KongHealth        string     `json:"kong_health,omitempty"`
	Reason            string     `json:"reason,omitempty"`
	Observed          bool       `json:"observed"`
	LastHealthCheckAt *time.Time `json:"last_health_check_at,omitempty"`
}

// GatewayUpstreamHealth is the live health view for one Upstream.
type GatewayUpstreamHealth struct {
	UpstreamID     string                `json:"upstream_id"`
	Observed       bool                  `json:"observed"`
	SyncState      string                `json:"sync_state"`
	Reason         string                `json:"reason,omitempty"`
	HealthyCount   int                   `json:"healthy_count"`
	UnhealthyCount int                   `json:"unhealthy_count"`
	Targets        []GatewayTargetHealth `json:"targets"`
}

// GatewayUpstreamMetrics reports whether node-level traffic metrics have a real source.
type GatewayUpstreamMetrics struct {
	Available bool   `json:"available"`
	Reason    string `json:"reason"`
}

// GatewayCapability is one runtime feature and whether Kong 3.9.5 OSS can execute it.
type GatewayCapability struct {
	ID        string `json:"id"`
	Supported bool   `json:"supported"`
	Reason    string `json:"reason,omitempty"`
}

// GatewayUpstreamCapabilities is the source of truth for console algorithm and policy options.
type GatewayUpstreamCapabilities struct {
	KongVersion         string              `json:"kong_version"`
	Algorithms          []GatewayCapability `json:"algorithms"`
	ActiveHealthChecks  bool                `json:"active_health_checks"`
	PassiveHealthChecks bool                `json:"passive_health_checks"`
	TargetHealth        bool                `json:"target_health"`
	ServiceTimeouts     bool                `json:"service_timeouts"`
	ServiceRetries      bool                `json:"service_retries"`
	MethodAwareRetries  bool                `json:"method_aware_retries"`
	Draining            bool                `json:"draining"`
	TargetMetrics       bool                `json:"target_metrics"`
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
	ConsumerID  string    `json:"consumer_id,omitempty"`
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
	ClusterID      string     `json:"cluster_id"`
	Environment    string     `json:"environment"`
	VersionNumber  int        `json:"version_number"`
	Status         string     `json:"status"`
	ConfigSnapshot string     `json:"config_snapshot"`
	ResourceKinds  []string   `json:"resource_kinds"`
	ChangeSummary  string     `json:"change_summary"`
	RollbackFrom   string     `json:"rollback_from,omitempty"`
	CreatedBy      string     `json:"created_by"`
	PublishedAt    *time.Time `json:"published_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

// KongCluster is the platform inventory row for a Gateway Cluster.
// Secret fields are stored for runtime use and omitted from JSON.
type KongCluster struct {
	ID               string     `json:"id"`
	TenantID         string     `json:"tenant_id,omitempty"`
	Name             string     `json:"name"`
	AdminURL         string     `json:"admin_url"`
	ProxyURL         string     `json:"proxy_url,omitempty"`
	Environment      string     `json:"environment"`
	Status           string     `json:"status"`
	AuthType         string     `json:"auth_type"`
	AuthUsername     string     `json:"auth_username,omitempty"`
	AuthAPIKeyHeader string     `json:"auth_api_key_header,omitempty"`
	AuthConfigured   bool       `json:"auth_configured"`
	LastHealthAt     *time.Time `json:"last_health_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
	AuthToken        string     `json:"-"`
	AuthPassword     string     `json:"-"`
	AuthAPIKey       string     `json:"-"`
}

// ClusterUpdate is a partial write for the default Gateway Cluster.
type ClusterUpdate struct {
	AdminURL         *string `json:"admin_url"`
	ProxyURL         *string `json:"proxy_url"`
	Status           *string `json:"status"`
	AuthType         *string `json:"auth_type"`
	AuthToken        *string `json:"auth_token"`
	AuthUsername     *string `json:"auth_username"`
	AuthPassword     *string `json:"auth_password"`
	AuthAPIKey       *string `json:"auth_api_key"`
	AuthAPIKeyHeader *string `json:"auth_api_key_header"`
}

// PlaneHealth is one Control Plane or Data Plane probe result.
type PlaneHealth struct {
	Status    string `json:"status"`
	Endpoint  string `json:"endpoint,omitempty"`
	LatencyMs int64  `json:"latency_ms"`
	Error     string `json:"error,omitempty"`
}

// ClusterHealth is the default cluster's live probe plus stored last_health_at.
type ClusterHealth struct {
	ClusterID    string      `json:"cluster_id"`
	Name         string      `json:"name"`
	Status       string      `json:"status"`
	ControlPlane PlaneHealth `json:"control_plane"`
	DataPlane    PlaneHealth `json:"data_plane"`
	LastHealthAt *time.Time  `json:"last_health_at,omitempty"`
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

// MCPUsageBreakdown is 7-day usage for one MCP Gateway Server.
type MCPUsageBreakdown struct {
	MCPServerID   string `json:"mcp_server_id"`
	MCPServerName string `json:"mcp_server_name"`
	RequestCount  int64  `json:"request_count"`
	ErrorCount    int64  `json:"error_count"`
	AvgLatencyMs  int64  `json:"avg_latency_ms"`
}

// RequestLogRetentionDays is how long API/MCP request logs are kept.
const RequestLogRetentionDays = 7

// RequestLog is one ingested Kong request with secrets stripped from headers.
type RequestLog struct {
	ID             string            `json:"id"`
	TenantID       string            `json:"tenant_id"`
	Kind           string            `json:"kind"`
	RouteID        string            `json:"route_id,omitempty"`
	RouteName      string            `json:"route_name,omitempty"`
	MCPServerID    string            `json:"mcp_server_id,omitempty"`
	MCPServerName  string            `json:"mcp_server_name,omitempty"`
	Method         string            `json:"method"`
	Path           string            `json:"path"`
	Status         int               `json:"status"`
	LatencyMs      int64             `json:"latency_ms"`
	ClientIP       string            `json:"client_ip,omitempty"`
	RequestID      string            `json:"request_id,omitempty"`
	RequestHeaders map[string]string `json:"request_headers"`
	CreatedAt      time.Time         `json:"created_at"`
}

// RequestLogFilter searches recent request logs.
type RequestLogFilter struct {
	TenantID   string
	AllTenants bool
	Route      string
	Status     *int
	Kind       string
	RequestID  string
	Limit      int
	Offset     int
}

// RequestLogPage is a paginated request-log query result.
type RequestLogPage struct {
	Items         []RequestLog `json:"items"`
	Total         int          `json:"total"`
	Limit         int          `json:"limit"`
	Offset        int          `json:"offset"`
	RetentionDays int          `json:"retention_days"`
	Retention     string       `json:"retention"`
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

// LegacySnapshotResourceKinds are the kinds stored on revisions created before MCP
// was included. Missing MCP sections on those rows are not managed.
var LegacySnapshotResourceKinds = []string{"services", "routes", "plugins"}

// SnapshotResourceKinds are the kinds captured by a new revision.
var SnapshotResourceKinds = []string{"services", "routes", "plugins", "gateway_upstreams", "gateway_targets", "mcp_upstreams", "mcp_servers", "mcp_tools", "mcp_resources", "mcp_prompts", "mcp_server_upstreams"}

type Snapshot struct {
	Environment        string              `json:"environment"`
	ClusterID          string              `json:"cluster_id,omitempty"`
	ResourceKinds      []string            `json:"resource_kinds,omitempty"`
	Services           []Service           `json:"services"`
	Routes             []Route             `json:"routes"`
	Plugins            []Plugin            `json:"plugins"`
	GatewayUpstreams   []GatewayUpstream   `json:"gateway_upstreams,omitempty"`
	GatewayTargets     []GatewayTarget     `json:"gateway_targets,omitempty"`
	MCPUpstreams       []MCPUpstream       `json:"mcp_upstreams,omitempty"`
	MCPServers         []MCPServer         `json:"mcp_servers,omitempty"`
	MCPTools           []MCPTool           `json:"mcp_tools,omitempty"`
	MCPResources       []MCPResource       `json:"mcp_resources,omitempty"`
	MCPPrompts         []MCPPrompt         `json:"mcp_prompts,omitempty"`
	MCPServerUpstreams []MCPServerUpstream `json:"mcp_server_upstreams,omitempty"`
}

// SnapshotManagesGatewayUpstreams reports whether a snapshot owns Kong
// Upstream and Target objects. Old revisions without that section return
// false so rollback leaves live load-balancer objects unchanged.
func SnapshotManagesGatewayUpstreams(snap Snapshot) bool {
	for _, kind := range snap.ResourceKinds {
		if kind == "gateway_upstreams" || kind == "gateway_targets" {
			return true
		}
	}
	return false
}

// SnapshotManagesMCP reports whether a snapshot owns MCP Gateway Servers,
// upstreams, and tools. Old revisions without an MCP section return false so
// rollback leaves live MCP resources unchanged.
func SnapshotManagesMCP(snap Snapshot) bool {
	for _, kind := range snap.ResourceKinds {
		switch kind {
		case "mcp_upstreams", "mcp_servers", "mcp_tools", "mcp_resources", "mcp_prompts", "mcp_server_upstreams":
			return true
		}
	}
	return false
}

const (
	DeploymentStatusPending   = "pending"
	DeploymentStatusRunning   = "running"
	DeploymentStatusSucceeded = "succeeded"
	DeploymentStatusFailed    = "failed"
	DeploymentActionPublish   = "publish"
	DeploymentActionRollback  = "rollback"
	DeploymentActionReconcile = "reconcile"
)

// EnvironmentStatus describes save and deploy semantics for one environment.
type EnvironmentStatus struct {
	Name           string `json:"name"`
	Description    string `json:"description"`
	LiveSync       bool   `json:"live_sync"`
	FastApply      bool   `json:"fast_apply"`
	DeployRequired bool   `json:"deploy_required"`
	Snapshots      string `json:"snapshots"`
}

const (
	ApprovalStatusPending  = "pending"
	ApprovalStatusApproved = "approved"
	ApprovalStatusRejected = "rejected"
	PlatformPolicyID       = "platform"
)

// ReleasePolicy is the tenant or platform gate for prod Deploy approval.
type ReleasePolicy struct {
	ID                  string    `json:"id"`
	TenantID            string    `json:"tenant_id,omitempty"`
	RequireProdApproval bool      `json:"require_prod_approval"`
	Source              string    `json:"source"`
	UpdatedBy           string    `json:"updated_by,omitempty"`
	UpdatedAt           time.Time `json:"updated_at"`
	CreatedAt           time.Time `json:"created_at"`
}

// ReleaseApproval is one request to approve a prod desired-state hash.
type ReleaseApproval struct {
	ID          string     `json:"id"`
	TenantID    string     `json:"tenant_id"`
	Environment string     `json:"environment"`
	Status      string     `json:"status"`
	DesiredHash string     `json:"desired_hash"`
	RequestedBy string     `json:"requested_by"`
	DecidedBy   string     `json:"decided_by,omitempty"`
	Reason      string     `json:"reason,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	DecidedAt   *time.Time `json:"decided_at,omitempty"`
}

// VerifyMismatch is one Kong read-back difference against desired state.
type VerifyMismatch struct {
	Kind    string `json:"kind"`
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	Field   string `json:"field"`
	Want    string `json:"want,omitempty"`
	Got     string `json:"got,omitempty"`
	Message string `json:"message"`
}

// VerifyResult is the Kong read-back of owned objects after Deploy.
type VerifyResult struct {
	OK         bool             `json:"ok"`
	Checked    int              `json:"checked"`
	Mismatches []VerifyMismatch `json:"mismatches"`
}

// DeployResult is the outcome of validating and deploying desired state.
type DeployResult struct {
	Deployment *Deployment    `json:"deployment,omitempty"`
	Revision   *ConfigVersion `json:"revision,omitempty"`
	Validate   ValidateResult `json:"validate"`
	Verify     VerifyResult   `json:"verify"`
}

const (
	DriftStatusMissing  = "missing"
	DriftStatusExtra    = "extra"
	DriftStatusMismatch = "mismatch"
	DriftStatusForeign  = "foreign"
)

// DriftItem is one observed difference between the desired revision and Kong.
type DriftItem struct {
	Kind    string   `json:"kind"`
	ID      string   `json:"id,omitempty"`
	Name    string   `json:"name,omitempty"`
	KongID  string   `json:"kong_id,omitempty"`
	Field   string   `json:"field,omitempty"`
	Want    string   `json:"want,omitempty"`
	Got     string   `json:"got,omitempty"`
	Status  string   `json:"status"`
	Message string   `json:"message"`
	Tags    []string `json:"tags,omitempty"`
}

// DriftReport compares the last successful revision with Kong observed state.
// The report is read-only: foreign objects are listed and never deleted here.
type DriftReport struct {
	ClusterID   string      `json:"cluster_id"`
	TenantID    string      `json:"tenant_id"`
	Environment string      `json:"environment"`
	RevisionID  string      `json:"revision_id,omitempty"`
	InSync      bool        `json:"in_sync"`
	Checked     int         `json:"checked"`
	Missing     []DriftItem `json:"missing"`
	Extra       []DriftItem `json:"extra"`
	Mismatched  []DriftItem `json:"mismatched"`
	Foreign     []DriftItem `json:"foreign"`
}

// ReconcileResult is the outcome of re-applying the last successful revision.
type ReconcileResult struct {
	Deployment *Deployment    `json:"deployment,omitempty"`
	Revision   *ConfigVersion `json:"revision,omitempty"`
	Drift      DriftReport    `json:"drift"`
	Verify     VerifyResult   `json:"verify"`
}

// PromoteResult is the outcome of promoting one environment into another.
type PromoteResult struct {
	Status           string         `json:"status"`
	From             string         `json:"from"`
	To               string         `json:"to"`
	Diff             PreviewDiff    `json:"diff"`
	Revision         *ConfigVersion `json:"revision,omitempty"`
	Deployment       *Deployment    `json:"deployment,omitempty"`
	DeployRequired   bool           `json:"deploy_required"`
	ApprovalRequired bool           `json:"approval_required"`
	Validate         ValidateResult `json:"validate,omitempty"`
	Verify           VerifyResult   `json:"verify,omitempty"`
}

// Deployment is one publish or rollback job against a cluster environment.
type Deployment struct {
	ID            string     `json:"id"`
	TenantID      string     `json:"tenant_id"`
	ClusterID     string     `json:"cluster_id"`
	Environment   string     `json:"environment"`
	RevisionID    string     `json:"revision_id,omitempty"`
	Action        string     `json:"action"`
	Status        string     `json:"status"`
	Logs          string     `json:"logs"`
	FailureReason string     `json:"failure_reason,omitempty"`
	VerifyResult  string     `json:"verify_result,omitempty"`
	CreatedBy     string     `json:"created_by,omitempty"`
	StartedAt     *time.Time `json:"started_at,omitempty"`
	FinishedAt    *time.Time `json:"finished_at,omitempty"`
	VerifiedAt    *time.Time `json:"verified_at,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

type Credential struct {
	ID               string     `json:"id"`
	TenantID         string     `json:"tenant_id"`
	AppID            string     `json:"app_id,omitempty"`
	AppName          string     `json:"app_name,omitempty"`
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

// ConsumerApp is an application identity that owns credentials and Kong consumers.
type ConsumerApp struct {
	ID             string    `json:"id"`
	TenantID       string    `json:"tenant_id"`
	Name           string    `json:"name"`
	Slug           string    `json:"slug"`
	Description    string    `json:"description"`
	Status         string    `json:"status"`
	IsDefault      bool      `json:"is_default"`
	KongConsumerID string    `json:"kong_consumer_id,omitempty"`
	KongUsername   string    `json:"kong_username"`
	ACLGroup       string    `json:"acl_group,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// APISubscription grants an App access to an API catalog entry and optional route set.
type APISubscription struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenant_id"`
	AppID       string    `json:"app_id"`
	AppName     string    `json:"app_name,omitempty"`
	CatalogID   string    `json:"catalog_id"`
	CatalogName string    `json:"catalog_name,omitempty"`
	Environment string    `json:"environment,omitempty"`
	RouteIDs    []string  `json:"route_ids"`
	Status      string    `json:"status"`
	Enforcement string    `json:"enforcement,omitempty"`
	CreatedBy   string    `json:"created_by,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// SubscriptionEnforcement describes how API subscriptions are applied on Kong.
type SubscriptionEnforcement struct {
	Mode        string `json:"mode"`
	Plugin      string `json:"plugin,omitempty"`
	Summary     string `json:"summary"`
	TenantWide  bool   `json:"tenant_wide_without_subscription"`
	ProdPending bool   `json:"prod_acl_follows_deploy"`
}

// MCPUpstream holds connection data for a Gateway Server: the backend MCP URL
// or the rest_adapter runtime address.
type MCPUpstream struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenant_id"`
	Env       string    `json:"env"`
	Name      string    `json:"name"`
	Mode      string    `json:"mode"`
	URL       string    `json:"url"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type MCPServer struct {
	ID                    string              `json:"id"`
	TenantID              string              `json:"tenant_id"`
	Env                   string              `json:"env"`
	Name                  string              `json:"name"`
	Slug                  string              `json:"slug"`
	Description           string              `json:"description"`
	Mode                  string              `json:"mode"`
	Transport             string              `json:"transport"`
	UpstreamID            string              `json:"upstream_id,omitempty"`
	UpstreamURL           string              `json:"upstream_url"`
	Upstream              *MCPUpstream        `json:"upstream,omitempty"`
	Upstreams             []MCPServerUpstream `json:"upstreams,omitempty"`
	Aggregated            bool                `json:"aggregated,omitempty"`
	GatewayPath           string              `json:"gateway_path"`
	GatewayURL            string              `json:"gateway_url,omitempty"`
	AuthType              string              `json:"auth_type"`
	RateLimitRPM          *int                `json:"rate_limit_rpm"`
	ReadTimeoutMs         int                 `json:"read_timeout_ms"`
	WriteTimeoutMs        int                 `json:"write_timeout_ms"`
	ConnectTimeoutMs      int                 `json:"connect_timeout_ms"`
	KongServiceID         string              `json:"kong_service_id"`
	KongRouteID           string              `json:"kong_route_id"`
	KongAuthPluginID      string              `json:"kong_auth_plugin_id"`
	KongRatePluginID      string              `json:"kong_rate_plugin_id"`
	KongTransformPluginID string              `json:"kong_transform_plugin_id"`
	KongLogPluginID       string              `json:"kong_log_plugin_id"`
	ToolAuthMode          string              `json:"tool_auth_mode"`
	Status                string              `json:"status"`
	CreatedAt             time.Time           `json:"created_at"`
	UpdatedAt             time.Time           `json:"updated_at"`
}

// MCPConsumer is a named MCP client identity backed by a Consumer App.
type MCPConsumer struct {
	ID           string    `json:"id"`
	TenantID     string    `json:"tenant_id"`
	AppID        string    `json:"app_id"`
	AppName      string    `json:"app_name,omitempty"`
	Name         string    `json:"name"`
	Slug         string    `json:"slug"`
	Description  string    `json:"description"`
	Status       string    `json:"status"`
	KongUsername string    `json:"kong_username,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// MCPToolGrant allows one MCP consumer to call one tool.
type MCPToolGrant struct {
	ID           string    `json:"id"`
	TenantID     string    `json:"tenant_id"`
	ConsumerID   string    `json:"consumer_id"`
	ConsumerName string    `json:"consumer_name,omitempty"`
	ServerID     string    `json:"server_id"`
	ToolID       string    `json:"tool_id"`
	ToolName     string    `json:"tool_name,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// MCPToolAuth describes the server default and how grants apply.
type MCPToolAuth struct {
	ServerID    string `json:"server_id"`
	Mode        string `json:"mode"`
	Default     string `json:"default"`
	GrantEffect string `json:"grant_effect"`
	Enforcement string `json:"enforcement"`
	AppliesTo   string `json:"applies_to"`
}

// MCPClientConfig is the copy-paste MCP client snippet for one consumer.
type MCPClientConfig struct {
	ServerID     string         `json:"server_id"`
	ConsumerID   string         `json:"consumer_id,omitempty"`
	ConsumerName string         `json:"consumer_name,omitempty"`
	ConsumerSlug string         `json:"consumer_slug,omitempty"`
	AppID        string         `json:"app_id,omitempty"`
	GatewayURL   string         `json:"gateway_url"`
	AuthType     string         `json:"auth_type"`
	MCPServers   map[string]any `json:"mcpServers"`
}

type MCPTool struct {
	ID           string          `json:"id"`
	TenantID     string          `json:"tenant_id"`
	ServerID     string          `json:"server_id"`
	UpstreamID   string          `json:"upstream_id,omitempty"`
	ServiceID    string          `json:"service_id,omitempty"`
	RouteID      string          `json:"route_id,omitempty"`
	Name         string          `json:"name"`
	SourceName   string          `json:"source_name,omitempty"`
	Description  string          `json:"description"`
	HTTPMethod   string          `json:"http_method"`
	PathTemplate string          `json:"path_template"`
	InputSchema  json.RawMessage `json:"input_schema"`
	ParamMapping json.RawMessage `json:"param_mapping"`
	TimeoutMs    int             `json:"timeout_ms"`
	Enabled      bool            `json:"enabled"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

// MCPResource is a rest_adapter resource exposed by resources/list and resources/read.
type MCPResource struct {
	ID          string    `json:"id"`
	TenantID    string    `json:"tenant_id"`
	ServerID    string    `json:"server_id"`
	Name        string    `json:"name"`
	URI         string    `json:"uri"`
	Description string    `json:"description"`
	MIMEType    string    `json:"mime_type"`
	Content     string    `json:"content"`
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// MCPPromptArgument describes one prompts/get argument.
type MCPPromptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
}

// MCPPrompt is a rest_adapter prompt exposed by prompts/list and prompts/get.
type MCPPrompt struct {
	ID          string              `json:"id"`
	TenantID    string              `json:"tenant_id"`
	ServerID    string              `json:"server_id"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Arguments   []MCPPromptArgument `json:"arguments"`
	Template    string              `json:"template"`
	Enabled     bool                `json:"enabled"`
	CreatedAt   time.Time           `json:"created_at"`
	UpdatedAt   time.Time           `json:"updated_at"`
}

// MCPServerUpstream binds one Upstream to a Gateway Server with a namespace prefix.
type MCPServerUpstream struct {
	ID         string       `json:"id"`
	TenantID   string       `json:"tenant_id"`
	ServerID   string       `json:"server_id"`
	UpstreamID string       `json:"upstream_id"`
	Namespace  string       `json:"namespace"`
	Primary    bool         `json:"is_primary"`
	Upstream   *MCPUpstream `json:"upstream,omitempty"`
	CreatedAt  time.Time    `json:"created_at"`
}

type MCPTestRequest struct {
	Method      string          `json:"method"`
	Name        string          `json:"name"`
	Arguments   json.RawMessage `json:"arguments"`
	APIKey      string          `json:"api_key"`
	Environment string          `json:"environment"`
}

type MCPTestResult struct {
	Method    string          `json:"method"`
	LatencyMs int64           `json:"latency_ms"`
	RequestID string          `json:"request_id,omitempty"`
	Result    json.RawMessage `json:"result"`
}

// MCPAttachUpstreamRequest adds another Upstream to a Gateway Server.
type MCPAttachUpstreamRequest struct {
	UpstreamID string `json:"upstream_id"`
	Name       string `json:"name"`
	URL        string `json:"url"`
	Namespace  string `json:"namespace"`
}

// MCPConnectionTestResult is the proxy-mode reachability check against the stored upstream.
type MCPConnectionTestResult struct {
	URL         string `json:"url"`
	StatusCode  int    `json:"status_code"`
	LatencyMs   int64  `json:"latency_ms"`
	RequestID   string `json:"request_id,omitempty"`
	Error       string `json:"error,omitempty"`
	BodyPreview string `json:"body_preview,omitempty"`
	Truncated   bool   `json:"truncated,omitempty"`
}

// APICatalog is a business API entry. It is not a Kong Service.
type APICatalog struct {
	ID             string    `json:"id"`
	TenantID       string    `json:"tenant_id"`
	Environment    string    `json:"environment"`
	Name           string    `json:"name"`
	Slug           string    `json:"slug"`
	Description    string    `json:"description"`
	Status         string    `json:"status"`
	AccessPolicy   string    `json:"access_policy"`
	CurrentVersion string    `json:"current_version,omitempty"`
	MappingCount   int       `json:"mapping_count"`
	HasOpenAPI     bool      `json:"has_openapi"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// APIDefinition stores one version of catalog metadata and an optional OpenAPI document.
type APIDefinition struct {
	ID              string    `json:"id"`
	TenantID        string    `json:"tenant_id"`
	CatalogID       string    `json:"catalog_id"`
	Version         string    `json:"version"`
	Title           string    `json:"title"`
	Description     string    `json:"description"`
	Status          string    `json:"status"`
	HasOpenAPI      bool      `json:"has_openapi"`
	OpenAPISpecType string    `json:"openapi_spec_type,omitempty"`
	OpenAPITitle    string    `json:"openapi_title,omitempty"`
	OpenAPIVersion  string    `json:"openapi_version,omitempty"`
	OpenAPIDocument string    `json:"-"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// APIGatewayMapping points a catalog entry at an existing service and/or route.
type APIGatewayMapping struct {
	ID           string    `json:"id"`
	TenantID     string    `json:"tenant_id"`
	CatalogID    string    `json:"catalog_id"`
	DefinitionID string    `json:"definition_id,omitempty"`
	ServiceID    string    `json:"service_id,omitempty"`
	RouteID      string    `json:"route_id,omitempty"`
	ServiceName  string    `json:"service_name,omitempty"`
	RouteName    string    `json:"route_name,omitempty"`
	Environment  string    `json:"environment,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// APICatalogDetail is the catalog workspace payload.
type APICatalogDetail struct {
	APICatalog
	Definitions []APIDefinition     `json:"definitions"`
	Mappings    []APIGatewayMapping `json:"mappings"`
}

// APIOpenAPIDocument is the stored schema returned for download.
type APIOpenAPIDocument struct {
	DefinitionID string `json:"definition_id"`
	CatalogID    string `json:"catalog_id"`
	Version      string `json:"version"`
	SpecType     string `json:"spec_type"`
	Title        string `json:"title"`
	SpecVersion  string `json:"spec_version"`
	Document     string `json:"document"`
}

// APIPublishHistory is the revision and deployment list for a mapped API.
type APIPublishHistory struct {
	Mapped      bool            `json:"mapped"`
	Environment string          `json:"environment"`
	Revisions   []ConfigVersion `json:"revisions"`
	Deployments []Deployment    `json:"deployments"`
}

// UsageExportRow is one persisted usage_stats or mcp_usage_stats billing line.
type UsageExportRow struct {
	Kind           string
	TenantID       string
	Date           string
	ResourceID     string
	ResourceName   string
	RequestCount   int64
	ErrorCount     int64
	TotalLatencyMs int64
}

// APITraffic is usage for the routes and services mapped to a catalog entry.
type APITraffic struct {
	Mapped       bool             `json:"mapped"`
	RouteUsage   []UsageBreakdown `json:"route_usage"`
	ServiceUsage []UsageBreakdown `json:"service_usage"`
	RequestCount int64            `json:"request_count"`
	ErrorCount   int64            `json:"error_count"`
}
