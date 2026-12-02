package core

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/store"
)

func ownIsUnique(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

type ownScanner interface{ Scan(dest ...any) error }

// ---- sessions ---------------------------------------------------------

type ownSessionRow struct {
	sess     domain.Session
	lastSeen time.Time
}

func ownGetSession(ctx context.Context, q store.DBTX, idHash string) (ownSessionRow, error) {
	var csrf string
	var created, seen, expires int64
	err := q.QueryRowContext(ctx,
		`SELECT csrf_token, created_at, last_seen_at, expires_at FROM sessions WHERE id_hash = ?`, idHash).
		Scan(&csrf, &created, &seen, &expires)
	if err != nil {
		return ownSessionRow{}, err
	}
	return ownSessionRow{
		sess:     domain.Session{CSRFToken: csrf, CreatedAt: store.FromMs(created), ExpiresAt: store.FromMs(expires)},
		lastSeen: store.FromMs(seen),
	}, nil
}

func ownSlideSession(ctx context.Context, q store.DBTX, idHash string, now, expires time.Time) error {
	_, err := q.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ?, expires_at = ? WHERE id_hash = ?`,
		store.Ms(now), store.Ms(expires), idHash)
	return err
}

// ---- audit ------------------------------------------------------------

func ownListAudit(ctx context.Context, q store.DBTX, beforeID int64, limit int) ([]domain.AuditEntry, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT id, at, actor, action, target, detail FROM audit_log
		 WHERE (? = 0 OR id < ?) ORDER BY id DESC LIMIT ?`, beforeID, beforeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.AuditEntry{}
	for rows.Next() {
		var e domain.AuditEntry
		var at int64
		var action string
		if err := rows.Scan(&e.ID, &at, &e.Actor, &action, &e.Target, &e.Detail); err != nil {
			return nil, err
		}
		e.At, e.Action = store.FromMs(at), domain.AuditAction(action)
		out = append(out, e)
	}
	return out, rows.Err()
}

// ---- mappings ---------------------------------------------------------

const ownMappingCols = `id, guild_id, channel_id, channel_name, repo, created_at`

func ownScanMapping(sc ownScanner) (domain.ChannelMapping, error) {
	var m domain.ChannelMapping
	var created int64
	err := sc.Scan(&m.ID, &m.GuildID, &m.ChannelID, &m.ChannelName, &m.Repo, &created)
	m.CreatedAt = store.FromMs(created)
	return m, err
}

func ownListMappings(ctx context.Context, q store.DBTX) ([]domain.ChannelMapping, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+ownMappingCols+` FROM channel_mappings ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.ChannelMapping{}
	for rows.Next() {
		m, err := ownScanMapping(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func ownGetMapping(ctx context.Context, q store.DBTX, id int64) (domain.ChannelMapping, error) {
	m, err := ownScanMapping(q.QueryRowContext(ctx, `SELECT `+ownMappingCols+` FROM channel_mappings WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return m, NotFound("mapping %d does not exist", id)
	}
	return m, err
}

// ---- categories -------------------------------------------------------

func ownListCategories(ctx context.Context, q store.DBTX) ([]domain.Category, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT name, description, playbook, sort_order FROM categories ORDER BY sort_order, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Category{}
	for rows.Next() {
		var c domain.Category
		if err := rows.Scan(&c.Name, &c.Description, &c.Playbook, &c.SortOrder); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func ownGetCategory(ctx context.Context, q store.DBTX, name string) (domain.Category, error) {
	var c domain.Category
	err := q.QueryRowContext(ctx,
		`SELECT name, description, playbook, sort_order FROM categories WHERE name = ?`, name).
		Scan(&c.Name, &c.Description, &c.Playbook, &c.SortOrder)
	if errors.Is(err, sql.ErrNoRows) {
		return c, NotFound("category %q does not exist", name)
	}
	return c, err
}

// ---- API keys ---------------------------------------------------------

const ownKeyCols = `id, name, prefix, scopes, expires_at, revoked_at, last_used_at, last_used_ip, created_at`

func ownScanKey(sc ownScanner) (domain.APIKey, error) {
	var k domain.APIKey
	var scopes string
	var expires, created int64
	var revoked, lastUsed sql.NullInt64
	if err := sc.Scan(&k.ID, &k.Name, &k.Prefix, &scopes, &expires, &revoked, &lastUsed, &k.LastUsedIP, &created); err != nil {
		return k, err
	}
	k.ExpiresAt, k.CreatedAt = store.FromMs(expires), store.FromMs(created)
	k.RevokedAt, k.LastUsedAt = store.FromMsNull(revoked), store.FromMsNull(lastUsed)
	for _, part := range strings.Split(scopes, ",") {
		if sc := domain.Scope(part); sc.Valid() {
			k.Scopes = append(k.Scopes, sc)
		}
	}
	return k, nil
}

func ownJoinScopes(scopes []domain.Scope) string {
	parts := make([]string, len(scopes))
	for i, s := range scopes {
		parts[i] = string(s)
	}
	return strings.Join(parts, ",")
}

// ownKnownIPs returns every IP each key has used, keyed by key id.
func ownKnownIPs(ctx context.Context, q store.DBTX) (map[int64][]string, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT api_key_id, ip FROM api_key_ips ORDER BY first_seen_at, ip`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]string{}
	for rows.Next() {
		var id int64
		var ip string
		if err := rows.Scan(&id, &ip); err != nil {
			return nil, err
		}
		out[id] = append(out[id], ip)
	}
	return out, rows.Err()
}
