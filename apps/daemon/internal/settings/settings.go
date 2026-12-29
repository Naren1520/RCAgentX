// Package settings keeps the choices a person makes in the desktop app.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Settings are saved between runs. None of them are secret.
type Settings struct {
	// WorkDir is the project folder agents work in. Empty until chosen.
	WorkDir string `json:"work_dir"`
	// Permission is what agents may do in WorkDir: "read-only", "ask" (ask on
	// the phone before each change) or "accept-edits". Empty means read-only.
	Permission string `json:"permission,omitempty"`
	// AllowEdits is how older versions saved "accept-edits".
	AllowEdits bool `json:"allow_edits,omitempty"`
	// Enabled is the on/off switch: whether the laptop should be reachable.
	Enabled bool `json:"enabled"`
}

// Permissions, most restrictive first. They match the agents package's modes.
const (
	ReadOnly    = "read-only"
	Ask         = "ask"
	AcceptEdits = "accept-edits"
)

// Mode is the permission in force. Anything unrecognised is read-only.
func (s Settings) Mode() string {
	switch s.Permission {
	case ReadOnly, Ask, AcceptEdits:
		return s.Permission
	case "":
		if s.AllowEdits {
			return AcceptEdits
		}
	}
	return ReadOnly
}

func path(dir string) string { return filepath.Join(dir, "settings.json") }

// Load reads settings from dir. A missing or damaged file gives the defaults:
// off, read-only, no folder. Those are the safe values.
func Load(dir string) Settings {
	var s Settings
	data, err := os.ReadFile(path(dir))
	if err != nil || json.Unmarshal(data, &s) != nil {
		return Settings{}
	}
	return s
}

// Save writes settings to dir.
func Save(dir string, s Settings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := path(dir) + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	if err := os.Rename(tmp, path(dir)); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	return nil
}

// CheckFolder reports whether dir can be used as a project folder.
func CheckFolder(dir string) error {
	if dir == "" {
		return errors.New("no folder was chosen")
	}
	if !filepath.IsAbs(dir) {
		return fmt.Errorf("%s is not a full path", dir)
	}
	info, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("the folder %s no longer exists", dir)
	}
	if err != nil {
		return fmt.Errorf("the folder %s cannot be opened: %w", dir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is a file, not a folder", dir)
	}
	return nil
}
