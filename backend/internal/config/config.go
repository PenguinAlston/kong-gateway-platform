package config

import (
	"errors"
	"log"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/viper"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/kong"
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
	Port               string
	DatabaseURL        string
	RedisURL           string
	KongAdminURL       string
	KongProxyURL       string
	KongAdminAuth      kong.Auth
	JWTSecret          string
	AdminUsername      string
	AdminPassword      string
	UsageIngestToken   string
	UsageIngestURL     string
	CORSAllowedOrigins []string
}

func Load() *Config {
	viper.SetConfigFile(".env")
	viper.AutomaticEnv()

	if err := viper.ReadInConfig(); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Printf("config file not loaded: %v", err)
	}

	cfg := &Config{
		Port:             viper.GetString("PORT"),
		DatabaseURL:      viper.GetString("DATABASE_URL"),
		RedisURL:         viper.GetString("REDIS_URL"),
		KongAdminURL:     viper.GetString("KONG_ADMIN_URL"),
		KongProxyURL:     viper.GetString("KONG_PROXY_URL"),
		JWTSecret:        viper.GetString("JWT_SECRET"),
		AdminUsername:    viper.GetString("ADMIN_USERNAME"),
		AdminPassword:    viper.GetString("ADMIN_PASSWORD"),
		UsageIngestToken: viper.GetString("USAGE_INGEST_TOKEN"),
		UsageIngestURL:   viper.GetString("USAGE_INGEST_URL"),
		KongAdminAuth: kong.Auth{
			Token:        viper.GetString("KONG_ADMIN_TOKEN"),
			Username:     viper.GetString("KONG_ADMIN_USERNAME"),
			Password:     viper.GetString("KONG_ADMIN_PASSWORD"),
			APIKey:       viper.GetString("KONG_ADMIN_API_KEY"),
			APIKeyHeader: viper.GetString("KONG_ADMIN_API_KEY_HEADER"),
		},
		CORSAllowedOrigins: ParseOrigins(viper.GetString("CORS_ALLOWED_ORIGINS")),
	}
	if cfg.Port == "" {
		cfg.Port = "8080"
	}
	if cfg.DatabaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	if cfg.KongAdminURL == "" {
		log.Fatal("KONG_ADMIN_URL is required")
	}
	if cfg.KongProxyURL == "" {
		cfg.KongProxyURL = proxyFromAdmin(cfg.KongAdminURL)
	}
	if cfg.RedisURL == "" {
		cfg.RedisURL = "redis://localhost:6379/0"
	}
	if cfg.JWTSecret == "" {
		cfg.JWTSecret = "dev-secret-change-me"
	}
	if cfg.AdminUsername == "" {
		cfg.AdminUsername = "admin"
	}
	if cfg.AdminPassword == "" {
		cfg.AdminPassword = "admin123"
	}
	if cfg.UsageIngestToken == "" {
		cfg.UsageIngestToken = "dev-usage-token"
	}
	if cfg.KongAdminAuth.APIKeyHeader == "" {
		cfg.KongAdminAuth.APIKeyHeader = "apikey"
	}
	return cfg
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
