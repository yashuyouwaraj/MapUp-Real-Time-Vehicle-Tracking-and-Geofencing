package ratelimit

import (
	"testing"
	"time"
)

func TestWindowLimiterAllowsLimitAndRecoversAfterWindow(t *testing.T) {
	limiter := NewWindowLimiter(2, time.Minute)
	start := time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC)
	if !limiter.AllowAt(start) || !limiter.AllowAt(start.Add(time.Second)) {
		t.Fatal("requests within the configured limit were rejected")
	}

	if limiter.AllowAt(start.Add(2 * time.Second)) {
		t.Fatal("request above the configured limit was allowed")
	}
	if !limiter.AllowAt(start.Add(time.Minute)) {
		t.Fatal("request was not allowed after the window elapsed")
	}
}

func TestKeyedWindowLimiterEnforcesIndependentBoundedClientWindows(t *testing.T) {
	limiter := NewKeyedWindowLimiter(2, time.Hour, 2)
	if !limiter.Allow("client-1") || !limiter.Allow("client-1") || limiter.Allow("client-1") {
		t.Fatal("client limit was not enforced")
	}
	if !limiter.Allow("client-2") {
		t.Fatal("one client's requests affected another client")
	}
	if limiter.Allow("client-3") {
		t.Fatal("limiter exceeded its configured client capacity")
	}
}
