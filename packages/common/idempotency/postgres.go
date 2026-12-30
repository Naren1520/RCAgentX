package idempotency

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Postgres keeps keys in a table, so every instance of the service sees the
// same ones. table is a fixed, schema-qualified name chosen in code, never
// from a request.
type Postgres struct {
	db    *pgxpool.Pool
	table string
}

// NewPostgres uses table (for example "public.idempotency_keys").
func NewPostgres(db *pgxpool.Pool, table string) *Postgres {
	return &Postgres{db: db, table: table}
}

func (p *Postgres) Begin(ctx context.Context, scope, key, fingerprint string) (*Record, error) {
	// Take the key if it is free, or if whoever held it never finished.
	tag, err := p.db.Exec(ctx,
		`insert into `+p.table+` as k (scope, key, fingerprint) values ($1, $2, $3)
		 on conflict (scope, key) do update set fingerprint = excluded.fingerprint, created_at = now()
		 where k.status is null and k.created_at < now() - make_interval(secs => $4)`,
		scope, key, fingerprint, StaleAfter.Seconds())
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 1 {
		return nil, nil
	}

	var (
		stored      string
		status      *int
		contentType string
		body        []byte
	)
	err = p.db.QueryRow(ctx,
		`select fingerprint, status, content_type, body from `+p.table+` where scope = $1 and key = $2`, scope, key).
		Scan(&stored, &status, &contentType, &body)
	if errors.Is(err, pgx.ErrNoRows) {
		// Released between the two statements: the caller may simply retry.
		return nil, ErrInProgress
	}
	if err != nil {
		return nil, err
	}
	if stored != fingerprint {
		return nil, ErrMismatch
	}
	if status == nil {
		return nil, ErrInProgress
	}
	return &Record{Status: *status, ContentType: contentType, Body: body}, nil
}

func (p *Postgres) Finish(ctx context.Context, scope, key string, rec Record) error {
	_, err := p.db.Exec(ctx,
		`update `+p.table+` set status = $3, content_type = $4, body = $5 where scope = $1 and key = $2`,
		scope, key, rec.Status, rec.ContentType, rec.Body)
	return err
}

func (p *Postgres) Abandon(ctx context.Context, scope, key string) error {
	_, err := p.db.Exec(ctx, `delete from `+p.table+` where scope = $1 and key = $2 and status is null`, scope, key)
	return err
}

// Sweep deletes keys past Retention every ten minutes until ctx is cancelled.
func (p *Postgres) Sweep(ctx context.Context) {
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for {
		if _, err := p.db.Exec(ctx, `delete from `+p.table+` where created_at < now() - make_interval(secs => $1)`, Retention.Seconds()); err != nil && ctx.Err() == nil {
			slog.Warn("idempotency: sweep failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
