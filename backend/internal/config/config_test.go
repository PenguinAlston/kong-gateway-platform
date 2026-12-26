package config

import (
	"os"
	"testing"
)

func TestParseOriginsUsesLocalDefaults(t *testing.T) {
	got := ParseOrigins("")
	if len(got) != len(DefaultCORSOrigins) {
		t.Fatalf("len = %d, want %d", len(got), len(DefaultCORSOrigins))
	}
	if got[0] != "http://localhost:5173" {
		t.Fatalf("first origin = %s", got[0])
	}
}

func TestParseOriginsDropsWildcardAndDuplicates(t *testing.T) {
	got := ParseOrigins(" https://console.example.com/, *, https://console.example.com ")
	if len(got) != 1 || got[0] != "https://console.example.com" {
		t.Fatalf("origins = %#v", got)
	}
}

func TestValidateAllowsDevelopmentDefaults(t *testing.T) {
	cfg := &Config{
		AppEnv:           EnvDevelopment,
		JWTSecret:        DefaultJWTSecret,
		AdminPassword:    DefaultAdminPassword,
		UsageIngestToken: DefaultUsageIngestToken,
		APIKeyHashSecret: deriveHashSecret(DefaultJWTSecret),
		MCPRuntimeSecret: DefaultMCPRuntimeSecret,
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("development defaults rejected: %v", err)
	}
}

func TestValidateRejectsProductionDefaults(t *testing.T) {
	cfg := &Config{
		AppEnv:           EnvProduction,
		JWTSecret:        ComposeJWTSecret,
		AdminPassword:    DefaultAdminPassword,
		UsageIngestToken: DefaultUsageIngestToken,
		APIKeyHashSecret: deriveHashSecret(ComposeJWTSecret),
		MCPRuntimeSecret: DefaultMCPRuntimeSecret,
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected production defaults to fail")
	}
}

func TestValidateAcceptsProductionSecrets(t *testing.T) {
	cfg := &Config{
		AppEnv:           EnvProduction,
		JWTSecret:        "production-jwt-secret-value-32chars",
		AdminPassword:    "production-admin",
		UsageIngestToken: "production-usage-token",
		APIKeyHashSecret: "production-api-key-hash-secret-32ch",
		MCPRuntimeSecret: "production-mcp-runtime-secret-32ch",
		KongAdminURL:     "http://kong:8001",
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("strong production secrets rejected: %v", err)
	}
}

func TestValidateRejectsPublicKongAdminWithoutAuth(t *testing.T) {
	cfg := &Config{
		AppEnv:           EnvProduction,
		JWTSecret:        "production-jwt-secret-value-32chars",
		AdminPassword:    "production-admin",
		UsageIngestToken: "production-usage-token",
		APIKeyHashSecret: "production-api-key-hash-secret-32ch",
		MCPRuntimeSecret: "production-mcp-runtime-secret-32ch",
		KongAdminURL:     "https://admin.example.com",
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected public Kong Admin URL without auth to fail")
	}
	cfg.KongAdminAuth.Token = "admin-token"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("authenticated public admin rejected: %v", err)
	}
}

func TestLoadProductionFailsWithoutSecrets(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("DATABASE_URL", "postgres://kong:kong@localhost:5432/gateway_manager?sslmode=disable")
	t.Setenv("KONG_ADMIN_URL", "http://localhost:8001")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("ADMIN_PASSWORD", "")
	t.Setenv("USAGE_INGEST_TOKEN", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected production load to fail")
	}
}

func TestLoadDevelopmentAppliesDefaults(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("DATABASE_URL", "postgres://kong:kong@localhost:5432/gateway_manager?sslmode=disable")
	t.Setenv("KONG_ADMIN_URL", "http://localhost:8001")
	os.Unsetenv("JWT_SECRET")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("development load: %v", err)
	}
	if cfg.JWTSecret == "" || cfg.AdminPassword == "" || cfg.APIKeyHashSecret == "" || cfg.MCPRuntimeSecret == "" {
		t.Fatalf("defaults missing: %+v", cfg)
	}
	if cfg.MCPSSEEnabled {
		t.Fatal("MCP_SSE_ENABLED should default to false")
	}
}

func TestLoadMCPSSEEnabled(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("DATABASE_URL", "postgres://kong:kong@localhost:5432/gateway_manager?sslmode=disable")
	t.Setenv("KONG_ADMIN_URL", "http://localhost:8001")
	t.Setenv("MCP_SSE_ENABLED", "true")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !cfg.MCPSSEEnabled {
		t.Fatal("expected MCP_SSE_ENABLED=true")
	}
}
