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

type keyedWindow struct {
	startedAt time.Time
	count     int
}

type KeyedWindowLimiter struct {
	mu       sync.Mutex
	limit    int
	window   time.Duration
	capacity int
	entries  map[string]keyedWindow
}

func NewWindowLimiter(limit int, window time.Duration) *WindowLimiter {
	return &WindowLimiter{limit: limit, window: window}
}

func NewKeyedWindowLimiter(limit int, window time.Duration, capacity int) *KeyedWindowLimiter {
	return &KeyedWindowLimiter{
		limit:    limit,
		window:   window,
		capacity: capacity,
		entries:  make(map[string]keyedWindow),
	}
}

func (l *KeyedWindowLimiter) Allow(key string) bool {
	if l.limit < 1 || l.window <= 0 || l.capacity < 1 {
		return false
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	entry, exists := l.entries[key]
	if exists && now.Before(entry.startedAt.Add(l.window)) {
		if entry.count >= l.limit {
			return false
		}
		entry.count++
		l.entries[key] = entry
		return true
	}

	if len(l.entries) >= l.capacity {
		for existingKey, existing := range l.entries {
			if !now.Before(existing.startedAt.Add(l.window)) {
				delete(l.entries, existingKey)
			}
		}
		if len(l.entries) >= l.capacity {
			return false
		}
	}
	l.entries[key] = keyedWindow{startedAt: now, count: 1}
	return true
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
