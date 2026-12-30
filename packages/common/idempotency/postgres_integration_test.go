package idempotency_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"rcagentx/packages/common/dbtest"
	"rcagentx/packages/common/idempotency"
)

const table = "public.idempotency_keys"

// Fingerprints are SHA-256 in hex, and the table insists on that length.
var (
	fpA = strings.Repeat("a", 64)
	fpB = strings.Repeat("b", 64)
)

func TestIntegrationPostgresStoreKeepsAndReplaysAnAnswer(t *testing.T) {
	pool := dbtest.Open(t)
	store := idempotency.NewPostgres(pool, table)
	ctx := context.Background()
	scope := dbtest.Scope(t)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `delete from `+table+` where scope = $1`, scope) })

	if rec, err := store.Begin(ctx, scope, "key-00000001", fpA); rec != nil || err != nil {
		t.Fatalf("first Begin: %v, %v; want to own the key", rec, err)
	}
	if _, err := store.Begin(ctx, scope, "key-00000001", fpA); !errors.Is(err, idempotency.ErrInProgress) {
		t.Fatalf("Begin while the first runs: %v, want in progress", err)
	}
	want := idempotency.Record{Status: 201, ContentType: "application/json", Body: []byte(`{"ok":true}`)}
	if err := store.Finish(ctx, scope, "key-00000001", want); err != nil {
		t.Fatal(err)
	}
	got, err := store.Begin(ctx, scope, "key-00000001", fpA)
	if err != nil || got == nil || got.Status != 201 || string(got.Body) != string(want.Body) || got.ContentType != want.ContentType {
		t.Fatalf("replay: %+v, %v", got, err)
	}
	if _, err := store.Begin(ctx, scope, "key-00000001", fpB); !errors.Is(err, idempotency.ErrMismatch) {
		t.Fatalf("same key, different request: %v, want mismatch", err)
	}
	// Another caller's identical key is a different key.
	other := dbtest.Scope(t)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `delete from `+table+` where scope = $1`, other) })
	if rec, err := store.Begin(ctx, other, "key-00000001", fpA); rec != nil || err != nil {
		t.Fatalf("another caller: %v, %v", rec, err)
	}
}

func TestIntegrationAbandonFreesAnUnfinishedKeyButNeverAFinishedOne(t *testing.T) {
	pool := dbtest.Open(t)
	store := idempotency.NewPostgres(pool, table)
	ctx := context.Background()
	scope := dbtest.Scope(t)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `delete from `+table+` where scope = $1`, scope) })

	_, _ = store.Begin(ctx, scope, "key-00000002", fpA)
	if err := store.Abandon(ctx, scope, "key-00000002"); err != nil {
		t.Fatal(err)
	}
	if rec, err := store.Begin(ctx, scope, "key-00000002", fpA); rec != nil || err != nil {
		t.Fatalf("after Abandon the key must be free: %v, %v", rec, err)
	}
	_ = store.Finish(ctx, scope, "key-00000002", idempotency.Record{Status: 204})
	_ = store.Abandon(ctx, scope, "key-00000002")
	if rec, err := store.Begin(ctx, scope, "key-00000002", fpA); err != nil || rec == nil || rec.Status != 204 {
		t.Fatalf("Abandon removed a finished answer: %v, %v", rec, err)
	}
}

func TestIntegrationAStaleUnfinishedKeyCanBeTakenOver(t *testing.T) {
	pool := dbtest.Open(t)
	store := idempotency.NewPostgres(pool, table)
	ctx := context.Background()
	scope := dbtest.Scope(t)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `delete from `+table+` where scope = $1`, scope) })

	_, _ = store.Begin(ctx, scope, "key-00000003", fpA)
	// As if the server that took the key stopped ten minutes ago.
	if _, err := pool.Exec(ctx, `update `+table+` set created_at = now() - interval '10 minutes' where scope = $1`, scope); err != nil {
		t.Fatal(err)
	}
	if rec, err := store.Begin(ctx, scope, "key-00000003", fpA); rec != nil || err != nil {
		t.Fatalf("a stale key must be taken over: %v, %v", rec, err)
	}
}

func TestIntegrationOnlyOneOfManySimultaneousRequestsOwnsTheKey(t *testing.T) {
	pool := dbtest.Open(t)
	store := idempotency.NewPostgres(pool, table)
	scope := dbtest.Scope(t)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `delete from `+table+` where scope = $1`, scope) })

	var owners, waiting atomic.Int32
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec, err := store.Begin(context.Background(), scope, "key-00000004", fpA)
			switch {
			case rec == nil && err == nil:
				owners.Add(1)
			case errors.Is(err, idempotency.ErrInProgress):
				waiting.Add(1)
			default:
				t.Errorf("unexpected: %v, %v", rec, err)
			}
		}()
	}
	wg.Wait()
	if owners.Load() != 1 || waiting.Load() != 11 {
		t.Fatalf("owners=%d waiting=%d, want 1 and 11", owners.Load(), waiting.Load())
	}
}
