package core

import (
	"context"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/store"
)

// Audit appends an entry to the audit log. Code that changes state inside a
// transaction should call store.AppendAudit with its tx instead, so the entry
// commits atomically with the change.
func (s *Service) Audit(ctx context.Context, actor domain.Actor, action domain.AuditAction, target, detail string) error {
	return store.AppendAudit(ctx, s.store.DB, s.clock.Now(), actor, action, target, detail)
}
