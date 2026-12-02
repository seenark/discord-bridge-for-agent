package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

// SessionExpiry is when a session last used at t expires (30-day sliding window).
func SessionExpiry(t time.Time) time.Time { return t.AddDate(0, 0, 30) }

// Session is the owner's login. The cookie value is never stored, only its hash.
type Session struct {
	CSRFToken string    `json:"-"`
	CreatedAt time.Time `json:"-"`
	ExpiresAt time.Time `json:"-"`
}

// HashSecret is the lowercase hex SHA-256 used for session ids and API keys.
func HashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}
