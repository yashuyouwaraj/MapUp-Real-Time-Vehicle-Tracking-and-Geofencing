package database

import (
	"context"
	"testing"
)

func TestNewPoolDoesNotRequireDatabaseAtStartup(t *testing.T) {
	pool, err := NewPool(context.Background(), "postgres://test:test@127.0.0.1:1/test?sslmode=disable")
	if err != nil {
		t.Fatalf("create pool while database is unavailable: %v", err)
	}
	pool.Close()
}
