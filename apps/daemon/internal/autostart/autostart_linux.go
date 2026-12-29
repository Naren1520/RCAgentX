//go:build linux

package autostart

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func entryPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "autostart", "rcagentx.desktop"), nil
}

// quote follows the desktop entry rules for Exec arguments.
func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`).Replace(s) + `"`
}

func entry(exe string) string {
	return "[Desktop Entry]\nType=Application\nName=" + appName +
		"\nComment=Reach this laptop's coding agents from your phone\nExec=" + quote(exe) + " " + BackgroundFlag +
		"\nTerminal=false\nX-GNOME-Autostart-enabled=true\n"
}

// Enabled reports whether exe is registered to start at login.
func Enabled(exe string) bool {
	p, err := entryPath()
	if err != nil {
		return false
	}
	data, err := os.ReadFile(p)
	return err == nil && string(data) == entry(exe)
}

// Set turns starting at login on or off for exe.
func Set(exe string, on bool) error {
	p, err := entryPath()
	if err != nil {
		return err
	}
	if !on {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove the autostart entry: %w", err)
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("create the autostart entry: %w", err)
	}
	if err := os.WriteFile(p, []byte(entry(exe)), 0o644); err != nil {
		return fmt.Errorf("create the autostart entry: %w", err)
	}
	return nil
}
