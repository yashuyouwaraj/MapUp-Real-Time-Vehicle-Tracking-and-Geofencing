package database

import (
	"context"
	"testing"
	"time"
)

func TestNewPoolDoesNotRequireDatabaseAtStartup(t *testing.T) {
	pool, err := NewPool(
		context.Background(),
		"postgres://test:test@127.0.0.1:1/test?sslmode=verify-full",
		5*time.Second,
	)
	if err != nil {
		t.Fatalf("create pool while database is unavailable: %v", err)
	}
	if got := pool.Config().ConnConfig.ConnectTimeout; got != 5*time.Second {
		t.Errorf("connection timeout = %s, want 5s", got)
	}
	if pool.Config().ConnConfig.TLSConfig == nil {
		t.Error("expected verify-full URL to configure TLS")
	}
	pool.Close()
}

func TestNewPoolRequiresBoundedConnectTimeout(t *testing.T) {
	_, err := NewPool(context.Background(), "postgres://test:test@127.0.0.1:1/test", 0)
	if err == nil {
		t.Fatal("expected a non-positive connect timeout to be rejected")
	}
}
