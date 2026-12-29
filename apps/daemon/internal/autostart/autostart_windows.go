//go:build windows

package autostart

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows/registry"
)

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func command(exe string) string { return fmt.Sprintf(`"%s" %s`, exe, BackgroundFlag) }

// Enabled reports whether exe is registered to start at login.
func Enabled(exe string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(appName)
	return err == nil && v == command(exe)
}

// Set turns starting at login on or off for exe.
func Set(exe string, on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open the Windows startup list: %w", err)
	}
	defer k.Close()
	if on {
		if err := k.SetStringValue(appName, command(exe)); err != nil {
			return fmt.Errorf("add to the Windows startup list: %w", err)
		}
		return nil
	}
	if err := k.DeleteValue(appName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("remove from the Windows startup list: %w", err)
	}
	return nil
}
