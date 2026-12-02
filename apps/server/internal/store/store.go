// Package store owns the SQLite database: opening, pragmas, embedded
// migrations and the transaction helper. Feature queries live next to the
// feature as store_<area>.go files in the package that owns the feature's
// Core methods, using Store.DB and Store.Tx.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite" // pure-Go driver, registers "sqlite"
)

// FileName is the database file inside DATA_DIR.
const FileName = "relay.db"

// DBTX is satisfied by both *sql.DB and *sql.Tx so query helpers run in or
// out of a transaction.
type DBTX interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type Store struct {
	DB      *sql.DB
	DataDir string
}

// Open creates DATA_DIR if needed, opens relay.db with WAL and foreign keys,
// and applies every embedded migration that has not run yet.
func Open(ctx context.Context, dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	// _txlock=immediate makes every write transaction take the write lock up
	// front, so concurrent writers queue on busy_timeout instead of failing
	// on lock upgrade.
	dsn := "file:" + filepath.Join(dataDir, FileName) +
		"?_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)" +
		"&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	s := &Store{DB: db, DataDir: dataDir}
	if err := s.Migrate(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

func (s *Store) Close() error { return s.DB.Close() }

// Tx runs fn in a write transaction, committing on nil and rolling back on error.
func (s *Store) Tx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Ms converts a time to the unix-millisecond form stored in *_at columns.
func Ms(t time.Time) int64 { return t.UnixMilli() }

// MsPtr is Ms for an optional time; nil stores NULL.
func MsPtr(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UnixMilli()
}

// FromMs converts a stored millisecond value back to UTC time.
func FromMs(ms int64) time.Time { return time.UnixMilli(ms).UTC() }

// FromMsNull converts a nullable column to an optional time.
func FromMsNull(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := FromMs(v.Int64)
	return &t
}
