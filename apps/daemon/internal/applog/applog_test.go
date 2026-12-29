package applog

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSecretsNeverReachTheLog(t *testing.T) {
	dir := t.TempDir()
	closeLog, err := Setup(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	logDir := Dir(dir)
	slog.Error("dial failed with rcd_AAAAbbbbCCCCdddd1234", "err", errors.New("bad token rcp_zzzzYYYYxxxx9999"), "token", "rcv_abc.def-ghi_jkl")
	slog.With("who", "rcd_withAttrSecret99").Info("connected")

	closeLog()
	data, err := os.ReadFile(filepath.Join(logDir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, secret := range []string{"AAAAbbbb", "zzzzYYYY", "abc.def", "withAttrSecret"} {
		if strings.Contains(text, secret) {
			t.Fatalf("log contains a secret (%s):\n%s", secret, text)
		}
	}
	if strings.Count(text, "[redacted]") != 4 || !strings.Contains(text, "connected") {
		t.Fatalf("unexpected log:\n%s", text)
	}
}

func TestLogRotates(t *testing.T) {
	dir := t.TempDir()
	r := &rotating{path: filepath.Join(dir, fileName)}
	chunk := []byte(strings.Repeat("x", 1<<20))
	for range 3 {
		if _, err := r.Write(chunk); err != nil {
			t.Fatal(err)
		}
	}
	r.Close()
	if _, err := os.Stat(r.path + ".1"); err != nil {
		t.Fatal("no rotated file:", err)
	}
	info, _ := os.Stat(r.path)
	if info.Size() > maxBytes {
		t.Fatalf("log grew to %d bytes", info.Size())
	}
}
