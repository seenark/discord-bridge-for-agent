package core

import (
	"context"
	"database/sql"

	"github.com/seenark/discord-bridge-for-agent/apps/server/internal/domain"
)

// SeedCategories inserts the default categories on first boot. It does
// nothing once any category exists, so owner edits and deletions stick.
func (s *Service) SeedCategories(ctx context.Context) error {
	return s.store.Tx(ctx, func(tx_ *sql.Tx) error {
		var n int
		if err := tx_.QueryRowContext(ctx, `SELECT COUNT(*) FROM categories`).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return nil
		}
		for _, c := range domain.DefaultCategories() {
			if _, err := tx_.ExecContext(ctx,
				`INSERT INTO categories (name, description, playbook, sort_order) VALUES (?, ?, ?, ?)`,
				c.Name, c.Description, c.Playbook, c.SortOrder); err != nil {
				return err
			}
		}
		return nil
	})
}
