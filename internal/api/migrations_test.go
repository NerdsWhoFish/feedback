package api

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/NerdsWhoFish/feedback/internal/store"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMigrationWaitsForAnotherStartup(t *testing.T) {
	f := testFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	holder, err := f.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(context.Background()) }()
	// A new binary must use the same lock as replicas still running the previous version.
	if _, err := holder.Exec(ctx, `SELECT pg_advisory_xact_lock(7342083991)`); err != nil {
		t.Fatal(err)
	}

	waiterConfig := f.db.Config()
	waiterConfig.ConnConfig.RuntimeParams["lock_timeout"] = "250ms"
	waiter, err := pgxpool.NewWithConfig(ctx, waiterConfig)
	if err != nil {
		t.Fatal(err)
	}
	defer waiter.Close()

	err = store.Migrate(ctx, waiter)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "55P03" {
		t.Fatalf("migration with the startup lock held returned %v, want PostgreSQL lock timeout (55P03)", err)
	}

	if err := holder.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx, f.db); err != nil {
		t.Fatalf("migration after the startup lock was released: %v", err)
	}
}
