// Owner surface of Core: sessions, audit log, project mappings, categories,
// export/import and API keys. Every mutation writes its audit entry in the
// same transaction. Queries live in store_owner.go.
package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/api"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/store"
)

// sessionSlideEvery limits how often a lookup writes the sliding expiry.
const sessionSlideEvery = time.Hour

const (
	ownDefaultPageSize = 50
	ownMaxPageSize     = 200
	maxKeyDays         = 3650
)

// ---- Sessions -----------------------------------------------------------

// CreateSession starts an owner session and returns the cookie value (stored
// hashed) and the session. Expires at domain.SessionExpiry(now).
func (s *Service) CreateSession(ctx context.Context) (cookieValue string, sess domain.Session, err error) {
	cookieValue, err = ownRandomToken(32)
	if err != nil {
		return "", domain.Session{}, err
	}
	csrf, err := ownRandomToken(32)
	if err != nil {
		return "", domain.Session{}, err
	}
	now := s.clock.Now()
	sess = domain.Session{CSRFToken: csrf, CreatedAt: now, ExpiresAt: domain.SessionExpiry(now)}
	err = s.store.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, store.Ms(now)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO sessions (id_hash, csrf_token, created_at, last_seen_at, expires_at) VALUES (?, ?, ?, ?, ?)`,
			domain.HashSecret(cookieValue), csrf, store.Ms(now), store.Ms(now), store.Ms(sess.ExpiresAt)); err != nil {
			return err
		}
		return store.AppendAudit(ctx, tx, now, domain.OwnerActor, domain.AuditActionLogin, "session", "")
	})
	if err != nil {
		return "", domain.Session{}, err
	}
	return cookieValue, sess, nil
}

// LookupSession resolves a cookie value and slides the expiry (writing at
// most once per hour). Unknown or expired sessions return ErrUnauthorized.
func (s *Service) LookupSession(ctx context.Context, cookieValue string) (domain.Session, error) {
	if cookieValue == "" {
		return domain.Session{}, ErrUnauthorized
	}
	hash := domain.HashSecret(cookieValue)
	row, err := ownGetSession(ctx, s.store.DB, hash)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Session{}, ErrUnauthorized
	}
	if err != nil {
		return domain.Session{}, err
	}
	now := s.clock.Now()
	if !now.Before(row.sess.ExpiresAt) {
		_, _ = s.store.DB.ExecContext(ctx, `DELETE FROM sessions WHERE id_hash = ?`, hash)
		return domain.Session{}, ErrUnauthorized
	}
	if now.Sub(row.lastSeen) >= sessionSlideEvery {
		next := domain.SessionExpiry(now)
		if err := ownSlideSession(ctx, s.store.DB, hash, now, next); err != nil {
			return domain.Session{}, err
		}
		row.sess.ExpiresAt = next
	}
	return row.sess, nil
}

// DeleteSession ends one session (logout).
func (s *Service) DeleteSession(ctx context.Context, cookieValue string) error {
	return s.store.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE id_hash = ?`, domain.HashSecret(cookieValue)); err != nil {
			return err
		}
		return store.AppendAudit(ctx, tx, s.clock.Now(), domain.OwnerActor, domain.AuditActionLogout, "session", "")
	})
}

// DeleteAllSessions ends every session (logout-all).
func (s *Service) DeleteAllSessions(ctx context.Context) error {
	return s.store.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM sessions`)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		return store.AppendAudit(ctx, tx, s.clock.Now(), domain.OwnerActor, domain.AuditActionLogoutAll,
			"sessions", fmt.Sprintf("%d sessions ended", n))
	})
}

// ---- Audit log ----------------------------------------------------------

func ownPageLimit(n int) int {
	switch {
	case n <= 0:
		return ownDefaultPageSize
	case n > ownMaxPageSize:
		return ownMaxPageSize
	}
	return n
}

// ListAudit pages the audit log newest first.
func (s *Service) ListAudit(ctx context.Context, req api.AuditListRequest) (api.AuditListResponse, error) {
	if req.BeforeID < 0 {
		return api.AuditListResponse{}, Invalid("before_id cannot be negative")
	}
	limit := ownPageLimit(req.Limit)
	entries, err := ownListAudit(ctx, s.store.DB, req.BeforeID, limit+1)
	if err != nil {
		return api.AuditListResponse{}, err
	}
	resp := api.AuditListResponse{Entries: entries}
	if len(entries) > limit {
		resp.Entries = entries[:limit]
		next := entries[limit-1].ID
		resp.NextBeforeID = &next
	}
	return resp, nil
}

// ---- Settings -----------------------------------------------------------

// SaveSettings is the owner's settings write: Validate plus the upper bounds,
// then UpdateSettings (which audits and makes the values live).
func (s *Service) SaveSettings(ctx context.Context, next domain.Settings) (domain.Settings, error) {
	if err := validateSettings(next); err != nil {
		return domain.Settings{}, err
	}
	return s.UpdateSettings(ctx, domain.OwnerActor, next)
}

// ---- Project mappings ---------------------------------------------------

func (s *Service) ListMappings(ctx context.Context) ([]domain.ChannelMapping, error) {
	return ownListMappings(ctx, s.store.DB)
}

func (s *Service) CreateMapping(ctx context.Context, req api.MappingRequest) (domain.ChannelMapping, error) {
	req, err := cleanMapping(req)
	if err != nil {
		return domain.ChannelMapping{}, err
	}
	var out domain.ChannelMapping
	err = s.store.Tx(ctx, func(tx *sql.Tx) error {
		now := s.clock.Now()
		res, err := tx.ExecContext(ctx,
			`INSERT INTO channel_mappings (guild_id, channel_id, channel_name, repo, created_at) VALUES (?, ?, ?, ?, ?)`,
			req.GuildID, req.ChannelID, req.ChannelName, req.Repo, store.Ms(now))
		if ownIsUnique(err) {
			return Conflict("channel %s is already mapped", req.ChannelID)
		}
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		if out, err = ownGetMapping(ctx, tx, id); err != nil {
			return err
		}
		return store.AppendAudit(ctx, tx, now, domain.OwnerActor, domain.AuditActionMappingChange,
			fmt.Sprintf("mapping:%d", id), fmt.Sprintf("create channel %s -> %s", req.ChannelID, req.Repo))
	})
	return out, err
}

func (s *Service) UpdateMapping(ctx context.Context, id int64, req api.MappingRequest) (domain.ChannelMapping, error) {
	req, err := cleanMapping(req)
	if err != nil {
		return domain.ChannelMapping{}, err
	}
	var out domain.ChannelMapping
	err = s.store.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`UPDATE channel_mappings SET guild_id = ?, channel_id = ?, channel_name = ?, repo = ? WHERE id = ?`,
			req.GuildID, req.ChannelID, req.ChannelName, req.Repo, id)
		if ownIsUnique(err) {
			return Conflict("channel %s is already mapped", req.ChannelID)
		}
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return NotFound("mapping %d does not exist", id)
		}
		if out, err = ownGetMapping(ctx, tx, id); err != nil {
			return err
		}
		return store.AppendAudit(ctx, tx, s.clock.Now(), domain.OwnerActor, domain.AuditActionMappingChange,
			fmt.Sprintf("mapping:%d", id), fmt.Sprintf("update channel %s -> %s", req.ChannelID, req.Repo))
	})
	return out, err
}

func (s *Service) DeleteMapping(ctx context.Context, id int64) error {
	return s.store.Tx(ctx, func(tx *sql.Tx) error {
		m, err := ownGetMapping(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM channel_mappings WHERE id = ?`, id); err != nil {
			return err
		}
		return store.AppendAudit(ctx, tx, s.clock.Now(), domain.OwnerActor, domain.AuditActionMappingChange,
			fmt.Sprintf("mapping:%d", id), fmt.Sprintf("delete channel %s -> %s", m.ChannelID, m.Repo))
	})
}

// ---- Categories (seeded by SeedCategories) ------------------------------
//
// SeedCategories only seeds an empty table, so deleting a seeded category
// sticks. The last category cannot be deleted, which keeps that true: an
// empty table would be re-seeded on the next boot and agents always need a
// category to submit under.

func (s *Service) ListCategories(ctx context.Context) ([]domain.Category, error) {
	return ownListCategories(ctx, s.store.DB)
}

func (s *Service) CreateCategory(ctx context.Context, req api.CategoryRequest) (domain.Category, error) {
	req, err := cleanCategory(req)
	if err != nil {
		return domain.Category{}, err
	}
	var out domain.Category
	err = s.store.Tx(ctx, func(tx *sql.Tx) error {
		if req.SortOrder == 0 {
			if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(sort_order), 0) + 1 FROM categories`).Scan(&req.SortOrder); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx,
			`INSERT INTO categories (name, description, playbook, sort_order) VALUES (?, ?, ?, ?)`,
			req.Name, req.Description, req.Playbook, req.SortOrder)
		if ownIsUnique(err) {
			return Conflict("category %q already exists", req.Name)
		}
		if err != nil {
			return err
		}
		out = domain.Category{Name: req.Name, Description: req.Description, Playbook: req.Playbook, SortOrder: req.SortOrder}
		return store.AppendAudit(ctx, tx, s.clock.Now(), domain.OwnerActor, domain.AuditActionCategoryChange,
			"category:"+req.Name, "create")
	})
	return out, err
}

// UpdateCategory edits the category called name (the name itself may change).
// A zero sort_order keeps the current one.
func (s *Service) UpdateCategory(ctx context.Context, name string, req api.CategoryRequest) (domain.Category, error) {
	req, err := cleanCategory(req)
	if err != nil {
		return domain.Category{}, err
	}
	var out domain.Category
	err = s.store.Tx(ctx, func(tx *sql.Tx) error {
		cur, err := ownGetCategory(ctx, tx, name)
		if err != nil {
			return err
		}
		if req.SortOrder == 0 {
			req.SortOrder = cur.SortOrder
		}
		_, err = tx.ExecContext(ctx,
			`UPDATE categories SET name = ?, description = ?, playbook = ?, sort_order = ? WHERE name = ?`,
			req.Name, req.Description, req.Playbook, req.SortOrder, name)
		if ownIsUnique(err) {
			return Conflict("category %q already exists", req.Name)
		}
		if err != nil {
			return err
		}
		out = domain.Category{Name: req.Name, Description: req.Description, Playbook: req.Playbook, SortOrder: req.SortOrder}
		detail := "update"
		if req.Name != name {
			detail = "rename from " + name
		}
		return store.AppendAudit(ctx, tx, s.clock.Now(), domain.OwnerActor, domain.AuditActionCategoryChange,
			"category:"+req.Name, detail)
	})
	return out, err
}

func (s *Service) DeleteCategory(ctx context.Context, name string) error {
	return s.store.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := ownGetCategory(ctx, tx, name); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM categories`).Scan(&n); err != nil {
			return err
		}
		if n <= 1 {
			return Conflict("the last category cannot be deleted")
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM categories WHERE name = ?`, name); err != nil {
			return err
		}
		return store.AppendAudit(ctx, tx, s.clock.Now(), domain.OwnerActor, domain.AuditActionCategoryChange,
			"category:"+name, "delete")
	})
}

// ---- Export / import ------------------------------------------------------

const exportVersion = 1

// ExportConfig returns settings, mappings and categories as one document.
// Secrets, sessions and API keys are never part of it.
func (s *Service) ExportConfig(ctx context.Context) (api.ExportDocument, error) {
	cfg, err := s.Settings(ctx)
	if err != nil {
		return api.ExportDocument{}, err
	}
	mappings, err := ownListMappings(ctx, s.store.DB)
	if err != nil {
		return api.ExportDocument{}, err
	}
	cats, err := ownListCategories(ctx, s.store.DB)
	if err != nil {
		return api.ExportDocument{}, err
	}
	doc := api.ExportDocument{
		Version:    exportVersion,
		Settings:   cfg,
		Mappings:   make([]api.MappingRequest, 0, len(mappings)),
		Categories: make([]api.CategoryRequest, 0, len(cats)),
	}
	for _, m := range mappings {
		doc.Mappings = append(doc.Mappings, api.MappingRequest{
			GuildID: m.GuildID, ChannelID: m.ChannelID, ChannelName: m.ChannelName, Repo: m.Repo})
	}
	for _, c := range cats {
		doc.Categories = append(doc.Categories, api.CategoryRequest{
			Name: c.Name, Description: c.Description, Playbook: c.Playbook, SortOrder: c.SortOrder})
	}
	return doc, nil
}

// ImportConfig replaces settings, mappings and categories atomically. The
// whole document is validated first; nothing changes when any part is bad.
func (s *Service) ImportConfig(ctx context.Context, doc api.ExportDocument) (api.ImportResponse, error) {
	if doc.Version != exportVersion {
		return api.ImportResponse{}, Invalid("unsupported export version %d", doc.Version)
	}
	if err := validateSettings(doc.Settings); err != nil {
		return api.ImportResponse{}, err
	}
	channels := map[string]bool{}
	mappings := make([]api.MappingRequest, len(doc.Mappings))
	for i, m := range doc.Mappings {
		clean, err := cleanMapping(m)
		if err != nil {
			return api.ImportResponse{}, Invalid("mapping %d: %s", i+1, PublicMessage(err))
		}
		if channels[clean.ChannelID] {
			return api.ImportResponse{}, Invalid("channel %s is mapped twice", clean.ChannelID)
		}
		channels[clean.ChannelID] = true
		mappings[i] = clean
	}
	if len(doc.Categories) == 0 {
		return api.ImportResponse{}, Invalid("at least one category is required")
	}
	names := map[string]bool{}
	cats := make([]api.CategoryRequest, len(doc.Categories))
	for i, c := range doc.Categories {
		clean, err := cleanCategory(c)
		if err != nil {
			return api.ImportResponse{}, Invalid("category %d: %s", i+1, PublicMessage(err))
		}
		if names[clean.Name] {
			return api.ImportResponse{}, Invalid("category %q appears twice", clean.Name)
		}
		names[clean.Name] = true
		cats[i] = clean
	}

	err := s.store.Tx(ctx, func(tx *sql.Tx) error {
		now := s.clock.Now()
		if err := store.PutSettings(ctx, tx, doc.Settings); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM channel_mappings`); err != nil {
			return err
		}
		for _, m := range mappings {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO channel_mappings (guild_id, channel_id, channel_name, repo, created_at) VALUES (?, ?, ?, ?, ?)`,
				m.GuildID, m.ChannelID, m.ChannelName, m.Repo, store.Ms(now)); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM categories`); err != nil {
			return err
		}
		for i, c := range cats {
			order := c.SortOrder
			if order == 0 {
				order = i + 1
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO categories (name, description, playbook, sort_order) VALUES (?, ?, ?, ?)`,
				c.Name, c.Description, c.Playbook, order); err != nil {
				return err
			}
		}
		return store.AppendAudit(ctx, tx, now, domain.OwnerActor, domain.AuditActionImport, "config",
			fmt.Sprintf("%d mappings, %d categories", len(mappings), len(cats)))
	})
	if err != nil {
		return api.ImportResponse{}, err
	}
	imported := doc.Settings
	s.settings.Store(&imported)
	return api.ImportResponse{Mappings: len(mappings), Categories: len(cats)}, nil
}

// ---- API keys -------------------------------------------------------------

func keyView(k domain.APIKey, ips []string) api.KeyView {
	if ips == nil {
		ips = []string{}
	}
	scopes := k.Scopes
	if scopes == nil {
		scopes = []domain.Scope{}
	}
	return api.KeyView{
		ID: k.ID, Name: k.Name, Prefix: k.Prefix, Scopes: scopes, ExpiresAt: k.ExpiresAt,
		RevokedAt: k.RevokedAt, LastUsedAt: k.LastUsedAt, LastUsedIP: k.LastUsedIP,
		KnownIPs: ips, CreatedAt: k.CreatedAt,
	}
}

// CreateAPIKey generates a key (domain.NewAPIKeyPlaintext), stores only its
// hash and display prefix, and returns the plaintext exactly once.
func (s *Service) CreateAPIKey(ctx context.Context, req api.CreateKeyRequest) (api.CreateKeyResponse, error) {
	name := strings.TrimSpace(req.Name)
	switch {
	case name == "":
		return api.CreateKeyResponse{}, Invalid("key name is required")
	case len(name) > 80:
		return api.CreateKeyResponse{}, Invalid("key name is longer than 80 characters")
	case len(req.Scopes) == 0:
		return api.CreateKeyResponse{}, Invalid("at least one scope is required")
	case req.ExpiresInDays < 0 || req.ExpiresInDays > maxKeyDays:
		return api.CreateKeyResponse{}, Invalid("expires_in_days must be between 0 and %d", maxKeyDays)
	}
	var scopes []domain.Scope
	seen := map[domain.Scope]bool{}
	for _, sc := range req.Scopes {
		if !sc.Valid() {
			return api.CreateKeyResponse{}, Invalid("unknown scope %q", sc)
		}
		if !seen[sc] {
			seen[sc] = true
			scopes = append(scopes, sc)
		}
	}
	plain, err := domain.NewAPIKeyPlaintext()
	if err != nil {
		return api.CreateKeyResponse{}, err
	}
	now := s.clock.Now()
	expires := domain.DefaultKeyExpiry(now)
	if req.ExpiresInDays > 0 {
		expires = now.AddDate(0, 0, req.ExpiresInDays)
	}
	var key domain.APIKey
	err = s.store.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO api_keys (name, key_hash, prefix, scopes, expires_at, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			name, domain.HashAPIKey(plain), domain.DisplayPrefix(plain), ownJoinScopes(scopes), store.Ms(expires), store.Ms(now))
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		if key, err = ownScanKey(tx.QueryRowContext(ctx, `SELECT `+ownKeyCols+` FROM api_keys WHERE id = ?`, id)); err != nil {
			return err
		}
		return store.AppendAudit(ctx, tx, now, domain.OwnerActor, domain.AuditActionKeyCreate,
			fmt.Sprintf("key:%d", id), fmt.Sprintf("%s (%s) scopes %s", name, key.Prefix, ownJoinScopes(scopes)))
	})
	if err != nil {
		return api.CreateKeyResponse{}, err
	}
	return api.CreateKeyResponse{Key: plain, Info: keyView(key, nil)}, nil
}

func (s *Service) ListAPIKeys(ctx context.Context) ([]api.KeyView, error) {
	rows, err := s.store.DB.QueryContext(ctx, `SELECT `+ownKeyCols+` FROM api_keys ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []domain.APIKey
	for rows.Next() {
		k, err := ownScanKey(rows)
		if err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ips, err := ownKnownIPs(ctx, s.store.DB)
	if err != nil {
		return nil, err
	}
	out := make([]api.KeyView, len(keys))
	for i, k := range keys {
		out[i] = keyView(k, ips[k.ID])
	}
	return out, nil
}

// RevokeAPIKey revokes a key. Revoking a revoked key succeeds without a new
// audit entry.
func (s *Service) RevokeAPIKey(ctx context.Context, id int64) error {
	return s.store.Tx(ctx, func(tx *sql.Tx) error {
		k, err := ownScanKey(tx.QueryRowContext(ctx, `SELECT `+ownKeyCols+` FROM api_keys WHERE id = ?`, id))
		if errors.Is(err, sql.ErrNoRows) {
			return NotFound("key %d does not exist", id)
		}
		if err != nil {
			return err
		}
		if k.RevokedAt != nil {
			return nil
		}
		now := s.clock.Now()
		if _, err := tx.ExecContext(ctx, `UPDATE api_keys SET revoked_at = ? WHERE id = ?`, store.Ms(now), id); err != nil {
			return err
		}
		return store.AppendAudit(ctx, tx, now, domain.OwnerActor, domain.AuditActionKeyRevoke,
			fmt.Sprintf("key:%d", id), fmt.Sprintf("%s (%s)", k.Name, k.Prefix))
	})
}

// AuthenticateAPIKey verifies a Bearer key for the MCP endpoint. It enforces
// the failed-attempt limit (10 per minute per ip, then ErrRateLimited until
// the minute ends), rejects unknown, revoked and expired keys with
// ErrUnauthorized, records last use and ip, and DMs the owner (NotifyOwner)
// the first time a key is used from a new ip. The returned key carries the
// scopes the MCP layer checks.
func (s *Service) AuthenticateAPIKey(ctx context.Context, plaintext, ip string) (domain.APIKey, error) {
	now := s.clock.Now()
	if s.owner.blocked(ip, now) {
		return domain.APIKey{}, ErrRateLimited
	}
	key, err := ownScanKey(s.store.DB.QueryRowContext(ctx,
		`SELECT `+ownKeyCols+` FROM api_keys WHERE key_hash = ?`, domain.HashAPIKey(plaintext)))
	if errors.Is(err, sql.ErrNoRows) {
		s.owner.fail(ip, now)
		return domain.APIKey{}, ErrUnauthorized
	}
	if err != nil {
		return domain.APIKey{}, err
	}
	if !key.Active(now) {
		s.owner.fail(ip, now)
		return domain.APIKey{}, ErrUnauthorized
	}

	newIP := false
	err = s.store.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE api_keys SET last_used_at = ?, last_used_ip = ? WHERE id = ?`,
			store.Ms(now), ip, key.ID); err != nil {
			return err
		}
		if ip == "" {
			return nil
		}
		var earlier int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM api_key_ips WHERE api_key_id = ?`, key.ID).Scan(&earlier); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx,
			`UPDATE api_key_ips SET last_seen_at = ? WHERE api_key_id = ? AND ip = ?`, store.Ms(now), key.ID, ip)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			return nil
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO api_key_ips (api_key_id, ip, first_seen_at, last_seen_at) VALUES (?, ?, ?, ?)`,
			key.ID, ip, store.Ms(now), store.Ms(now)); err != nil {
			return err
		}
		if earlier == 0 {
			return nil // the first IP ever is not suspicious
		}
		newIP = true
		return store.AppendAudit(ctx, tx, now, domain.AgentActor(key.Name), domain.AuditActionKeyNewIP,
			fmt.Sprintf("key:%d", key.ID), "first use from "+ip)
	})
	if err != nil {
		return domain.APIKey{}, err
	}
	key.LastUsedAt, key.LastUsedIP = &now, ip
	if newIP {
		_ = s.NotifyOwner(ctx, fmt.Sprintf("API key %q (%s) was used from a new IP address: %s", key.Name, key.Prefix, ip))
	}
	return key, nil
}
