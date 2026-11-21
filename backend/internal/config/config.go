package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is the complete runtime configuration for the API process.
// Every field is sourced from the environment; nothing is hardcoded.
type Config struct {
	Env            string
	HTTPAddr       string
	LogLevel       string
	DatabaseURL    string
	RedisAddr      string
	RedisPassword  string
	RedisDB        int
	JWTSecret      string
	JWTTTL         time.Duration
	JWTIssuer      string
	EngineAddr     string
	EngineTimeout  time.Duration
	AutoMigrate    bool
	CORSOrigins    []string
	RateLimitPerMin int

	BootstrapAdminEmail    string
	BootstrapAdminPassword string
}

func (c Config) IsProduction() bool { return c.Env == "production" }

// Load reads and validates configuration from the process environment.
func Load() (Config, error) {
	cfg := Config{
		Env:             env("CF_ENV", "development"),
		HTTPAddr:        env("CF_HTTP_ADDR", ":8080"),
		LogLevel:        env("CF_LOG_LEVEL", "info"),
		DatabaseURL:     os.Getenv("CF_DATABASE_URL"),
		RedisAddr:       env("CF_REDIS_ADDR", "localhost:6379"),
		RedisPassword:   os.Getenv("CF_REDIS_PASSWORD"),
		JWTSecret:       os.Getenv("CF_JWT_SECRET"),
		JWTIssuer:       env("CF_JWT_ISSUER", "cloudforge"),
		EngineAddr:      env("CF_ENGINE_ADDR", "localhost:50051"),
		AutoMigrate:     envBool("CF_AUTO_MIGRATE", true),
		BootstrapAdminEmail:    os.Getenv("CF_BOOTSTRAP_ADMIN_EMAIL"),
		BootstrapAdminPassword: os.Getenv("CF_BOOTSTRAP_ADMIN_PASSWORD"),
	}

	var err error
	if cfg.RedisDB, err = envInt("CF_REDIS_DB", 0); err != nil {
		return Config{}, err
	}
	if cfg.RateLimitPerMin, err = envInt("CF_RATE_LIMIT_PER_MIN", 20); err != nil {
		return Config{}, err
	}
	if cfg.JWTTTL, err = time.ParseDuration(env("CF_JWT_TTL", "1h")); err != nil {
		return Config{}, fmt.Errorf("CF_JWT_TTL: %w", err)
	}
	if cfg.EngineTimeout, err = time.ParseDuration(env("CF_ENGINE_TIMEOUT", "5s")); err != nil {
		return Config{}, fmt.Errorf("CF_ENGINE_TIMEOUT: %w", err)
	}
	cfg.CORSOrigins = splitCSV(env("CF_CORS_ORIGINS", "http://localhost:5173"))

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) validate() error {
	if c.DatabaseURL == "" {
		return fmt.Errorf("CF_DATABASE_URL is required")
	}
	if len(c.JWTSecret) < 32 {
		return fmt.Errorf("CF_JWT_SECRET must be at least 32 characters")
	}
	if c.IsProduction() && strings.HasPrefix(c.JWTSecret, "CHANGE_ME") {
		return fmt.Errorf("CF_JWT_SECRET still contains the example placeholder")
	}
	if c.RateLimitPerMin <= 0 {
		return fmt.Errorf("CF_RATE_LIMIT_PER_MIN must be positive")
	}
	if c.JWTTTL <= 0 || c.JWTTTL > 24*time.Hour {
		return fmt.Errorf("CF_JWT_TTL must be between 0 and 24h")
	}
	if c.EngineTimeout <= 0 {
		return fmt.Errorf("CF_ENGINE_TIMEOUT must be positive")
	}
	return nil
}

func env(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	value, ok := os.LookupEnv(key)
	if !ok || value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envInt(key string, fallback int) (int, error) {
	value, ok := os.LookupEnv(key)
	if !ok || value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer: %w", key, err)
	}
	return parsed, nil
}

func splitCSV(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
