package config

import (
	"fmt"
	"os"
	"strconv"

	"github.com/gin-gonic/gin"
)

type Config struct {
	DatabaseURL string
	ServerPort  string
	GinMode     string
}

func Load() (Config, error) {
	cfg := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		ServerPort:  envOrDefault("SERVER_PORT", "8080"),
		GinMode:     envOrDefault("GIN_MODE", gin.DebugMode),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	port, err := strconv.Atoi(cfg.ServerPort)
	if err != nil || port < 1 || port > 65535 {
		return Config{}, fmt.Errorf("SERVER_PORT must be a valid TCP port")
	}

	switch cfg.GinMode {
	case gin.DebugMode, gin.ReleaseMode, gin.TestMode:
	default:
		return Config{}, fmt.Errorf("GIN_MODE must be debug, release, or test")
	}

	return cfg, nil
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
