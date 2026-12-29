// Package autostart makes the desktop app start when the user logs in. It
// registers for the current user only and never needs administrator rights.
package autostart

// BackgroundFlag is passed when the system starts the app at login, so it
// starts without opening its window.
const BackgroundFlag = "--background"

const appName = "RCAgentX"
