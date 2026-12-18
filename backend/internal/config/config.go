package config

import (
	"errors"
	"log"
	"os"

	"github.com/spf13/viper"
)

type Config struct {
	Port             string
	DatabaseURL      string
	RedisURL         string
	KongAdminURL     string
	JWTSecret        string
	AdminUsername    string
	AdminPassword    string
	UsageIngestToken string
	UsageIngestURL   string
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
		JWTSecret:        viper.GetString("JWT_SECRET"),
		AdminUsername:    viper.GetString("ADMIN_USERNAME"),
		AdminPassword:    viper.GetString("ADMIN_PASSWORD"),
		UsageIngestToken: viper.GetString("USAGE_INGEST_TOKEN"),
		UsageIngestURL:   viper.GetString("USAGE_INGEST_URL"),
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
	return cfg
}
