//go:build !windows

package install

import "errors"

// Needed reports whether the program should install itself before use.
func Needed() bool { return false }

// Location is where the program is, or would be, installed.
func Location() string { return "" }

// Install is only meaningful on Windows.
func Install(string) (string, error) { return "", errors.New("install: not needed on this system") }

// Uninstall is only meaningful on Windows.
func Uninstall() error { return errors.New("uninstall: remove the app the usual way for this system") }

// StopInstalled is only meaningful on Windows.
func StopInstalled() {}

// Relaunch is only meaningful on Windows.
func Relaunch(string, ...string) error { return nil }

// Notify is only meaningful on Windows.
func Notify(string) {}

// Confirm is only meaningful on Windows.
func Confirm(string) bool { return false }
