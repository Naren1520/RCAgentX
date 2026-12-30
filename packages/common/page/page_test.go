package page

import (
	"net/http/httptest"
	"testing"
	"time"
)

const id = "7b0f4a1e-3c5d-4e2a-9f10-2a6b8c9d0e1f"

func TestCursorRoundTrip(t *testing.T) {
	want := Cursor{At: time.Date(2026, 12, 30, 10, 0, 0, 123_000, time.UTC), ID: id}
	got, err := Decode(want.Encode())
	if err != nil {
		t.Fatal(err)
	}
	if !got.At.Equal(want.At) || got.ID != want.ID {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestDecodeRejectsWhatAClientMadeUp(t *testing.T) {
	for _, s := range []string{"not base64!", "e30", "eyJ0IjoiMjAyNi0xMi0zMFQxMDowMDowMFoiLCJpIjoibm90LWEtdXVpZCJ9"} {
		if _, err := Decode(s); err == nil {
			t.Errorf("Decode(%q) accepted a bad cursor", s)
		}
	}
	if c, err := Decode(""); err != nil || !c.IsZero() {
		t.Fatalf("an empty cursor is the first page: %+v %v", c, err)
	}
}

func TestParseLimit(t *testing.T) {
	cases := map[string]struct {
		limit int
		ok    bool
	}{"": {20, true}, "?limit=5": {5, true}, "?limit=0": {0, false}, "?limit=101": {0, false}, "?limit=x": {0, false}}
	for query, want := range cases {
		req, err := Parse(httptest.NewRequest("GET", "/"+query, nil), 20, 100)
		if (err == nil) != want.ok || (want.ok && req.Limit != want.limit) {
			t.Errorf("%q: limit=%d err=%v", query, req.Limit, err)
		}
	}
}

func TestCut(t *testing.T) {
	key := func(n int) Cursor { return Cursor{At: time.Unix(int64(n), 0), ID: id} }
	rows, next := Cut([]int{1, 2, 3}, 2, key)
	if len(rows) != 2 || next == nil {
		t.Fatalf("rows=%v next=%v, want two rows and a cursor", rows, next)
	}
	if c, _ := Decode(*next); c.At.Unix() != 2 {
		t.Fatalf("cursor names row %d, want the last row sent (2)", c.At.Unix())
	}
	if rows, next := Cut([]int{1, 2}, 2, key); len(rows) != 2 || next != nil {
		t.Fatalf("a full last page must not promise more: rows=%v next=%v", rows, next)
	}
}
