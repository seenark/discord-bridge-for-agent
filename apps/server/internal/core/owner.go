// OWNER: Owner API agent. Implement every method in this file, its store
// queries in store_owner.go next to it (package core), the HTTP layer in
// internal/httpapi/owner_routes.go (+ more files named owner_*.go), and
// migrations in internal/store/migrations/0200-0299.
//
// Settings (s.Settings, s.UpdateSettings, s.SetPaused) and audit append
// (s.Audit) already exist; this file adds the rest of the owner surface.
// Every mutation here writes an audit entry in the same transaction
// (store.AppendAudit with the tx).
package core

import (
	"context"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/api"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
)

// ---- Sessions -----------------------------------------------------------

// CreateSession starts an owner session and returns the cookie value (stored
// hashed) and the session. Expires at domain.SessionExpiry(now).
func (s *Service) CreateSession(ctx context.Context) (cookieValue string, sess domain.Session, err error) {
	return "", domain.Session{}, ErrNotImplemented
}

// LookupSession resolves a cookie value and slides the expiry. Unknown or
// expired sessions return ErrUnauthorized.
func (s *Service) LookupSession(ctx context.Context, cookieValue string) (domain.Session, error) {
	return domain.Session{}, ErrNotImplemented
}

// DeleteSession ends one session (logout).
func (s *Service) DeleteSession(ctx context.Context, cookieValue string) error {
	return ErrNotImplemented
}

// DeleteAllSessions ends every session (logout-all).
func (s *Service) DeleteAllSessions(ctx context.Context) error {
	return ErrNotImplemented
}

// ---- Audit log ----------------------------------------------------------

// ListAudit pages the audit log newest first.
func (s *Service) ListAudit(ctx context.Context, req api.AuditListRequest) (api.AuditListResponse, error) {
	return api.AuditListResponse{}, ErrNotImplemented
}

// ---- Project mappings ---------------------------------------------------

func (s *Service) ListMappings(ctx context.Context) ([]domain.ChannelMapping, error) {
	return nil, ErrNotImplemented
}

func (s *Service) CreateMapping(ctx context.Context, req api.MappingRequest) (domain.ChannelMapping, error) {
	return domain.ChannelMapping{}, ErrNotImplemented
}

func (s *Service) UpdateMapping(ctx context.Context, id int64, req api.MappingRequest) (domain.ChannelMapping, error) {
	return domain.ChannelMapping{}, ErrNotImplemented
}

func (s *Service) DeleteMapping(ctx context.Context, id int64) error {
	return ErrNotImplemented
}

// ---- Categories (seeded by SeedCategories) ------------------------------

func (s *Service) ListCategories(ctx context.Context) ([]domain.Category, error) {
	return nil, ErrNotImplemented
}

func (s *Service) CreateCategory(ctx context.Context, req api.CategoryRequest) (domain.Category, error) {
	return domain.Category{}, ErrNotImplemented
}

// UpdateCategory edits the category called name (the name itself may change).
func (s *Service) UpdateCategory(ctx context.Context, name string, req api.CategoryRequest) (domain.Category, error) {
	return domain.Category{}, ErrNotImplemented
}

func (s *Service) DeleteCategory(ctx context.Context, name string) error {
	return ErrNotImplemented
}

// ---- Export / import ------------------------------------------------------

// ExportConfig returns settings, mappings and categories as one document.
func (s *Service) ExportConfig(ctx context.Context) (api.ExportDocument, error) {
	return api.ExportDocument{}, ErrNotImplemented
}

// ImportConfig replaces settings, mappings and categories atomically.
func (s *Service) ImportConfig(ctx context.Context, doc api.ExportDocument) (api.ImportResponse, error) {
	return api.ImportResponse{}, ErrNotImplemented
}

// ---- API keys -------------------------------------------------------------

// CreateAPIKey generates a key (domain.NewAPIKeyPlaintext), stores only its
// hash and display prefix, and returns the plaintext exactly once.
func (s *Service) CreateAPIKey(ctx context.Context, req api.CreateKeyRequest) (api.CreateKeyResponse, error) {
	return api.CreateKeyResponse{}, ErrNotImplemented
}

func (s *Service) ListAPIKeys(ctx context.Context) ([]api.KeyView, error) {
	return nil, ErrNotImplemented
}

func (s *Service) RevokeAPIKey(ctx context.Context, id int64) error {
	return ErrNotImplemented
}

// AuthenticateAPIKey verifies a Bearer key for the MCP endpoint. It enforces
// the failed-attempt limit (10 per minute per ip, then ErrRateLimited until
// the minute ends), rejects unknown, revoked and expired keys with
// ErrUnauthorized, records last use and ip, and DMs the owner (NotifyOwner)
// the first time a key is used from a new ip. The returned key carries the
// scopes the MCP layer checks.
func (s *Service) AuthenticateAPIKey(ctx context.Context, plaintext, ip string) (domain.APIKey, error) {
	return domain.APIKey{}, ErrNotImplemented
}
