package config

import (
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Address      string
	StorageRoot  string
	DatabaseURL  string
	CORSOrigins  []string
	MaxBodyBytes int64
}

func Load() Config {
	_ = godotenv.Load()

	return Config{
		Address:      env("ADDRESS", ":8080"),
		StorageRoot:  env("STORAGE_ROOT", "./data/files"),
		DatabaseURL:  env("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/react_storage?sslmode=disable"),
		CORSOrigins:  envList("CORS_ORIGINS", []string{"*"}),
		MaxBodyBytes: envInt64("MAX_BODY_BYTES", 0),
	}
}

func env(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func envList(key string, fallback []string) []string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	parts := strings.Split(value, ",")
	items := make([]string, 0, len(parts))
	for _, part := range parts {
		item := strings.TrimSpace(part)
		if item != "" {
			items = append(items, item)
		}
	}
	if len(items) == 0 {
		return fallback
	}
	return items
}

func envInt64(key string, fallback int64) int64 {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed < 0 {
		return fallback
	}
	return parsed
}
