// server/internal/config/config.go
package config

import (
	"errors"
	"os"
)

// Config holds every setting the server reads at startup.
type Config struct {
	DatabaseURL string
	HTTPAddr    string
	LogLevel    string
	TokenSecret []byte
}

// Load reads settings from environment variables.
// It fails early if a required one is missing, instead of crashing later.
func Load() (Config, error) {
	cfg := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		HTTPAddr:    getenv("HTTP_ADDR", ":8080"),
		LogLevel:    getenv("LOG_LEVEL", "info"),
		TokenSecret: []byte(os.Getenv("TOKEN_SECRET")),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if len(cfg.TokenSecret) < 32 {
		return Config{}, errors.New("TOKEN_SECRET must be at least 32 characters (try: openssl rand -base64 32)")
	}
	return cfg, nil
}

// getenv returns the variable's value, or fallback if it is unset.
func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}