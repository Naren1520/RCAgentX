// Package install puts the desktop app in the standard per-user location on
// Windows, so it has a fixed place to start from, a Start menu entry and an
// entry in "Installed apps". Nothing here needs administrator rights and
// nothing is written outside the current user's profile.
//
// On macOS the app is an .app bundle the user drags to Applications, and on
// Linux it runs from wherever it was unpacked, so there Needed is false.
package install

const (
	AppName   = "RCAgentX"
	Publisher = "RCAgentX"
	// UninstallFlag makes the installed program remove itself.
	UninstallFlag = "--uninstall"
	// QuietFlag, with UninstallFlag, removes the app without asking or
	// reporting, for managed laptops and scripted removal.
	QuietFlag = "--quiet"
)
