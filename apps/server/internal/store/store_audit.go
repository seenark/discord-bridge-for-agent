package store

import (
	"context"
	"time"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
)

// AppendAudit inserts one audit_log row. Pass a *sql.Tx to make the entry
// atomic with the change it records.
func AppendAudit(ctx context.Context, q DBTX, at time.Time, actor domain.Actor, action domain.AuditAction, target, detail string) error {
	_, err := q.ExecContext(ctx,
		`INSERT INTO audit_log (at, actor, action, target, detail) VALUES (?, ?, ?, ?, ?)`,
		Ms(at), actor.String(), action, target, detail)
	return err
}
