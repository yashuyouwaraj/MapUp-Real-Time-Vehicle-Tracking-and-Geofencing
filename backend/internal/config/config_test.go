package config

import (
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func setValidEnvironment(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost/geofencing?sslmode=verify-full")
	t.Setenv("SERVER_PORT", "")
	t.Setenv("GIN_MODE", "")
	t.Setenv("DATABASE_CONNECT_TIMEOUT", "")
	t.Setenv("REQUEST_TIMEOUT", "")
}

func TestLoadUsesDevelopmentDefaultsAndAllowsProductionValues(t *testing.T) {
	setValidEnvironment(t)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("load defaults: %v", err)
	}
	if cfg.GinMode != gin.DebugMode ||
		cfg.DatabaseConnectTimeout != 5*time.Second ||
		cfg.RequestTimeout != 15*time.Second {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	t.Setenv("GIN_MODE", gin.ReleaseMode)
	t.Setenv("DATABASE_CONNECT_TIMEOUT", "3s")
	t.Setenv("REQUEST_TIMEOUT", "20s")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("load production settings: %v", err)
	}
	if cfg.GinMode != gin.ReleaseMode ||
		cfg.DatabaseConnectTimeout != 3*time.Second ||
		cfg.RequestTimeout != 20*time.Second {
		t.Fatalf("unexpected production settings: %+v", cfg)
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
