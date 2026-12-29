// Package applog writes the desktop app's log to a file the user can open and
// send to support. It never contains prompts, code or credentials.
package applog

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sync"
)

const (
	fileName = "rcagentx.log"
	maxBytes = 2 << 20 // one previous file is kept, so at most ~4 MB on disk
)

// tokens matches every kind of RCAgentX secret (device, poll and voice
// tokens), so one cannot reach the log inside an error message.
var tokens = regexp.MustCompile(`rc[a-z]_[A-Za-z0-9_\-.]{8,}`)

// Redact removes secrets from text that is about to be logged or shown.
func Redact(s string) string { return tokens.ReplaceAllString(s, "[redacted]") }

type rotating struct {
	mu   sync.Mutex
	path string
	f    *os.File
	size int64
}

func (r *rotating) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.f == nil || r.size+int64(len(p)) > maxBytes {
		if r.f != nil {
			_ = r.f.Close()
			_ = os.Rename(r.path, r.path+".1")
		}
		f, err := os.OpenFile(r.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return 0, err
		}
		info, _ := f.Stat()
		r.f, r.size = f, 0
		if info != nil {
			r.size = info.Size()
		}
	}
	n, err := r.f.Write(p)
	r.size += int64(n)
	return n, err
}

func (r *rotating) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.f != nil {
		_ = r.f.Close()
		r.f = nil
	}
}

type redacting struct{ slog.Handler }

func (h redacting) Handle(ctx context.Context, rec slog.Record) error {
	clean := slog.NewRecord(rec.Time, rec.Level, Redact(rec.Message), rec.PC)
	rec.Attrs(func(a slog.Attr) bool {
		clean.AddAttrs(redactAttr(a))
		return true
	})
	return h.Handler.Handle(ctx, clean)
}

func (h redacting) WithAttrs(attrs []slog.Attr) slog.Handler {
	out := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		out[i] = redactAttr(a)
	}
	return redacting{h.Handler.WithAttrs(out)}
}

func (h redacting) WithGroup(name string) slog.Handler { return redacting{h.Handler.WithGroup(name)} }

func redactAttr(a slog.Attr) slog.Attr {
	v := a.Value.Resolve()
	switch v.Kind() {
	case slog.KindString:
		return slog.String(a.Key, Redact(v.String()))
	case slog.KindAny:
		if err, ok := v.Any().(error); ok {
			return slog.String(a.Key, Redact(err.Error()))
		}
	}
	return a
}

// Dir is the folder the log is written to, inside the app's data folder.
func Dir(dataDir string) string { return filepath.Join(dataDir, "logs") }

// Setup makes slog write to the log file (and to extra, if given). Call the
// returned function when the program ends.
func Setup(dataDir string, extra io.Writer) (closeLog func(), err error) {
	dir := Dir(dataDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return func() {}, err
	}
	file := &rotating{path: filepath.Join(dir, fileName)}
	var w io.Writer = file
	if extra != nil {
		w = io.MultiWriter(w, extra)
	}
	slog.SetDefault(slog.New(redacting{slog.NewTextHandler(w, nil)}))
	return file.Close, nil
}
