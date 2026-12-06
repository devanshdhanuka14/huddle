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
}

// Load reads settings from environment variables.
// It fails early if a required one is missing, instead of crashing later.
func Load() (Config, error) {
	cfg := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		HTTPAddr:    getenv("HTTP_ADDR", ":8080"),
		LogLevel:    getenv("LOG_LEVEL", "info"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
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
