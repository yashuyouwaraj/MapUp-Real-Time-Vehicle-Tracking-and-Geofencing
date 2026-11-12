package config

import (
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func setValidEnvironment(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost/geofencing?sslmode=verify-full")
	t.Setenv("SERVER_HOST", "")
	t.Setenv("SERVER_PORT", "")
	t.Setenv("GIN_MODE", "")
	t.Setenv("AUTH_USERNAME", "operator")
	t.Setenv("AUTH_PASSWORD", "test-password")
	t.Setenv("AUTH_SECRET", "test-signing-key-that-is-at-least-32-bytes")
	t.Setenv("AUTH_COOKIE_SECURE", "")
	t.Setenv("DATABASE_CONNECT_TIMEOUT", "")
	t.Setenv("REQUEST_TIMEOUT", "")
	t.Setenv("LOCATION_RATE_LIMIT_MAX", "")
	t.Setenv("LOCATION_RATE_LIMIT_WINDOW", "")
}

func TestLoadUsesDevelopmentDefaultsAndAllowsProductionValues(t *testing.T) {
	setValidEnvironment(t)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("load defaults: %v", err)
	}
	if cfg.GinMode != gin.DebugMode ||
		cfg.ServerHost != "" ||
		cfg.DatabaseConnectTimeout != 5*time.Second ||
		cfg.RequestTimeout != 15*time.Second ||
		cfg.LocationRateLimitMax != 120 ||
		cfg.LocationRateLimitWindow != time.Minute {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	t.Setenv("GIN_MODE", gin.ReleaseMode)
	t.Setenv("SERVER_HOST", "127.0.0.1")
	t.Setenv("AUTH_COOKIE_SECURE", "true")
	t.Setenv("DATABASE_CONNECT_TIMEOUT", "3s")
	t.Setenv("REQUEST_TIMEOUT", "20s")
	t.Setenv("LOCATION_RATE_LIMIT_MAX", "25")
	t.Setenv("LOCATION_RATE_LIMIT_WINDOW", "30s")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("load production settings: %v", err)
	}
	if cfg.GinMode != gin.ReleaseMode ||
		cfg.ServerHost != "127.0.0.1" ||
		cfg.DatabaseConnectTimeout != 3*time.Second ||
		cfg.RequestTimeout != 20*time.Second ||
		cfg.LocationRateLimitMax != 25 ||
		cfg.LocationRateLimitWindow != 30*time.Second {
		t.Fatalf("unexpected production settings: %+v", cfg)
	}

}

func TestLoadRejectsInvalidLocationRateLimitConfiguration(t *testing.T) {
	for key, value := range map[string]string{
		"LOCATION_RATE_LIMIT_MAX":    "0",
		"LOCATION_RATE_LIMIT_WINDOW": "0s",
	} {
		t.Run(key, func(t *testing.T) {
			setValidEnvironment(t)
			t.Setenv(key, value)
			if _, err := Load(); err == nil {
				t.Fatalf("expected invalid %s to be rejected", key)
			}
		})
	}
}

func TestLoadRejectsMissingOrShortAuthenticationConfiguration(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{name: "username", key: "AUTH_USERNAME"},
		{name: "password", key: "AUTH_PASSWORD"},
		{name: "short signing key", key: "AUTH_SECRET", value: "short"},
		{name: "invalid secure cookie", key: "AUTH_COOKIE_SECURE", value: "sometimes"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			setValidEnvironment(t)
			t.Setenv(test.key, test.value)
			if _, err := Load(); err == nil {
				t.Fatalf("expected invalid %s to be rejected", test.key)
			}
		})
	}
}

func TestLoadRejectsNonPositiveOrInvalidTimeouts(t *testing.T) {
	for _, key := range []string{"DATABASE_CONNECT_TIMEOUT", "REQUEST_TIMEOUT"} {
		for _, value := range []string{"0s", "-1s", "invalid"} {
			t.Run(key+"/"+value, func(t *testing.T) {
				setValidEnvironment(t)
				t.Setenv(key, value)
				if _, err := Load(); err == nil {
					t.Fatalf("expected invalid %s to be rejected", key)
				}
			})
		}
	}
}
