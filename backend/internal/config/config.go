package config

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

type Config struct {
	DatabaseURL             string
	ServerHost              string
	ServerPort              string
	GinMode                 string
	AuthUsername            string
	AuthPassword            string
	AuthSigningKey          []byte
	AuthCookieSecure        bool
	DatabaseConnectTimeout  time.Duration
	RequestTimeout          time.Duration
	LocationRateLimitMax    int
	LocationRateLimitWindow time.Duration
}

func Load() (Config, error) {
	var err error
	renderPort := os.Getenv("PORT")
	serverPort := renderPort
	if serverPort == "" {
		serverPort = envOrDefault("SERVER_PORT", "8080")
	}
	serverHost := os.Getenv("SERVER_HOST")
	if serverHost == "" && renderPort != "" {
		serverHost = "0.0.0.0"
	}

	cfg := Config{
		DatabaseURL:    os.Getenv("DATABASE_URL"),
		ServerHost:     serverHost,
		ServerPort:     serverPort,
		GinMode:        envOrDefault("GIN_MODE", gin.DebugMode),
		AuthUsername:   os.Getenv("AUTH_USERNAME"),
		AuthPassword:   os.Getenv("AUTH_PASSWORD"),
		AuthSigningKey: []byte(os.Getenv("AUTH_SECRET")),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.AuthUsername == "" || cfg.AuthPassword == "" {
		return Config{}, fmt.Errorf("AUTH_USERNAME and AUTH_PASSWORD are required")
	}
	if len(cfg.AuthSigningKey) < 32 {
		return Config{}, fmt.Errorf("AUTH_SECRET must contain at least 32 bytes")
	}
	cfg.AuthCookieSecure, err = strconv.ParseBool(envOrDefault("AUTH_COOKIE_SECURE", "false"))
	if err != nil {
		return Config{}, fmt.Errorf("AUTH_COOKIE_SECURE must be true or false")
	}

	cfg.DatabaseConnectTimeout, err = durationFromEnv("DATABASE_CONNECT_TIMEOUT", 5*time.Second)
	if err != nil {
		return Config{}, err
	}
	cfg.RequestTimeout, err = durationFromEnv("REQUEST_TIMEOUT", 15*time.Second)
	if err != nil {
		return Config{}, err
	}
	cfg.LocationRateLimitMax, err = positiveIntFromEnv("LOCATION_RATE_LIMIT_MAX", 120)
	if err != nil {
		return Config{}, err
	}
	cfg.LocationRateLimitWindow, err = durationFromEnv("LOCATION_RATE_LIMIT_WINDOW", time.Minute)
	if err != nil {
		return Config{}, err
	}

	port, err := strconv.Atoi(cfg.ServerPort)
	if err != nil || port < 1 || port > 65535 {
		return Config{}, fmt.Errorf("PORT or SERVER_PORT must be a valid TCP port")
	}

	switch cfg.GinMode {
	case gin.DebugMode, gin.ReleaseMode, gin.TestMode:
	default:
		return Config{}, fmt.Errorf("GIN_MODE must be debug, release, or test")
	}
	return cfg, nil
}

func positiveIntFromEnv(key string, fallback int) (int, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 {
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	return parsed, nil
}

func durationFromEnv(key string, fallback time.Duration) (time.Duration, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}

	duration, err := time.ParseDuration(value)
	if err != nil || duration <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration", key)
	}
	return duration, nil
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
