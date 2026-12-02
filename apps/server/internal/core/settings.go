package core

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/store"
)

// Settings returns the runtime settings. Reads are served from memory; the
// cache is replaced on every write, so changes apply immediately.
func (s *Service) Settings(ctx context.Context) (domain.Settings, error) {
	if cached := s.settings.Load(); cached != nil {
		return *cached, nil
	}
	loaded, err := store.GetSettings(ctx, s.store.DB)
	if err != nil {
		return domain.Settings{}, fmt.Errorf("load settings: %w", err)
	}
	s.settings.Store(&loaded)
	return loaded, nil
}

// UpdateSettings validates, stores and audits new settings, then makes them
// live. It returns the stored settings.
func (s *Service) UpdateSettings(ctx context.Context, actor domain.Actor, next domain.Settings) (domain.Settings, error) {
	if problem := next.Validate(); problem != "" {
		return domain.Settings{}, Invalid("%s", problem)
	}
	err := s.store.Tx(ctx, func(tx_ *sql.Tx) error {
		if err := store.PutSettings(ctx, tx_, next); err != nil {
			return err
		}
		return store.AppendAudit(ctx, tx_, s.clock.Now(), actor, domain.AuditActionSettingsUpdate, "settings", "")
	})
	if err != nil {
		return domain.Settings{}, err
	}
	s.settings.Store(&next)
	return next, nil
}

// SetPaused flips only the paused flag (web app switch and Discord /pause).
func (s *Service) SetPaused(ctx context.Context, actor domain.Actor, paused bool) (domain.Settings, error) {
	cur, err := s.Settings(ctx)
	if err != nil {
		return domain.Settings{}, err
	}
	cur.Paused = paused
	return s.UpdateSettings(ctx, actor, cur)
}
