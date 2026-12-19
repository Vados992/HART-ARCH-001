package store

import (
	"context"
	"embed"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrations embed.FS

func Open(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	cfg.MaxConns = 15
	cfg.MinConns = 1
	cfg.MaxConnLifetime = 30 * time.Minute
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	ping, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(ping); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

// Migrate serializes concurrent startups and records each version in the same
// transaction as its DDL. Embedded scripts have one outer BEGIN/COMMIT pair.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	db, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer db.Rollback(context.Background())
	if _, err = db.Exec(ctx, `SELECT pg_advisory_xact_lock(284731, 1)`); err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `CREATE TABLE IF NOT EXISTS public.hart_schema_migrations (
  version text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now()
 )`); err != nil {
		return fmt.Errorf("create migration ledger: %w", err)
	}
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		var applied bool
		if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public.hart_schema_migrations WHERE version=$1)`, e.Name()).Scan(&applied); err != nil {
			return err
		}
		if applied {
			continue
		}
		b, err := migrations.ReadFile("migrations/" + e.Name())
		if err != nil {
			return err
		}
		script := strings.TrimSpace(string(b))
		if e.Name() != "001_init.sql" {
			if !strings.HasPrefix(script, "BEGIN;") || !strings.HasSuffix(script, "COMMIT;") {
				return fmt.Errorf("unexpected migration wrapper: %s", e.Name())
			}
			script = strings.TrimSuffix(strings.TrimPrefix(script, "BEGIN;"), "COMMIT;")
		}
		if _, err = db.Exec(ctx, script); err != nil {
			return fmt.Errorf("migration %s: %w", e.Name(), err)
		}
		if _, err = db.Exec(ctx, `INSERT INTO public.hart_schema_migrations(version) VALUES($1)`, e.Name()); err != nil {
			return fmt.Errorf("record migration %s: %w", e.Name(), err)
		}
	}
	return db.Commit(ctx)
}
