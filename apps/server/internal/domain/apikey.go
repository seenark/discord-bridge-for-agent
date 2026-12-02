package domain

import (
	"crypto/rand"
	"encoding/base64"
	"time"
)

type Scope string

const (
	ScopeJobsRead Scope = "jobs:read" // get_job, get_attachment
	ScopeJobsWork Scope = "jobs:work" // every other tool
)

func (s Scope) Valid() bool { return s == ScopeJobsRead || s == ScopeJobsWork }

// DefaultKeyExpiry is the default API key expiry: 90 days from now.
func DefaultKeyExpiry(now time.Time) time.Time { return now.AddDate(0, 0, 90) }

// APIKey is the stored side of an agent credential. The plaintext key and
// its hash never leave the store/auth code.
type APIKey struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"` // first 8 characters, for display
	Scopes     []Scope    `json:"scopes"`
	ExpiresAt  time.Time  `json:"expires_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
	LastUsedIP string     `json:"last_used_ip"`
	CreatedAt  time.Time  `json:"created_at"`
}

func (k APIKey) HasScope(s Scope) bool {
	for _, have := range k.Scopes {
		if have == s {
			return true
		}
	}
	return false
}

// Active reports whether the key may authenticate at now.
func (k APIKey) Active(now time.Time) bool {
	return k.RevokedAt == nil && now.Before(k.ExpiresAt)
}

// KeyPrefix is the literal prefix of every key.
const KeyPrefix = "rly_"

// NewAPIKeyPlaintext returns "rly_" + 32 random bytes base64url.
func NewAPIKeyPlaintext() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return KeyPrefix + base64.RawURLEncoding.EncodeToString(b[:]), nil
}

// HashAPIKey is the hex SHA-256 that the store keeps instead of the key.
func HashAPIKey(plaintext string) string { return HashSecret(plaintext) }

// DisplayPrefix is what the UI shows to identify a key.
func DisplayPrefix(plaintext string) string {
	if len(plaintext) < 8 {
		return plaintext
	}
	return plaintext[:8]
}
