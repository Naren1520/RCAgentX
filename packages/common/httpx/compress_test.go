package httpx

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/andybalholm/brotli"
)

func serve(t *testing.T, acceptEncoding, contentType, body string) *http.Response {
	t.Helper()
	h := Compress(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", contentType)
		_, _ = io.WriteString(w, body)
	}))
	req := httptest.NewRequest("GET", "/", nil)
	if acceptEncoding != "" {
		req.Header.Set("Accept-Encoding", acceptEncoding)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Result()
}

var big = strings.Repeat(`{"name":"Work laptop","platform":"windows"},`, 200)

func TestCompressPrefersBrotli(t *testing.T) {
	res := serve(t, "gzip, deflate, br", "application/json; charset=utf-8", big)
	if got := res.Header.Get("Content-Encoding"); got != "br" {
		t.Fatalf("Content-Encoding = %q, want br", got)
	}
	plain, err := io.ReadAll(brotli.NewReader(res.Body))
	if err != nil || string(plain) != big {
		t.Fatalf("body does not decode back: %v", err)
	}
	if res.Header.Get("Vary") != "Accept-Encoding" {
		t.Fatalf("Vary = %q", res.Header.Get("Vary"))
	}
}

func TestCompressFallsBackToGzip(t *testing.T) {
	res := serve(t, "gzip, br;q=0", "application/json", big)
	if got := res.Header.Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	zr, err := gzip.NewReader(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if plain, _ := io.ReadAll(zr); string(plain) != big {
		t.Fatal("body does not decode back")
	}
}

func TestCompressLeavesAlone(t *testing.T) {
	cases := []struct{ name, accept, contentType, body string }{
		{"small bodies", "br", "application/json", `{"status":"ok"}`},
		{"clients that take no encoding", "", "application/json", big},
		{"images", "br", "image/png", big},
		{"event streams", "br", "text/event-stream", big},
	}
	for _, c := range cases {
		res := serve(t, c.accept, c.contentType, c.body)
		body, _ := io.ReadAll(res.Body)
		if res.Header.Get("Content-Encoding") != "" || string(body) != c.body {
			t.Errorf("%s were changed (Content-Encoding %q)", c.name, res.Header.Get("Content-Encoding"))
		}
	}
}

func TestCompressKeepsTheStatusAndEmptyBodies(t *testing.T) {
	h := Compress(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	req := httptest.NewRequest("DELETE", "/", nil)
	req.Header.Set("Accept-Encoding", "br")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 || rec.Header().Get("Content-Encoding") != "" {
		t.Fatalf("status=%d body=%d encoding=%q", rec.Code, rec.Body.Len(), rec.Header().Get("Content-Encoding"))
	}
}
