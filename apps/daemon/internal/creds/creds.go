// Package creds stores the laptop's pairing credentials on disk.
package creds

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
)

// ErrNotPaired means there are no saved credentials.
var ErrNotPaired = errors.New("this laptop is not paired yet; run `rcagentx pair` first")

// Credentials identify this laptop to the relay.
type Credentials struct {
	APIURL      string `json:"api_url"`
	RelayURL    string `json:"relay_url"`
	DeviceID    string `json:"device_id"`
	DeviceName  string `json:"device_name"`
	DeviceToken string `json:"device_token"`
}

// Dir returns the per-user data directory, creating it if needed.
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find config directory: %w", err)
	}
	dir := filepath.Join(base, "rcagentx")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create %s: %w", dir, err)
	}
	return dir, nil
}

func path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "credentials.json"), nil
}

// Load reads saved credentials.
func Load() (Credentials, error) {
	var c Credentials
	p, err := path()
	if err != nil {
		return c, err
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return c, ErrNotPaired
	}
	if err != nil {
		return c, fmt.Errorf("read credentials: %w", err)
	}
	if err := json.Unmarshal(data, &c); err != nil || c.DeviceToken == "" {
		return c, fmt.Errorf("credentials file %s is damaged; run `rcagentx pair` again", p)
	}
	return c, nil
}

// Save writes credentials readable only by the current user. It writes to a
// temporary file first so a crash cannot leave a half-written file.
func Save(c Credentials) error {
	p, err := path()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write credentials: %w", err)
	}
	if err := os.Rename(tmp, p); err != nil {
		return fmt.Errorf("save credentials: %w", err)
	}
	return nil
}

// Delete removes saved credentials.
func Delete() error {
	p, err := path()
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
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
