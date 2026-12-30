package jobs_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"rcagentx/packages/common/dbtest"
	"rcagentx/packages/common/jobs"
)

const table = "public.jobs"

// kindFor gives each test its own kind of job, so tests cannot take each
// other's work.
func kindFor(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	kind := dbtest.Scope(t)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `delete from `+table+` where kind = $1`, kind) })
	return kind
}

func status(t *testing.T, pool *pgxpool.Pool, id string) (status, lastError string, attempts int) {
	t.Helper()
	if err := pool.QueryRow(context.Background(),
		`select status, last_error, attempts from `+table+` where id = $1::uuid`, id).Scan(&status, &lastError, &attempts); err != nil {
		t.Fatal(err)
	}
	return
}

func TestIntegrationEnqueueClaimComplete(t *testing.T) {
	pool := dbtest.Open(t)
	q := jobs.NewQueue(pool, table)
	ctx := context.Background()
	kind := kindFor(t, pool)

	if err := q.Enqueue(ctx, nil, kind, map[string]string{"payment": "pay_1"}, jobs.EnqueueOptions{}); err != nil {
		t.Fatal(err)
	}
	claimed, err := q.Claim(ctx, []string{kind}, 10)
	if err != nil || len(claimed) != 1 {
		t.Fatalf("claimed %d, %v", len(claimed), err)
	}
	job := claimed[0]
	if job.Attempts != 1 || job.Max != 8 || string(job.Payload) != `{"payment": "pay_1"}` {
		t.Fatalf("job = %+v payload=%s", job, job.Payload)
	}
	if again, _ := q.Claim(ctx, []string{kind}, 10); len(again) != 0 {
		t.Fatalf("a running job was handed out twice")
	}
	if err := q.Complete(ctx, job.ID); err != nil {
		t.Fatal(err)
	}
	if st, _, _ := status(t, pool, job.ID); st != "done" {
		t.Fatalf("status %q", st)
	}
}

func TestIntegrationDedupeKeyAddsTheSameWorkOnce(t *testing.T) {
	pool := dbtest.Open(t)
	q := jobs.NewQueue(pool, table)
	ctx := context.Background()
	kind := kindFor(t, pool)
	for range 3 {
		if err := q.Enqueue(ctx, nil, kind, nil, jobs.EnqueueOptions{DedupeKey: "pay_42"}); err != nil {
			t.Fatal(err)
		}
	}
	// Without a key every call is its own job.
	_ = q.Enqueue(ctx, nil, kind, nil, jobs.EnqueueOptions{})
	_ = q.Enqueue(ctx, nil, kind, nil, jobs.EnqueueOptions{})
	var n int
	_ = pool.QueryRow(ctx, `select count(*) from `+table+` where kind = $1`, kind).Scan(&n)
	if n != 3 {
		t.Fatalf("%d jobs, want 3 (one deduplicated, two without a key)", n)
	}
}

func TestIntegrationAJobAddedInARolledBackTransactionNeverExists(t *testing.T) {
	pool := dbtest.Open(t)
	q := jobs.NewQueue(pool, table)
	ctx := context.Background()
	kind := kindFor(t, pool)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.Enqueue(ctx, tx, kind, nil, jobs.EnqueueOptions{}); err != nil {
		t.Fatal(err)
	}
	_ = tx.Rollback(ctx)
	if claimed, _ := q.Claim(ctx, []string{kind}, 10); len(claimed) != 0 {
		t.Fatal("the job outlived the transaction that added it")
	}
}

func TestIntegrationRetryWaitsAndBuryStops(t *testing.T) {
	pool := dbtest.Open(t)
	q := jobs.NewQueue(pool, table)
	ctx := context.Background()
	kind := kindFor(t, pool)
	_ = q.Enqueue(ctx, nil, kind, nil, jobs.EnqueueOptions{MaxAttempts: 2})

	first, _ := q.Claim(ctx, []string{kind}, 1)
	if err := q.Retry(ctx, first[0].ID, time.Now().Add(time.Hour), "provider down"); err != nil {
		t.Fatal(err)
	}
	if early, _ := q.Claim(ctx, []string{kind}, 1); len(early) != 0 {
		t.Fatal("a retried job ran before its time")
	}
	if st, reason, _ := status(t, pool, first[0].ID); st != "queued" || reason != "provider down" {
		t.Fatalf("status %q reason %q", st, reason)
	}
	_, _ = pool.Exec(ctx, `update `+table+` set run_at = now() where id = $1::uuid`, first[0].ID)
	second, _ := q.Claim(ctx, []string{kind}, 1)
	if len(second) != 1 || second[0].Attempts != 2 {
		t.Fatalf("second claim: %+v", second)
	}
	if err := q.Bury(ctx, second[0].ID, "gave up"); err != nil {
		t.Fatal(err)
	}
	if again, _ := q.Claim(ctx, []string{kind}, 1); len(again) != 0 {
		t.Fatal("a dead job ran again")
	}
	counts, err := q.Counts(ctx)
	if err != nil || counts["dead"] < 1 {
		t.Fatalf("counts = %v, %v", counts, err)
	}
}

func TestIntegrationAJobWhoseWorkerDiedIsTakenAgain(t *testing.T) {
	pool := dbtest.Open(t)
	q := jobs.NewQueue(pool, table)
	ctx := context.Background()
	kind := kindFor(t, pool)
	_ = q.Enqueue(ctx, nil, kind, nil, jobs.EnqueueOptions{})
	first, _ := q.Claim(ctx, []string{kind}, 1)
	_, _ = pool.Exec(ctx, `update `+table+` set locked_at = now() - interval '10 minutes' where id = $1::uuid`, first[0].ID)
	second, _ := q.Claim(ctx, []string{kind}, 1)
	if len(second) != 1 || second[0].ID != first[0].ID || second[0].Attempts != 2 {
		t.Fatalf("stale job not reclaimed: %+v", second)
	}
}

func TestIntegrationWorkersNeverShareAJob(t *testing.T) {
	pool := dbtest.Open(t)
	q := jobs.NewQueue(pool, table)
	ctx := context.Background()
	kind := kindFor(t, pool)
	const total = 40
	for range total {
		_ = q.Enqueue(ctx, nil, kind, nil, jobs.EnqueueOptions{})
	}

	var mu sync.Mutex
	seen := map[string]int{}
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := jobs.NewWorker(q, jobs.Options{Concurrency: 5})
			w.Handle(kind, func(_ context.Context, j jobs.Job) error {
				mu.Lock()
				seen[j.ID]++
				mu.Unlock()
				return nil
			})
			for w.Drain(ctx) > 0 {
			}
		}()
	}
	wg.Wait()
	if len(seen) != total {
		t.Fatalf("%d jobs ran, want %d", len(seen), total)
	}
	for id, n := range seen {
		if n != 1 {
			t.Fatalf("job %s ran %d times", id, n)
		}
	}
}

func TestIntegrationWorkerEndToEndRetriesThenSucceeds(t *testing.T) {
	pool := dbtest.Open(t)
	q := jobs.NewQueue(pool, table)
	ctx := context.Background()
	kind := kindFor(t, pool)
	_ = q.Enqueue(ctx, nil, kind, nil, jobs.EnqueueOptions{})

	calls := 0
	w := jobs.NewWorker(q, jobs.Options{})
	w.Handle(kind, func(context.Context, jobs.Job) error {
		calls++
		if calls == 1 {
			return errors.New("first try fails")
		}
		return nil
	})
	w.Drain(ctx)
	_, _ = pool.Exec(ctx, `update `+table+` set run_at = now() where kind = $1`, kind)
	w.Drain(ctx)

	var st string
	var attempts int
	_ = pool.QueryRow(ctx, `select status, attempts from `+table+` where kind = $1`, kind).Scan(&st, &attempts)
	if st != "done" || attempts != 2 || calls != 2 {
		t.Fatalf("status=%q attempts=%d calls=%d", st, attempts, calls)
	}
}
