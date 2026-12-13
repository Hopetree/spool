package api

import (
	"sync"
	"time"
)

type limitEntry struct {
	failures    int
	lockedUntil time.Time
}

// loginLimiter locks a username+IP pair after repeated failures.
type loginLimiter struct {
	mu          sync.Mutex
	entries     map[string]*limitEntry
	maxFailures int
	lockout     time.Duration
	maxEntries  int
	lastSweep   time.Time
	now         func() time.Time
}

const limiterMaxEntries = 10000

func newLoginLimiter(maxFailures int, lockout time.Duration, now func() time.Time) *loginLimiter {
	return &loginLimiter{
		entries:     make(map[string]*limitEntry),
		maxFailures: maxFailures,
		lockout:     lockout,
		maxEntries:  limiterMaxEntries,
		now:         now,
	}
}

func (l *loginLimiter) sweepLocked(now time.Time) {
	for key, entry := range l.entries {
		if !entry.lockedUntil.IsZero() && now.After(entry.lockedUntil) {
			delete(l.entries, key)
		}
	}
	l.lastSweep = now
}

func (l *loginLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.entries[key]
	if e == nil || e.lockedUntil.IsZero() {
		return true
	}
	return l.now().After(e.lockedUntil)
}

func (l *loginLimiter) Fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if l.lastSweep.IsZero() || now.Sub(l.lastSweep) > 5*time.Minute {
		l.sweepLocked(now)
	}
	if len(l.entries) >= l.maxEntries {
		l.sweepLocked(now)
		for victim := range l.entries {
			if len(l.entries) < l.maxEntries {
				break
			}
			delete(l.entries, victim)
		}
	}
	e := l.entries[key]
	if e == nil {
		e = &limitEntry{}
		l.entries[key] = e
	}
	if !e.lockedUntil.IsZero() && now.After(e.lockedUntil) {
		e.failures = 0
		e.lockedUntil = time.Time{}
	}
	e.failures++
	if e.failures >= l.maxFailures {
		e.failures = 0
		e.lockedUntil = now.Add(l.lockout)
	}
}

func (l *loginLimiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, key)
}
