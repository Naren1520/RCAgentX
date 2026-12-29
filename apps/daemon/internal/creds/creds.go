// Package creds stores what identifies this laptop to RCAgentX.
//
// The device token is the laptop's key to the account, so it is kept in the
// operating system's credential vault (Windows Credential Manager, macOS
// Keychain, the Secret Service on Linux), where other users of the computer
// cannot read it. Only non-secret details live in the plain file next to it.
// If the system has no vault (a server without a desktop session), the token
// falls back to the file, which is readable only by the current user.
package creds

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"

	"github.com/zalando/go-keyring"
)

// ErrNotPaired means there are no saved credentials.
var ErrNotPaired = errors.New("this laptop is not connected to an account yet")

const vaultService = "RCAgentX"

// Credentials identify this laptop to the relay.
type Credentials struct {
	APIURL      string `json:"api_url"`
	RelayURL    string `json:"relay_url"`
	DeviceID    string `json:"device_id"`
	DeviceName  string `json:"device_name"`
	DeviceToken string `json:"device_token,omitempty"`
}

// Vault is where the token is kept. Tests replace it.
type Vault interface {
	Set(account, secret string) error
	Get(account string) (string, error)
	Delete(account string) error
}

type osVault struct{}

func (osVault) Set(account, secret string) error   { return keyring.Set(vaultService, account, secret) }
func (osVault) Get(account string) (string, error) { return keyring.Get(vaultService, account) }
func (osVault) Delete(account string) error {
	err := keyring.Delete(vaultService, account)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// Store reads and writes credentials in one directory.
type Store struct {
	dir   string
	vault Vault
}

// Dir returns the per-user data directory, creating it if needed.
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find the settings folder: %w", err)
	}
	dir := filepath.Join(base, "rcagentx")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create %s: %w", dir, err)
	}
	return dir, nil
}

// Open returns the store for the current user.
func Open() (*Store, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	return &Store{dir: dir, vault: osVault{}}, nil
}

// NewStore is for tests and tools that keep credentials somewhere else.
func NewStore(dir string, vault Vault) *Store { return &Store{dir: dir, vault: vault} }

func (s *Store) path() string { return filepath.Join(s.dir, "credentials.json") }

// Load reads saved credentials.
func (s *Store) Load() (Credentials, error) {
	var c Credentials
	data, err := os.ReadFile(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return c, ErrNotPaired
	}
	if err != nil {
		return c, fmt.Errorf("read saved sign-in: %w", err)
	}
	if err := json.Unmarshal(data, &c); err != nil || c.DeviceID == "" {
		return c, fmt.Errorf("the saved sign-in in %s is damaged; sign in again", s.path())
	}

	if c.DeviceToken != "" {
		// Written by an older version, or on a system without a vault. Move
		// the token into the vault if there is one now.
		if s.vault.Set(c.DeviceID, c.DeviceToken) == nil {
			if err := s.writeFile(withoutToken(c)); err != nil {
				slog.Warn("could not remove the token from the credentials file", "err", err)
			}
		}
		return c, nil
	}

	token, err := s.vault.Get(c.DeviceID)
	if err != nil || token == "" {
		// The file says we are paired but the key is gone (the vault entry
		// was deleted, or the profile was copied to another computer).
		return Credentials{}, ErrNotPaired
	}
	c.DeviceToken = token
	return c, nil
}

// Save stores credentials, the token in the vault when there is one.
func (s *Store) Save(c Credentials) error {
	if c.DeviceID == "" || c.DeviceToken == "" {
		return errors.New("creds: refusing to save incomplete credentials")
	}
	if err := s.vault.Set(c.DeviceID, c.DeviceToken); err != nil {
		slog.Warn("no system credential vault; keeping the token in a file only this user can read", "err", err)
		return s.writeFile(c)
	}
	return s.writeFile(withoutToken(c))
}

// Delete removes saved credentials from the file and the vault.
func (s *Store) Delete() error {
	var c Credentials
	if data, err := os.ReadFile(s.path()); err == nil && json.Unmarshal(data, &c) == nil && c.DeviceID != "" {
		if err := s.vault.Delete(c.DeviceID); err != nil {
			slog.Warn("could not remove the token from the system vault", "err", err)
		}
	}
	if err := os.Remove(s.path()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove saved sign-in: %w", err)
	}
	return nil
}

func withoutToken(c Credentials) Credentials {
	c.DeviceToken = ""
	return c
}

// writeFile writes to a temporary file first so a crash cannot leave a
// half-written file.
func (s *Store) writeFile(c Credentials) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("save sign-in: %w", err)
	}
	if err := os.Rename(tmp, s.path()); err != nil {
		return fmt.Errorf("save sign-in: %w", err)
	}
	return nil
}

// CheckURL refuses unencrypted connections to anything but this machine, so
// the device token can never cross a network in the clear.
func CheckURL(raw string, secure, insecure string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("%q is not a valid URL", raw)
	}
	switch u.Scheme {
	case secure:
		return nil
	case insecure:
		host := u.Hostname()
		if host == "localhost" || host == "127.0.0.1" || host == "::1" {
			return nil
		}
		return fmt.Errorf("refusing unencrypted %s:// connection to %s; use %s://", insecure, host, secure)
	default:
		return fmt.Errorf("%q must start with %s://", raw, secure)
	}
}
