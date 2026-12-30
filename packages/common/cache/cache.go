// Package cache keeps the answers to slow or frequent lookups for a short time.
//
// With REDIS_URL set the cache is shared by every instance of a service;
// without it each process keeps its own in memory. A cache is never the source
// of truth: when it is unreachable or holds something unreadable, callers load
// the value afresh and the request still succeeds.
package cache

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// ErrMiss means the key is not cached.
var ErrMiss = errors.New("cache: miss")

// Store is a place to keep bytes for a while. Implementations are safe for
// concurrent use.
type Store interface {
	Get(ctx context.Context, key string) ([]byte, error) // ErrMiss when absent
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	Delete(ctx context.Context, keys ...string) error
	Close() error
	Kind() string
}

// Open returns a Redis store when redisURL is set, and a memory store
// otherwise. prefix keeps services that share a Redis from colliding.
func Open(ctx context.Context, redisURL, prefix string) (Store, error) {
	if redisURL == "" {
		return NewMemory(ctx, 10_000), nil
	}
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		// The URL holds a password; never echo it.
		return nil, errors.New("cache: REDIS_URL is not a valid Redis address")
	}
	client := redis.NewClient(opts)
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := client.Ping(pingCtx).Err(); err != nil {
		_ = client.Close()
		return nil, errors.New("cache: cannot reach Redis at REDIS_URL")
	}
	return &redisStore{client: client, prefix: prefix + ":cache:"}, nil
}

// Fetch returns the cached value for key, or calls load, caches what it
// returns for ttl and returns that. Errors from load are returned and never
// cached. Trouble with the cache itself is logged and otherwise ignored.
func Fetch[T any](ctx context.Context, s Store, key string, ttl time.Duration, load func(context.Context) (T, error)) (T, error) {
	if raw, err := s.Get(ctx, key); err == nil {
		var v T
		if err := json.Unmarshal(raw, &v); err == nil {
			return v, nil
		}
		// Written by an older version of the code: drop it and reload.
		_ = s.Delete(ctx, key)
	} else if !errors.Is(err, ErrMiss) && ctx.Err() == nil {
		slog.WarnContext(ctx, "cache read failed; loading directly", "key", key, "err", err)
	}

	v, err := load(ctx)
	if err != nil {
		return v, err
	}
	raw, err := json.Marshal(v)
	if err != nil {
		slog.WarnContext(ctx, "cache: value cannot be stored", "key", key, "err", err)
		return v, nil
	}
	if err := s.Set(ctx, key, raw, ttl); err != nil && ctx.Err() == nil {
		slog.WarnContext(ctx, "cache write failed", "key", key, "err", err)
	}
	return v, nil
}

// ---- memory ----

type entry struct {
	value   []byte
	expires time.Time
}

type memory struct {
	mu   sync.Mutex
	data map[string]entry
	max  int
	now  func() time.Time
}

// NewMemory keeps at most max entries in this process and forgets expired
// ones every minute until ctx is cancelled.
func NewMemory(ctx context.Context, max int) Store {
	m := &memory{data: make(map[string]entry), max: max, now: time.Now}
	go m.sweep(ctx)
	return m
}

func (m *memory) Kind() string { return "memory" }
func (m *memory) Close() error { return nil }

func (m *memory) Get(_ context.Context, key string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.data[key]
	if !ok || !m.now().Before(e.expires) {
		delete(m.data, key)
		return nil, ErrMiss
	}
	return e.value, nil
}

func (m *memory) Set(_ context.Context, key string, value []byte, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.data[key]; !exists && len(m.data) >= m.max {
		m.evict()
	}
	m.data[key] = entry{value: value, expires: m.now().Add(ttl)}
	return nil
}

// evict makes room: expired entries first, then whichever expires soonest.
func (m *memory) evict() {
	now := m.now()
	var soonest string
	var at time.Time
	for k, e := range m.data {
		if !now.Before(e.expires) {
			delete(m.data, k)
			continue
		}
		if soonest == "" || e.expires.Before(at) {
			soonest, at = k, e.expires
		}
	}
	if len(m.data) >= m.max && soonest != "" {
		delete(m.data, soonest)
	}
}

func (m *memory) Delete(_ context.Context, keys ...string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, k := range keys {
		delete(m.data, k)
	}
	return nil
}

func (m *memory) sweep(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			m.mu.Lock()
			for k, e := range m.data {
				if !now.Before(e.expires) {
					delete(m.data, k)
				}
			}
			m.mu.Unlock()
		}
	}
}

// ---- redis ----

type redisStore struct {
	client *redis.Client
	prefix string
}

func (r *redisStore) Kind() string { return "redis" }
func (r *redisStore) Close() error { return r.client.Close() }

func (r *redisStore) Get(ctx context.Context, key string) ([]byte, error) {
	raw, err := r.client.Get(ctx, r.prefix+key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ErrMiss
	}
	return raw, err
}

func (r *redisStore) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	return r.client.Set(ctx, r.prefix+key, value, ttl).Err()
}

func (r *redisStore) Delete(ctx context.Context, keys ...string) error {
	if len(keys) == 0 {
		return nil
	}
	full := make([]string, len(keys))
	for i, k := range keys {
		full[i] = r.prefix + k
	}
	return r.client.Del(ctx, full...).Err()
}
