// Package store persists King management data in a dedicated PostgreSQL database.
package store

import (
	"context"
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"io/fs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ db *pgxpool.Pool }

func Open(ctx context.Context, dsn string) (*Store, error) {
	if dsn == "" {
		return nil, errors.New("missing King database DSN")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &Store{db}, nil
}
func (s *Store) Close() { s.db.Close() }

//go:embed migrations/*.sql
var migrations embed.FS

func (s *Store) Migrate(ctx context.Context) error { return s.migrate(ctx, migrations) }

func (s *Store) migrate(ctx context.Context, files fs.FS) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(17001,1);
 CREATE TABLE IF NOT EXISTS king_migration(name text PRIMARY KEY, checksum bytea NOT NULL)`); err != nil {
			return err
		}
		names, err := fs.Glob(files, "migrations/*.sql")
		if err != nil {
			return err
		}
		for _, name := range names {
			sql, err := fs.ReadFile(files, name)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(sql)
			var matches bool
			err = tx.QueryRow(ctx, "SELECT checksum=$2 FROM king_migration WHERE name=$1", name, sum[:]).Scan(&matches)
			switch {
			case errors.Is(err, pgx.ErrNoRows):
				if _, err = tx.Exec(ctx, string(sql)); err != nil {
					return fmt.Errorf("%s: %w", name, err)
				}
				if _, err = tx.Exec(ctx, "INSERT INTO king_migration VALUES($1,$2)", name, sum[:]); err != nil {
					return err
				}
			case err != nil:
				return err
			case !matches:
				return fmt.Errorf("migration changed: %s", name)
			}
		}
		return nil
	})
}

// Serialize policy imports against session creation and authorization-sensitive writes.
func (s *Store) withPolicy(ctx context.Context, exclusive bool, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		lock := "SELECT pg_advisory_xact_lock_shared(17001,2)"
		if exclusive {
			lock = "SELECT pg_advisory_xact_lock(17001,2)"
		}
		if _, err := tx.Exec(ctx, lock); err != nil {
			return err
		}
		return fn(tx)
	})
}

func (s *Store) Ready(ctx context.Context) error {
	_, err := s.db.Exec(ctx, "SELECT 1 FROM active_grant LIMIT 0")
	return err
}
