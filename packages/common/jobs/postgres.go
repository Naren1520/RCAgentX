package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// StaleAfter is how long a running job keeps its lock. Past this its worker
// is presumed gone and another may take the job.
const StaleAfter = 5 * time.Minute

// keepDone is how long finished jobs are kept before Sweep deletes them.
const keepDone = 7 * 24 * time.Hour

// Execer is a pool or a transaction: Enqueue works inside either.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Queue is the Postgres job store. table is a fixed, schema-qualified name
// chosen in code, never from a request.
type Queue struct {
	db    *pgxpool.Pool
	table string
}

// NewQueue uses table (for example "public.jobs").
func NewQueue(db *pgxpool.Pool, table string) *Queue { return &Queue{db: db, table: table} }

// EnqueueOptions tune one job.
type EnqueueOptions struct {
	// DedupeKey makes adding the same work twice harmless: a second job with
	// the same kind and key is not added while the first exists.
	DedupeKey string
	// Delay postpones the first attempt.
	Delay time.Duration
	// MaxAttempts is how many tries the job gets. Default 8.
	MaxAttempts int
}

// Enqueue adds a job. Pass a transaction as q to make the job part of it.
func (q *Queue) Enqueue(ctx context.Context, x Execer, kind string, payload any, opts EnqueueOptions) error {
	if kind == "" || len(kind) > 80 {
		return errors.New("jobs: kind must be 1 to 80 characters")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("jobs: payload for %s: %w", kind, err)
	}
	if len(raw) > 64<<10 {
		return fmt.Errorf("jobs: payload for %s is too large", kind)
	}
	if opts.MaxAttempts <= 0 {
		opts.MaxAttempts = 8
	}
	var dedupe *string
	if opts.DedupeKey != "" {
		dedupe = &opts.DedupeKey
	}
	if x == nil {
		x = q.db
	}
	_, err = x.Exec(ctx,
		`insert into `+q.table+` (kind, payload, dedupe_key, run_at, max_attempts)
		 values ($1, $2, $3, now() + make_interval(secs => $4), $5)
		 on conflict (kind, dedupe_key) do nothing`,
		kind, raw, dedupe, opts.Delay.Seconds(), opts.MaxAttempts)
	if err != nil {
		return fmt.Errorf("jobs: enqueue %s: %w", kind, err)
	}
	return nil
}

func (q *Queue) Claim(ctx context.Context, kinds []string, n int) ([]Job, error) {
	rows, err := q.db.Query(ctx,
		`update `+q.table+` j set status = 'running', locked_at = now(), attempts = j.attempts + 1
		  where j.id in (
		        select id from `+q.table+`
		         where kind = any($1)
		           and ((status = 'queued' and run_at <= now())
		             or (status = 'running' and locked_at < now() - make_interval(secs => $3)))
		         order by run_at
		         limit $2
		         for update skip locked)
		 returning j.id::text, j.kind, j.payload, j.attempts, j.max_attempts`,
		kinds, n, StaleAfter.Seconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Job, error) {
		var j Job
		err := row.Scan(&j.ID, &j.Kind, &j.Payload, &j.Attempts, &j.Max)
		return j, err
	})
}

func (q *Queue) Complete(ctx context.Context, id string) error {
	_, err := q.db.Exec(ctx,
		`update `+q.table+` set status = 'done', finished_at = now(), locked_at = null, last_error = '' where id = $1::uuid`, id)
	return err
}

func (q *Queue) Retry(ctx context.Context, id string, runAt time.Time, reason string) error {
	_, err := q.db.Exec(ctx,
		`update `+q.table+` set status = 'queued', run_at = $2, locked_at = null, last_error = $3 where id = $1::uuid`, id, runAt, reason)
	return err
}

func (q *Queue) Bury(ctx context.Context, id string, reason string) error {
	_, err := q.db.Exec(ctx,
		`update `+q.table+` set status = 'dead', finished_at = now(), locked_at = null, last_error = $2 where id = $1::uuid`, id, reason)
	return err
}

// Counts reports how many jobs are in each status, for a metrics gauge.
func (q *Queue) Counts(ctx context.Context) (map[string]int, error) {
	rows, err := q.db.Query(ctx, `select status, count(*) from `+q.table+` group by status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, err
		}
		out[status] = n
	}
	return out, rows.Err()
}

// Sweep deletes finished jobs after a week, hourly, until ctx is cancelled.
// Dead jobs are kept: someone should look at them.
func (q *Queue) Sweep(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if _, err := q.db.Exec(ctx,
			`delete from `+q.table+` where status = 'done' and finished_at < now() - make_interval(secs => $1)`, keepDone.Seconds()); err != nil && ctx.Err() == nil {
			slog.Warn("jobs: sweep failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
