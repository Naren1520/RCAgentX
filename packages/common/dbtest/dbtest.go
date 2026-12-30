// Package dbtest opens a real Postgres for integration tests.
//
// These tests run only when TEST_DATABASE_URL names a database that already
// has the migrations applied (CI does this; see docs for running them here).
// Never point it at a database with real data: tests add and remove rows.
package dbtest

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Open connects to the test database, or skips the test when none is set.
func Open(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping a test that needs Postgres")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal("dbtest: TEST_DATABASE_URL is not a valid connection string")
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Fatalf("dbtest: cannot reach the test database: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// NewUser adds an account and removes it, with everything it owns, when the
// test ends. It returns the account's id.
func NewUser(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	id := uuid.NewString()
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `insert into auth.users (id, email) values ($1::uuid, $2)`, id, "it-"+id+"@example.test"); err != nil {
		t.Fatalf("dbtest: add a user: %v", err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `delete from auth.users where id = $1::uuid`, id); err != nil {
			t.Errorf("dbtest: remove the test user: %v", err)
		}
	})
	return id
}

// Scope returns a value unique to this test, for rows that belong to no user.
func Scope(t *testing.T) string {
	t.Helper()
	return "it-" + uuid.NewString()
}
