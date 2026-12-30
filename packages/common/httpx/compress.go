package httpx

import (
	"compress/gzip"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/andybalholm/brotli"
)

// compressMinBytes is the smallest body worth compressing: below this the
// headers cost about as much as is saved.
const compressMinBytes = 1024

var (
	brotliPool = sync.Pool{New: func() any { return brotli.NewWriterLevel(io.Discard, 4) }}
	gzipPool   = sync.Pool{New: func() any { w, _ := gzip.NewWriterLevel(io.Discard, gzip.DefaultCompression); return w }}
)

type resetWriter interface {
	io.WriteCloser
	Reset(io.Writer)
}

// Compress sends text responses as Brotli, or gzip for clients that only take
// that. Small bodies, bodies that are already encoded and anything that is
// not text (images, event streams, WebSocket upgrades) are sent as they are.
func Compress(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Whatever we send, caches must keep the encodings apart.
		w.Header().Add("Vary", "Accept-Encoding")
		encoding := pickEncoding(r.Header.Get("Accept-Encoding"))
		if encoding == "" || r.Header.Get("Upgrade") != "" || r.Method == http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}
		cw := &compressWriter{ResponseWriter: w, encoding: encoding, status: http.StatusOK}
		defer cw.finish()
		next.ServeHTTP(cw, r)
	})
}

// pickEncoding prefers Brotli, then gzip, and honours "q=0" refusals.
func pickEncoding(header string) string {
	accepts := map[string]bool{}
	for _, part := range strings.Split(header, ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		name = strings.ToLower(strings.TrimSpace(name))
		q := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(params), "q="))
		accepts[name] = q != "0" && q != "0.0" && q != "0.00" && q != "0.000"
	}
	switch {
	case accepts["br"]:
		return "br"
	case accepts["gzip"]:
		return "gzip"
	default:
		return ""
	}
}

// compressWriter holds back the first bytes until it knows whether the body
// is worth compressing, then either streams it encoded or passes it through.
type compressWriter struct {
	http.ResponseWriter
	encoding string
	status   int
	buf      []byte
	enc      resetWriter
	decided  bool
	plain    bool
	wroteHdr bool
}

func (c *compressWriter) Unwrap() http.ResponseWriter { return c.ResponseWriter }

func (c *compressWriter) WriteHeader(status int) {
	if !c.wroteHdr {
		c.status = status
		c.wroteHdr = true
	}
}

func (c *compressWriter) Write(p []byte) (int, error) {
	if !c.decided {
		c.buf = append(c.buf, p...)
		if len(c.buf) < compressMinBytes {
			return len(p), nil
		}
		if err := c.decide(); err != nil {
			return 0, err
		}
		return len(p), nil
	}
	if c.plain {
		return c.ResponseWriter.Write(p)
	}
	return c.enc.Write(p)
}

// Flush lets a streaming handler push out what it has so far.
func (c *compressWriter) Flush() {
	if !c.decided {
		// A handler that flushes early is streaming: send it as it is.
		c.plain = true
		_ = c.start()
	}
	if c.enc != nil {
		if f, ok := c.enc.(interface{ Flush() error }); ok {
			_ = f.Flush()
		}
	}
	if f, ok := c.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func compressible(contentType string) bool {
	ct, _, _ := strings.Cut(strings.ToLower(contentType), ";")
	ct = strings.TrimSpace(ct)
	return strings.HasPrefix(ct, "text/") && ct != "text/event-stream" ||
		ct == "application/json" || ct == "application/javascript" || ct == "application/xml" ||
		ct == "image/svg+xml" || strings.HasSuffix(ct, "+json")
}

func (c *compressWriter) decide() error {
	h := c.Header()
	noBody := c.status == http.StatusNoContent || c.status == http.StatusNotModified || c.status < 200
	c.plain = noBody || len(c.buf) < compressMinBytes || h.Get("Content-Encoding") != "" || !compressible(h.Get("Content-Type"))
	return c.start()
}

// start writes the headers and whatever was held back.
func (c *compressWriter) start() error {
	c.decided = true
	h := c.Header()
	if c.plain {
		c.ResponseWriter.WriteHeader(c.status)
		if len(c.buf) == 0 {
			return nil
		}
		_, err := c.ResponseWriter.Write(c.buf)
		c.buf = nil
		return err
	}
	h.Set("Content-Encoding", c.encoding)
	h.Del("Content-Length")
	c.ResponseWriter.WriteHeader(c.status)
	if c.encoding == "br" {
		c.enc = brotliPool.Get().(*brotli.Writer)
	} else {
		c.enc = gzipPool.Get().(*gzip.Writer)
	}
	c.enc.Reset(c.ResponseWriter)
	_, err := c.enc.Write(c.buf)
	c.buf = nil
	return err
}

func (c *compressWriter) finish() {
	if !c.decided {
		// The whole body fitted in the buffer, or there was none.
		_ = c.decide()
	}
	if c.enc == nil {
		return
	}
	_ = c.enc.Close()
	c.enc.Reset(io.Discard)
	if c.encoding == "br" {
		brotliPool.Put(c.enc)
	} else {
		gzipPool.Put(c.enc)
	}
	c.enc = nil
}
