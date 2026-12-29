package creds

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type memVault struct {
	data   map[string]string
	broken bool
}

func (v *memVault) Set(account, secret string) error {
	if v.broken {
		return errors.New("no vault")
	}
	v.data[account] = secret
	return nil
}

func (v *memVault) Get(account string) (string, error) {
	if s, ok := v.data[account]; ok && !v.broken {
		return s, nil
	}
	return "", errors.New("not found")
}

func (v *memVault) Delete(account string) error { delete(v.data, account); return nil }

var sample = Credentials{APIURL: "https://api", RelayURL: "wss://relay", DeviceID: "dev-1", DeviceName: "Laptop", DeviceToken: "rcd_secret"}

func fileText(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "credentials.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestTokenGoesToTheVaultNotTheFile(t *testing.T) {
	dir, vault := t.TempDir(), &memVault{data: map[string]string{}}
	s := NewStore(dir, vault)
	if err := s.Save(sample); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(fileText(t, dir), "rcd_secret") {
		t.Fatal("the token was written to the file even though a vault is available")
	}
	got, err := s.Load()
	if err != nil || got != sample {
		t.Fatalf("Load = %+v, %v", got, err)
	}

	if err := s.Delete(); err != nil {
		t.Fatal(err)
	}
	if len(vault.data) != 0 {
		t.Fatal("Delete left the token in the vault")
	}
	if _, err := s.Load(); !errors.Is(err, ErrNotPaired) {
		t.Fatalf("after Delete want ErrNotPaired, got %v", err)
	}
}

func TestFallsBackToFileWithoutAVault(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir, &memVault{data: map[string]string{}, broken: true})
	if err := s.Save(sample); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load()
	if err != nil || got.DeviceToken != "rcd_secret" {
		t.Fatalf("Load = %+v, %v", got, err)
	}
}

func TestOldFileIsMovedIntoTheVault(t *testing.T) {
	dir, vault := t.TempDir(), &memVault{data: map[string]string{}}
	if err := NewStore(dir, &memVault{broken: true}).Save(sample); err != nil { // token in the file
		t.Fatal(err)
	}
	s := NewStore(dir, vault)
	if got, err := s.Load(); err != nil || got.DeviceToken != "rcd_secret" {
		t.Fatalf("Load = %+v, %v", got, err)
	}
	if vault.data["dev-1"] != "rcd_secret" || strings.Contains(fileText(t, dir), "rcd_secret") {
		t.Fatal("the token was not moved from the file to the vault")
	}
}

func TestMissingVaultEntryMeansNotPaired(t *testing.T) {
	dir, vault := t.TempDir(), &memVault{data: map[string]string{}}
	s := NewStore(dir, vault)
	_ = s.Save(sample)
	delete(vault.data, "dev-1")
	if _, err := s.Load(); !errors.Is(err, ErrNotPaired) {
		t.Fatalf("want ErrNotPaired, got %v", err)
	}
}

func TestCheckURL(t *testing.T) {
	for raw, ok := range map[string]bool{
		"wss://relay.example.com": true, "ws://localhost:8081": true, "ws://127.0.0.1:1": true,
		"ws://relay.example.com": false, "http://x": false, "nonsense": false,
	} {
		if err := CheckURL(raw, "wss", "ws"); (err == nil) != ok {
			t.Errorf("CheckURL(%q) = %v, want ok=%v", raw, err, ok)
		}
	}
}
