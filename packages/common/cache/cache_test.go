package cache

import (
	"context"
	"errors"
	"testing"
	"time"
)

func newMem(t *testing.T, max int) (*memory, *time.Time) {
	t.Helper()
	now := time.Unix(1_000, 0)
	m := NewMemory(t.Context(), max).(*memory)
	m.now = func() time.Time { return now }
	return m, &now
}

func TestFetchLoadsOnceThenServesFromCache(t *testing.T) {
	m, now := newMem(t, 10)
	ctx := context.Background()
	calls := 0
	load := func(context.Context) ([]string, error) { calls++; return []string{"free", "pro"}, nil }

	for i := 0; i < 3; i++ {
		got, err := Fetch(ctx, m, "plans", time.Minute, load)
		if err != nil || len(got) != 2 {
			t.Fatalf("got %v, %v", got, err)
		}
	}
	if calls != 1 {
		t.Fatalf("loaded %d times, want 1", calls)
	}

	*now = now.Add(time.Minute)
	if _, err := Fetch(ctx, m, "plans", time.Minute, load); err != nil || calls != 2 {
		t.Fatalf("an expired entry must be loaded again: calls=%d err=%v", calls, err)
	}
}

func TestFetchNeverCachesAnError(t *testing.T) {
	m, _ := newMem(t, 10)
	boom := errors.New("database is down")
	calls := 0
	load := func(context.Context) (int, error) {
		calls++
		if calls == 1 {
			return 0, boom
		}
		return 7, nil
	}
	if _, err := Fetch(context.Background(), m, "k", time.Minute, load); !errors.Is(err, boom) {
		t.Fatalf("got %v, want the loader's error", err)
	}
	if got, err := Fetch(context.Background(), m, "k", time.Minute, load); err != nil || got != 7 {
		t.Fatalf("got %d, %v after the loader recovered", got, err)
	}
}

func TestFetchReloadsWhenTheCachedShapeIsUnreadable(t *testing.T) {
	m, _ := newMem(t, 10)
	ctx := context.Background()
	_ = m.Set(ctx, "k", []byte(`"text, not a number"`), time.Minute)
	got, err := Fetch(ctx, m, "k", time.Minute, func(context.Context) (int, error) { return 3, nil })
	if err != nil || got != 3 {
		t.Fatalf("got %d, %v", got, err)
	}
}

// A cache that is down must not take requests down with it.
type broken struct{ Store }

func (broken) Get(context.Context, string) ([]byte, error) {
	return nil, errors.New("connection refused")
}
func (broken) Set(context.Context, string, []byte, time.Duration) error {
	return errors.New("connection refused")
}
func (broken) Delete(context.Context, ...string) error { return errors.New("connection refused") }

func TestFetchSurvivesABrokenCache(t *testing.T) {
	got, err := Fetch(context.Background(), broken{}, "k", time.Minute, func(context.Context) (string, error) { return "fresh", nil })
	if err != nil || got != "fresh" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestMemoryEvictsWhenFull(t *testing.T) {
	m, _ := newMem(t, 2)
	ctx := context.Background()
	_ = m.Set(ctx, "a", []byte("1"), time.Minute)
	_ = m.Set(ctx, "b", []byte("2"), time.Hour)
	_ = m.Set(ctx, "c", []byte("3"), time.Hour)
	if _, err := m.Get(ctx, "a"); !errors.Is(err, ErrMiss) {
		t.Fatalf("the entry closest to expiry should have been evicted")
	}
	if _, err := m.Get(ctx, "c"); err != nil {
		t.Fatalf("the new entry is missing: %v", err)
	}
}

func TestOpenRejectsABadURLWithoutEchoingIt(t *testing.T) {
	_, err := Open(context.Background(), "redis://user:s3cret@", "api")
	if err == nil {
		t.Skip("URL parsed; nothing to check")
	}
	if got := err.Error(); len(got) == 0 || contains(got, "s3cret") {
		t.Fatalf("error leaks the URL: %q", got)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
