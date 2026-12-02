package store

import (
	"context"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
)

// GetSettings reads the single settings row (seeded by migration 0001).
func GetSettings(ctx context.Context, q DBTX) (domain.Settings, error) {
	var s domain.Settings
	var paused int
	err := q.QueryRowContext(ctx, `SELECT debounce_seconds, typing_extension_seconds,
		debounce_hard_cap_seconds, follow_up_window_seconds, lease_seconds, timeline_size,
		retention_days, paused FROM settings WHERE id = 1`).Scan(
		&s.DebounceSeconds, &s.TypingExtensionSeconds, &s.DebounceHardCapSeconds,
		&s.FollowUpWindowSeconds, &s.LeaseSeconds, &s.TimelineSize, &s.RetentionDays, &paused)
	s.Paused = paused != 0
	return s, err
}

// PutSettings overwrites the settings row.
func PutSettings(ctx context.Context, q DBTX, s domain.Settings) error {
	paused := 0
	if s.Paused {
		paused = 1
	}
	_, err := q.ExecContext(ctx, `UPDATE settings SET debounce_seconds = ?, typing_extension_seconds = ?,
		debounce_hard_cap_seconds = ?, follow_up_window_seconds = ?, lease_seconds = ?,
		timeline_size = ?, retention_days = ?, paused = ? WHERE id = 1`,
		s.DebounceSeconds, s.TypingExtensionSeconds, s.DebounceHardCapSeconds,
		s.FollowUpWindowSeconds, s.LeaseSeconds, s.TimelineSize, s.RetentionDays, paused)
	return err
}
