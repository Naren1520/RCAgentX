package idempotency

import (
	"context"
	"sync"
	"time"
)

// Memory keeps keys in this process. It suits tests and a single instance;
// several instances need the Postgres store so they share what they remember.
type Memory struct {
	mu   sync.Mutex
	data map[string]*memEntry
	now  func() time.Time
}

type memEntry struct {
	fingerprint string
	rec         *Record
	at          time.Time
}

// NewMemory returns an empty store that forgets keys after 24 hours.
func NewMemory(ctx context.Context) *Memory {
	m := &Memory{data: make(map[string]*memEntry), now: time.Now}
	go func() {
		t := time.NewTicker(10 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-t.C:
				m.mu.Lock()
				for k, e := range m.data {
					if now.Sub(e.at) > Retention {
						delete(m.data, k)
					}
				}
				m.mu.Unlock()
			}
		}
	}()
	return m
}

// Retention is how long a key and its answer are kept.
const Retention = 24 * time.Hour

// StaleAfter is how long an unfinished request holds its key. Past this the
// server that took it is presumed gone and the next attempt may run.
const StaleAfter = 2 * time.Minute

func (m *Memory) Begin(_ context.Context, scope, key, fingerprint string) (*Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := scope + "\x00" + key
	e, ok := m.data[id]
	now := m.now()
	if ok && now.Sub(e.at) > Retention {
		ok = false
	}
	if !ok || (e.rec == nil && now.Sub(e.at) > StaleAfter) {
		m.data[id] = &memEntry{fingerprint: fingerprint, at: now}
		return nil, nil
	}
	if e.fingerprint != fingerprint {
		return nil, ErrMismatch
	}
	if e.rec == nil {
		return nil, ErrInProgress
	}
	return e.rec, nil
}

func (m *Memory) Finish(_ context.Context, scope, key string, rec Record) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, ok := m.data[scope+"\x00"+key]; ok {
		rec.Body = append([]byte(nil), rec.Body...)
		e.rec = &rec
	}
	return nil
}

func (m *Memory) Abandon(_ context.Context, scope, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, ok := m.data[scope+"\x00"+key]; ok && e.rec == nil {
		delete(m.data, scope+"\x00"+key)
	}
	return nil
}
