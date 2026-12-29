// Package buildinfo holds values fixed when the program is built.
//
// Release builds set them with
//
//	-ldflags "-X rcagentx/apps/daemon/internal/buildinfo.APIURL=https://api.example.com ..."
//
// The defaults point at a local development stack.
package buildinfo

import "os"

var (
	Version  = "dev"
	APIURL   = "http://localhost:8080"
	RelayURL = "ws://localhost:8081"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// Servers returns the API and relay addresses to use. Developers can point a
// build at another stack with RCAGENTX_API_URL and RCAGENTX_RELAY_URL.
func Servers() (apiURL, relayURL string) {
	return env("RCAGENTX_API_URL", APIURL), env("RCAGENTX_RELAY_URL", RelayURL)
}
