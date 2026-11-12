package ratelimit

import (
	"sync"
	"time"
)

type WindowLimiter struct {
	mu        sync.Mutex
	limit     int
	window    time.Duration
	startedAt time.Time
	count     int
}

func NewWindowLimiter(limit int, window time.Duration) *WindowLimiter {
	return &WindowLimiter{limit: limit, window: window}
}

func (l *WindowLimiter) Allow() bool {
	return l.AllowAt(time.Now())
}

func (l *WindowLimiter) AllowAt(now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.startedAt.IsZero() || !now.Before(l.startedAt.Add(l.window)) {
		l.startedAt = now
		l.count = 0
	}
	if l.count >= l.limit {
		return false
	}
	l.count++
	return true
}
