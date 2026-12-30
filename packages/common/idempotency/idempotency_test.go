package idempotency

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"rcagentx/packages/common/apperr"
)

const key = "5d3c1f0a-aaaa-4bbb-8ccc-123456789abc"

func onError(w http.ResponseWriter, _ *http.Request, err error) {
	e := apperr.From(err)
	w.WriteHeader(e.Status)
	_, _ = io.WriteString(w, e.Code)
}

func scope(r *http.Request) string { return r.Header.Get("X-User") }

func call(h http.Handler, method, path, body, user, idem string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("X-User", user)
	if idem != "" {
		req.Header.Set(Header, idem)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func counting(runs *atomic.Int32, status int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := runs.Add(1)
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"run":`+string(rune('0'+n))+`,"got":"`+string(body)+`"}`)
	})
}

func TestARepeatGetsTheFirstAnswerWithoutRunningAgain(t *testing.T) {
	var runs atomic.Int32
	h := Middleware(NewMemory(t.Context()), scope, onError)(counting(&runs, http.StatusCreated))

	first := call(h, "POST", "/v1/pay", "plan=pro", "alice", key)
	again := call(h, "POST", "/v1/pay", "plan=pro", "alice", key)

	if runs.Load() != 1 {
		t.Fatalf("the handler ran %d times, want 1", runs.Load())
	}
	if again.Code != http.StatusCreated || again.Body.String() != first.Body.String() {
		t.Fatalf("repeat got %d %q, want the first answer %q", again.Code, again.Body.String(), first.Body.String())
	}
	if again.Header().Get(ReplayedHeader) != "true" || first.Header().Get(ReplayedHeader) != "" {
		t.Fatalf("only the repeat must be marked as replayed")
	}
	if again.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("Content-Type was not kept: %q", again.Header().Get("Content-Type"))
	}
}

func TestTheHandlerStillSeesTheBody(t *testing.T) {
	var runs atomic.Int32
	h := Middleware(NewMemory(t.Context()), scope, onError)(counting(&runs, 200))
	if got := call(h, "POST", "/x", "hello", "alice", key).Body.String(); !strings.Contains(got, `"got":"hello"`) {
		t.Fatalf("handler read %q", got)
	}
}

func TestKeysBelongToOneCallerAndOneRequest(t *testing.T) {
	var runs atomic.Int32
	h := Middleware(NewMemory(t.Context()), scope, onError)(counting(&runs, 200))

	call(h, "POST", "/v1/pay", "plan=pro", "alice", key)
	if rec := call(h, "POST", "/v1/pay", "plan=pro", "bob", key); rec.Header().Get(ReplayedHeader) != "" || runs.Load() != 2 {
		t.Fatalf("another caller's key must not replay alice's answer")
	}
	if rec := call(h, "POST", "/v1/pay", "plan=max", "alice", key); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("same key, different body: got %d, want 422", rec.Code)
	}
	if rec := call(h, "DELETE", "/v1/pay", "plan=pro", "alice", key); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("same key, different method: got %d, want 422", rec.Code)
	}
}

func TestWithoutTheHeaderNothingChanges(t *testing.T) {
	var runs atomic.Int32
	h := Middleware(NewMemory(t.Context()), scope, onError)(counting(&runs, 200))
	call(h, "POST", "/x", "a", "alice", "")
	call(h, "POST", "/x", "a", "alice", "")
	call(h, "GET", "/x", "", "alice", key)
	call(h, "GET", "/x", "", "alice", key)
	if runs.Load() != 4 {
		t.Fatalf("ran %d times, want 4", runs.Load())
	}
}

func TestABadKeyIsRefused(t *testing.T) {
	var runs atomic.Int32
	h := Middleware(NewMemory(t.Context()), scope, onError)(counting(&runs, 200))
	for _, bad := range []string{"short", "has spaces in it", strings.Repeat("x", 129)} {
		if rec := call(h, "POST", "/x", "", "alice", bad); rec.Code != http.StatusBadRequest {
			t.Errorf("key %q: got %d, want 400", bad, rec.Code)
		}
	}
	if runs.Load() != 0 {
		t.Fatal("the handler ran for a bad key")
	}
}

func TestAServerErrorIsNotKeptSoARetryRunsAgain(t *testing.T) {
	var runs atomic.Int32
	h := Middleware(NewMemory(t.Context()), scope, onError)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if runs.Add(1) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	if rec := call(h, "POST", "/x", "", "alice", key); rec.Code != http.StatusBadGateway {
		t.Fatalf("first: %d", rec.Code)
	}
	if rec := call(h, "POST", "/x", "", "alice", key); rec.Code != http.StatusOK || runs.Load() != 2 {
		t.Fatalf("retry: %d after %d runs, want 200 after 2", rec.Code, runs.Load())
	}
}

func TestAClientErrorIsKept(t *testing.T) {
	var runs atomic.Int32
	h := Middleware(NewMemory(t.Context()), scope, onError)(counting(&runs, http.StatusConflict))
	call(h, "POST", "/x", "", "alice", key)
	if rec := call(h, "POST", "/x", "", "alice", key); rec.Code != http.StatusConflict || runs.Load() != 1 {
		t.Fatalf("got %d after %d runs", rec.Code, runs.Load())
	}
}

func TestTwoAtOnceRunOnlyOnce(t *testing.T) {
	var runs atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	h := Middleware(NewMemory(t.Context()), scope, onError)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		runs.Add(1)
		close(started)
		<-release
		w.WriteHeader(http.StatusOK)
	}))
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); call(h, "POST", "/x", "", "alice", key) }()
	<-started
	if rec := call(h, "POST", "/x", "", "alice", key); rec.Code != http.StatusConflict {
		t.Fatalf("second request while the first runs: got %d, want 409", rec.Code)
	}
	close(release)
	wg.Wait()
	if runs.Load() != 1 {
		t.Fatalf("ran %d times", runs.Load())
	}
}

func TestAPanicReleasesTheKey(t *testing.T) {
	var runs atomic.Int32
	h := Middleware(NewMemory(t.Context()), scope, onError)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if runs.Add(1) == 1 {
			panic("boom")
		}
	}))
	func() {
		defer func() { _ = recover() }()
		call(h, "POST", "/x", "", "alice", key)
	}()
	if rec := call(h, "POST", "/x", "", "alice", key); rec.Code != http.StatusOK {
		t.Fatalf("after a panic the retry got %d, want it to run", rec.Code)
	}
}

func TestAnAbandonedRequestStopsHoldingItsKey(t *testing.T) {
	m := NewMemory(t.Context())
	now := time.Unix(1_000, 0)
	m.now = func() time.Time { return now }
	ctx := context.Background()
	if rec, err := m.Begin(ctx, "alice", key, "f"); rec != nil || err != nil {
		t.Fatal(rec, err)
	}
	if _, err := m.Begin(ctx, "alice", key, "f"); !errors.Is(err, ErrInProgress) {
		t.Fatalf("got %v, want in progress", err)
	}
	now = now.Add(StaleAfter + time.Second)
	if rec, err := m.Begin(ctx, "alice", key, "f"); rec != nil || err != nil {
		t.Fatalf("a server that died must not hold the key for ever: %v %v", rec, err)
	}
}

type down struct{}

func (down) Begin(context.Context, string, string, string) (*Record, error) {
	return nil, errors.New("db down")
}
func (down) Finish(context.Context, string, string, Record) error { return errors.New("db down") }
func (down) Abandon(context.Context, string, string) error        { return errors.New("db down") }

func TestAStoreThatIsDownDoesNotBlockTheRequest(t *testing.T) {
	var runs atomic.Int32
	h := Middleware(down{}, scope, onError)(counting(&runs, 200))
	if rec := call(h, "POST", "/x", "", "alice", key); rec.Code != 200 || runs.Load() != 1 {
		t.Fatalf("got %d after %d runs", rec.Code, runs.Load())
	}
}
