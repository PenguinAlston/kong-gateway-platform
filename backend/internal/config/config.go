package config

import (
	"log"
	"os"

	"github.com/spf13/viper"
)

type Config struct {
	Port         string
	DatabaseURL  string
	RedisURL     string
	KongAdminURL string
	JWTSecret    string
}

func Load() *Config {
	viper.SetConfigFile(".env")
	viper.AutomaticEnv()

	_ = viper.ReadInConfig()

	cfg := &Config{
		Port:         viper.GetString("PORT"),
		DatabaseURL:  viper.GetString("DATABASE_URL"),
		RedisURL:     viper.GetString("REDIS_URL"),
		KongAdminURL: viper.GetString("KONG_ADMIN_URL"),
		JWTSecret:    viper.GetString("JWT_SECRET"),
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
	if cfg.JWTSecret == "" {
		cfg.JWTSecret = "dev-secret-change-me"
	}
	_ = os.Setenv("JWT_SECRET", cfg.JWTSecret)
	return cfg
}
