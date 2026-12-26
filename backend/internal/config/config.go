package config

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/viper"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
)

const (
	EnvDevelopment = "development"
	EnvProduction  = "production"

	DefaultJWTSecret        = "dev-secret-change-me"
	DefaultAdminPassword    = "admin123"
	DefaultUsageIngestToken = "dev-usage-token"
	ComposeJWTSecret        = "change-me-in-production"
)

// DefaultCORSOrigins is the local-dev allowlist used when CORS_ALLOWED_ORIGINS is unset.
var DefaultCORSOrigins = []string{
	"http://localhost:5173",
	"http://127.0.0.1:5173",
	"http://localhost:3000",
	"http://127.0.0.1:3000",
	"http://localhost:8080",
	"http://127.0.0.1:8080",
}

type Config struct {
	AppEnv                   string
	Port                     string
	DatabaseURL              string
	RedisURL                 string
	KongAdminURL             string
	KongProxyURL             string
	KongAdminAuth            kong.Auth
	JWTSecret                string
	JWTIssuer                string
	JWTAudience              string
	APIKeyHashSecret         string
	AdminUsername            string
	AdminPassword            string
	UsageIngestToken         string
	UsageIngestURL           string
	CORSAllowedOrigins       []string
	TrustedProxies           []string
	PlatformInternalURL      string
	MCPRuntimeURL            string
	MCPRuntimeSecret         string
	MCPRuntimeSecretPrevious string
	KongAdminNetworkIsolated bool
	KongProxyPublicURL       string
	MCPSSEEnabled            bool
	LLMBaseURL               string
	LLMAPIKey                string
	LLMModel                 string
	LLMTimeoutSeconds        int
}

const DefaultMCPRuntimeSecret = "dev-mcp-runtime-secret"

func Load() (*Config, error) {
	viper.SetConfigFile(".env")
	viper.AutomaticEnv()

	if err := viper.ReadInConfig(); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("config file not loaded: %v", err)
	}

	cfg := &Config{
		AppEnv:                   strings.ToLower(strings.TrimSpace(viper.GetString("APP_ENV"))),
		Port:                     viper.GetString("PORT"),
		DatabaseURL:              viper.GetString("DATABASE_URL"),
		RedisURL:                 viper.GetString("REDIS_URL"),
		KongAdminURL:             viper.GetString("KONG_ADMIN_URL"),
		KongProxyURL:             viper.GetString("KONG_PROXY_URL"),
		JWTSecret:                viper.GetString("JWT_SECRET"),
		JWTIssuer:                viper.GetString("JWT_ISSUER"),
		JWTAudience:              viper.GetString("JWT_AUDIENCE"),
		APIKeyHashSecret:         viper.GetString("API_KEY_HASH_SECRET"),
		AdminUsername:            viper.GetString("ADMIN_USERNAME"),
		AdminPassword:            viper.GetString("ADMIN_PASSWORD"),
		UsageIngestToken:         viper.GetString("USAGE_INGEST_TOKEN"),
		UsageIngestURL:           viper.GetString("USAGE_INGEST_URL"),
		PlatformInternalURL:      viper.GetString("PLATFORM_INTERNAL_URL"),
		MCPRuntimeURL:            viper.GetString("MCP_RUNTIME_URL"),
		MCPRuntimeSecret:         viper.GetString("MCP_RUNTIME_SECRET"),
		MCPRuntimeSecretPrevious: viper.GetString("MCP_RUNTIME_SECRET_PREVIOUS"),
		KongAdminNetworkIsolated: viper.GetBool("KONG_ADMIN_NETWORK_ISOLATED"),
		KongProxyPublicURL:       viper.GetString("KONG_PROXY_PUBLIC_URL"),
		MCPSSEEnabled:            viper.GetBool("MCP_SSE_ENABLED"),
		LLMBaseURL:               strings.TrimRight(strings.TrimSpace(viper.GetString("LLM_BASE_URL")), "/"),
		LLMAPIKey:                strings.TrimSpace(viper.GetString("LLM_API_KEY")),
		LLMModel:                 strings.TrimSpace(viper.GetString("LLM_MODEL")),
		LLMTimeoutSeconds:        viper.GetInt("LLM_TIMEOUT_SECONDS"),
		KongAdminAuth: kong.Auth{
			Token:        viper.GetString("KONG_ADMIN_TOKEN"),
			Username:     viper.GetString("KONG_ADMIN_USERNAME"),
			Password:     viper.GetString("KONG_ADMIN_PASSWORD"),
			APIKey:       viper.GetString("KONG_ADMIN_API_KEY"),
			APIKeyHeader: viper.GetString("KONG_ADMIN_API_KEY_HEADER"),
		},
		CORSAllowedOrigins: ParseOrigins(viper.GetString("CORS_ALLOWED_ORIGINS")),
		TrustedProxies:     ParseCSV(viper.GetString("TRUSTED_PROXIES")),
	}
	if cfg.AppEnv == "" {
		cfg.AppEnv = EnvDevelopment
	}
	if cfg.Port == "" {
		cfg.Port = "8080"
	}
	if cfg.DatabaseURL == "" {
		return nil, errors.New("DATABASE_URL is required")
	}
	if cfg.KongAdminURL == "" {
		return nil, errors.New("KONG_ADMIN_URL is required")
	}
	if cfg.KongProxyURL == "" {
		cfg.KongProxyURL = proxyFromAdmin(cfg.KongAdminURL)
	}
	if cfg.KongProxyPublicURL == "" {
		cfg.KongProxyPublicURL = cfg.KongProxyURL
	}
	if cfg.PlatformInternalURL == "" {
		cfg.PlatformInternalURL = "http://backend:8080"
	}
	if cfg.MCPRuntimeURL == "" {
		cfg.MCPRuntimeURL = cfg.PlatformInternalURL
	}
	if cfg.RedisURL == "" {
		cfg.RedisURL = "redis://localhost:6379/0"
	}
	if cfg.LLMBaseURL == "" {
		cfg.LLMBaseURL = "https://api.openai.com/v1"
	}
	if cfg.LLMModel == "" {
		cfg.LLMModel = "gpt-4o-mini"
	}
	if cfg.LLMTimeoutSeconds <= 0 {
		cfg.LLMTimeoutSeconds = 60
	}
	if cfg.JWTIssuer == "" {
		cfg.JWTIssuer = "kong-gateway-platform"
	}
	if cfg.JWTAudience == "" {
		cfg.JWTAudience = "kong-gateway-console"
	}
	if cfg.AdminUsername == "" {
		cfg.AdminUsername = "admin"
	}
	if cfg.KongAdminAuth.APIKeyHeader == "" {
		cfg.KongAdminAuth.APIKeyHeader = "apikey"
	}
	if !cfg.Production() {
		if cfg.JWTSecret == "" {
			cfg.JWTSecret = DefaultJWTSecret
		}
		if cfg.AdminPassword == "" {
			cfg.AdminPassword = DefaultAdminPassword
		}
		if cfg.UsageIngestToken == "" {
			cfg.UsageIngestToken = DefaultUsageIngestToken
		}
		if cfg.MCPRuntimeSecret == "" {
			cfg.MCPRuntimeSecret = DefaultMCPRuntimeSecret
		}
	}
	if cfg.APIKeyHashSecret == "" && cfg.JWTSecret != "" {
		cfg.APIKeyHashSecret = deriveHashSecret(cfg.JWTSecret)
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (c *Config) Production() bool {
	return c != nil && (c.AppEnv == EnvProduction || c.AppEnv == "prod")
}

// Validate rejects missing or well-known secrets when APP_ENV is production.
func (c *Config) Validate() error {
	if c == nil {
		return errors.New("config is required")
	}
	if c.JWTSecret == "" {
		return errors.New("JWT_SECRET is required")
	}
	if c.AdminPassword == "" {
		return errors.New("ADMIN_PASSWORD is required")
	}
	if c.UsageIngestToken == "" {
		return errors.New("USAGE_INGEST_TOKEN is required")
	}
	if c.APIKeyHashSecret == "" {
		return errors.New("API_KEY_HASH_SECRET is required")
	}
	if c.MCPRuntimeSecret == "" {
		return errors.New("MCP_RUNTIME_SECRET is required")
	}
	if !c.Production() {
		return nil
	}
	if isWeakSecret(c.MCPRuntimeSecret, DefaultMCPRuntimeSecret, "mcp-secret", "changeme") {
		return errors.New("MCP_RUNTIME_SECRET is missing or still set to a known default")
	}
	if len(c.MCPRuntimeSecret) < 32 {
		return errors.New("MCP_RUNTIME_SECRET must be at least 32 characters in production")
	}
	if isWeakSecret(c.JWTSecret, DefaultJWTSecret, ComposeJWTSecret, "secret", "changeme", "jwt-secret") {
		return errors.New("JWT_SECRET is missing or still set to a known default")
	}
	if len(c.JWTSecret) < 32 {
		return errors.New("JWT_SECRET must be at least 32 characters in production")
	}
	if isWeakSecret(c.AdminPassword, DefaultAdminPassword, "admin", "password", "changeme") {
		return errors.New("ADMIN_PASSWORD is missing or still set to a known default")
	}
	if len(c.AdminPassword) < 8 {
		return errors.New("ADMIN_PASSWORD must be at least 8 characters")
	}
	if isWeakSecret(c.UsageIngestToken, DefaultUsageIngestToken, "usage-token", "changeme") {
		return errors.New("USAGE_INGEST_TOKEN is missing or still set to a known default")
	}
	if isWeakSecret(c.APIKeyHashSecret, deriveHashSecret(DefaultJWTSecret), deriveHashSecret(ComposeJWTSecret)) {
		return errors.New("API_KEY_HASH_SECRET is missing or derived from a known default JWT secret")
	}
	if len(c.APIKeyHashSecret) < 32 {
		return errors.New("API_KEY_HASH_SECRET must be at least 32 characters in production")
	}
	if prev := strings.TrimSpace(c.MCPRuntimeSecretPrevious); prev != "" {
		if isWeakSecret(prev, DefaultMCPRuntimeSecret, "mcp-secret", "changeme") {
			return errors.New("MCP_RUNTIME_SECRET_PREVIOUS is still set to a known default")
		}
		if len(prev) < 32 {
			return errors.New("MCP_RUNTIME_SECRET_PREVIOUS must be at least 32 characters in production")
		}
	}
	if !kongAdminAuthConfigured(c.KongAdminAuth) && !c.KongAdminNetworkIsolated && !kongAdminURLIsolated(c.KongAdminURL) {
		return errors.New("production Kong Admin API requires credentials or KONG_ADMIN_NETWORK_ISOLATED=true")
	}
	return nil
}

func (c *Config) MCPRuntimeSecrets() []string {
	if c == nil {
		return nil
	}
	out := make([]string, 0, 2)
	if secret := strings.TrimSpace(c.MCPRuntimeSecret); secret != "" {
		out = append(out, secret)
	}
	if prev := strings.TrimSpace(c.MCPRuntimeSecretPrevious); prev != "" && prev != c.MCPRuntimeSecret {
		out = append(out, prev)
	}
	return out
}

func kongAdminAuthConfigured(auth kong.Auth) bool {
	return strings.TrimSpace(auth.Token) != "" || strings.TrimSpace(auth.APIKey) != "" || (strings.TrimSpace(auth.Username) != "" && strings.TrimSpace(auth.Password) != "")
}

func kongAdminURLIsolated(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" {
		return false
	}
	host := parsed.Hostname()
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate()
	}
	return !strings.Contains(host, ".")
}

func deriveHashSecret(jwtSecret string) string {
	sum := sha256.Sum256([]byte("kong-gateway-platform/api-key-hash/v1|" + jwtSecret))
	return fmt.Sprintf("%x", sum[:])
}

func isWeakSecret(value string, known ...string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return true
	}
	for _, item := range known {
		if strings.EqualFold(trimmed, item) {
			return true
		}
	}
	return false
}

// ParseCSV splits a comma-separated list and drops empty entries.
func ParseCSV(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []string{}
	}
	out := make([]string, 0)
	seen := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		item := strings.TrimSpace(part)
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}

// ParseOrigins splits a comma-separated allowlist. An empty value uses local-dev defaults.
// A configured "*" is ignored so the API never falls back to a wildcard origin.
func ParseOrigins(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		out := make([]string, len(DefaultCORSOrigins))
		copy(out, DefaultCORSOrigins)
		return out
	}
	seen := map[string]bool{}
	out := make([]string, 0)
	for _, part := range strings.Split(raw, ",") {
		origin := strings.TrimRight(strings.TrimSpace(part), "/")
		if origin == "" || origin == "*" || seen[origin] {
			continue
		}
		seen[origin] = true
		out = append(out, origin)
	}
	return out
}

func proxyFromAdmin(admin string) string {
	parsed, err := url.Parse(admin)
	if err != nil || parsed.Hostname() == "" {
		return "http://localhost:8000"
	}
	scheme := parsed.Scheme
	if scheme == "" {
		scheme = "http"
	}
	return scheme + "://" + parsed.Hostname() + ":8000"
}
