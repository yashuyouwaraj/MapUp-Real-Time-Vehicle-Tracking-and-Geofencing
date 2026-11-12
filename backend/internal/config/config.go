package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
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
	AllowedFrontendOrigins  []string
	ExpectedRenderHost      string
	VercelProxySecret       string
	WebSocketTicketTTL      time.Duration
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

	cfg.AllowedFrontendOrigins, err = originsFromEnv(os.Getenv("ALLOWED_FRONTEND_ORIGINS"))
	if err != nil {
		return Config{}, err
	}
	cfg.ExpectedRenderHost = strings.TrimSpace(os.Getenv("EXPECTED_RENDER_HOST"))
	cfg.VercelProxySecret = os.Getenv("VERCEL_PROXY_SECRET")
	if err := validateProxyConfiguration(cfg); err != nil {
		return Config{}, err
	}
	cfg.WebSocketTicketTTL, err = durationFromEnv("WS_TICKET_TTL", 45*time.Second)
	if err != nil {
		return Config{}, err
	}
	if cfg.WebSocketTicketTTL < 30*time.Second || cfg.WebSocketTicketTTL > 60*time.Second {
		return Config{}, fmt.Errorf("WS_TICKET_TTL must be between 30s and 60s")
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

func originsFromEnv(value string) ([]string, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	origins := strings.Split(value, ",")
	normalized := make([]string, 0, len(origins))
	seen := make(map[string]struct{}, len(origins))
	for _, origin := range origins {
		origin = strings.TrimSpace(origin)
		parsed, err := url.Parse(origin)
		if err != nil || parsed.User != nil || parsed.Opaque != "" || parsed.Host == "" ||
			strings.Contains(parsed.Host, "*") || parsed.Path != "" || parsed.RawQuery != "" ||
			parsed.Fragment != "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
			return nil, fmt.Errorf("ALLOWED_FRONTEND_ORIGINS must contain exact HTTP(S) origins")
		}
		if parsed.Scheme == "http" && !isLoopbackHost(parsed.Hostname()) {
			return nil, fmt.Errorf("ALLOWED_FRONTEND_ORIGINS may use HTTP only for localhost")
		}
		value := strings.ToLower(parsed.Scheme) + "://" + strings.ToLower(parsed.Host)
		if _, exists := seen[value]; exists {
			return nil, fmt.Errorf("ALLOWED_FRONTEND_ORIGINS must not contain duplicates")
		}
		seen[value] = struct{}{}
		normalized = append(normalized, value)
	}
	return normalized, nil
}

func validateProxyConfiguration(cfg Config) error {
	configured := cfg.VercelProxySecret != "" || cfg.ExpectedRenderHost != "" || len(cfg.AllowedFrontendOrigins) > 0
	if !configured {
		return nil
	}
	if len(cfg.AllowedFrontendOrigins) == 0 || cfg.ExpectedRenderHost == "" || len(cfg.VercelProxySecret) < 32 {
		return fmt.Errorf("ALLOWED_FRONTEND_ORIGINS, EXPECTED_RENDER_HOST, and a 32-byte VERCEL_PROXY_SECRET must be configured together")
	}
	parsed, err := url.Parse("https://" + cfg.ExpectedRenderHost)
	if err != nil || parsed.User != nil || parsed.Opaque != "" || parsed.Host == "" ||
		parsed.Hostname() == "" || strings.Contains(parsed.Host, "*") || parsed.Port() != "" ||
		parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" ||
		!strings.EqualFold(parsed.Host, cfg.ExpectedRenderHost) {
		return fmt.Errorf("EXPECTED_RENDER_HOST must be a hostname without a scheme or port")
	}
	return nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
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
