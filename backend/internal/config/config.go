package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// Config holds all runtime settings loaded from environment variables.
type Config struct {
	Port         string
	GinMode      string
	MongoURI     string
	MongoDB      string
	RedisURL     string
	JWTSecret    string
	VoterSecret  string
	CORSOrigins  []string
	CookieSecure bool
}

// Load reads .env if present and validates required configuration.
func Load() (*Config, error) {
	// Load .env if it exists; ignore missing file in container/cloud environments.
	_ = godotenv.Load()

	cfg := &Config{
		Port:         getEnv("PORT", "8080"),
		GinMode:      getEnv("GIN_MODE", "debug"),
		MongoURI:     getEnv("MONGO_URI", "mongodb://localhost:27017"),
		MongoDB:      getEnv("MONGO_DB", "livepoll"),
		RedisURL:     getEnv("REDIS_URL", "redis://localhost:6379"),
		JWTSecret:    getEnv("JWT_SECRET", "dev-insecure-jwt-secret-change-me"),
		VoterSecret:  getEnv("VOTER_SECRET", "dev-insecure-voter-secret-change-me"),
		CORSOrigins:  parseOrigins(getEnv("CORS_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173")),
		CookieSecure: getEnvBool("COOKIE_SECURE", false),
	}

	if cfg.GinMode == "release" {
		if len(cfg.JWTSecret) < 32 || strings.Contains(cfg.JWTSecret, "dev-") {
			return nil, fmt.Errorf("JWT_SECRET must be at least 32 characters and non-default in release mode")
		}
		if len(cfg.VoterSecret) < 32 || strings.Contains(cfg.VoterSecret, "dev-") {
			return nil, fmt.Errorf("VOTER_SECRET must be at least 32 characters and non-default in release mode")
		}
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return parsed
}

func parseOrigins(raw string) []string {
	parts := strings.Split(raw, ",")
	origins := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimRight(strings.TrimSpace(p), "/")
		if trimmed != "" {
			origins = append(origins, trimmed)
		}
	}
	return origins
}
