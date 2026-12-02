package core

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"
)

const (
	// maxKeyFailures is the failed API key attempts one client IP may make
	// per window before every attempt is ErrRateLimited until the window ends.
	maxKeyFailures = 10
	keyFailWindow  = time.Minute
)

type failureWindow struct {
	start time.Time
	n     int
}

// ownerMem is the Owner API's only in-memory state: the failed-attempt
// limiter keyed by client IP. It is time-driven by the Service clock.
type ownerMem struct {
	mu       sync.Mutex
	failures map[string]*failureWindow
}

// blocked reports whether ip has used up its failures in the current window.
func (m *ownerMem) blocked(ip string, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	w := m.failures[ip]
	return w != nil && now.Before(w.start.Add(keyFailWindow)) && w.n >= maxKeyFailures
}

// fail records one failed attempt from ip.
func (m *ownerMem) fail(ip string, now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failures == nil {
		m.failures = make(map[string]*failureWindow)
	}
	if len(m.failures) > 1024 {
		for k, w := range m.failures {
			if !now.Before(w.start.Add(keyFailWindow)) {
				delete(m.failures, k)
			}
		}
	}
	w := m.failures[ip]
	if w == nil || !now.Before(w.start.Add(keyFailWindow)) {
		m.failures[ip] = &failureWindow{start: now, n: 1}
		return
	}
	w.n++
}

// ownRandomToken is n random bytes, base64url without padding.
func ownRandomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
