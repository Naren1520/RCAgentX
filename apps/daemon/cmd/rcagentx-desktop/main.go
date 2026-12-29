// Command rcagentx-desktop is the RCAgentX app for a laptop: a small window
// and tray icon over the same engine the command-line program uses.
//
// Build it with the window toolkit's tags:
//
//	go build -tags desktop,production -ldflags "-H windowsgui" ./apps/daemon/cmd/rcagentx-desktop
package main

//go:generate go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --arch amd64,arm64

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	"rcagentx/apps/daemon/internal/applog"
	"rcagentx/apps/daemon/internal/autostart"
	"rcagentx/apps/daemon/internal/buildinfo"
	"rcagentx/apps/daemon/internal/creds"
	"rcagentx/apps/daemon/internal/desktop"
	"rcagentx/apps/daemon/internal/engine"
	"rcagentx/apps/daemon/internal/install"
)

func main() {
	if err := run(); err != nil {
		slog.Error("rcagentx stopped", "err", err)
		// There is no console to print to, so say it in a message box.
		install.Notify("RCAgentX could not start.\n\n" + applog.Redact(err.Error()))
		os.Exit(1)
	}
}

func newEngine(dataDir string) (*engine.Engine, error) {
	store, err := creds.Open()
	if err != nil {
		return nil, err
	}
	apiURL, relayURL := buildinfo.Servers()
	return engine.New(engine.Config{APIURL: apiURL, RelayURL: relayURL, DataDir: dataDir, Creds: store})
}

func run() error {
	dataDir, err := creds.Dir()
	if err != nil {
		return err
	}
	closeLog, err := applog.Setup(dataDir, nil)
	if err != nil {
		return fmt.Errorf("open the log file: %w", err)
	}
	defer closeLog()
	defer func() {
		if r := recover(); r != nil {
			slog.Error("crashed", "panic", fmt.Sprint(r))
			panic(r)
		}
	}()

	if slices.Contains(os.Args[1:], install.UninstallFlag) {
		return uninstall(dataDir, closeLog, slices.Contains(os.Args[1:], install.QuietFlag))
	}

	eng, err := newEngine(dataDir)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// A copy run from the Downloads folder only offers to install itself. It
	// does not connect, so two copies never serve the same account at once.
	needsInstall := install.Needed() && os.Getenv("RCAGENTX_SKIP_INSTALL") == ""
	if !needsInstall {
		eng.Start(ctx)
	} else {
		eng.Start(canceled())
	}
	slog.Info("started", "version", buildinfo.Version, "needs_install", needsInstall)

	return desktop.Run(desktop.Options{
		Engine:       eng,
		Version:      buildinfo.Version,
		DataDir:      dataDir,
		Background:   slices.Contains(os.Args[1:], autostart.BackgroundFlag),
		NeedsInstall: needsInstall,
	})
}

func canceled() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

// uninstall is what "Uninstall" in Windows' Installed apps runs. It ends the
// laptop's access, then removes the app and everything it stored.
func uninstall(dataDir string, closeLog func(), quiet bool) error {
	if !quiet && !install.Confirm("Remove RCAgentX from this laptop?\n\nThis signs the laptop out of your account and deletes its saved sessions and settings.") {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	// The running app holds the saved data open, so it goes first.
	install.StopInstalled()
	if eng, err := newEngine(dataDir); err == nil {
		eng.Start(canceled())
		eng.SignOut() // ends access on the server and deletes the saved key
	} else {
		slog.Error("could not sign out during uninstall", "err", err)
	}
	if err := autostart.Set(exe, false); err != nil {
		slog.Warn("could not remove start at login", "err", err)
	}
	closeLog()
	leftover := ""
	// Only ever delete the app's own data folder.
	if filepath.Base(dataDir) == "rcagentx" {
		// The window's helper processes take a moment to let go of their files.
		var err error
		for attempt := 0; attempt < 20; attempt++ {
			if err = removeTree(dataDir); err == nil {
				break
			}
			time.Sleep(250 * time.Millisecond)
		}
		if err != nil {
			leftover = dataDir
			fmt.Fprintln(os.Stderr, "could not delete saved data:", err)
		}
	}
	if err := install.Uninstall(); err != nil {
		return fmt.Errorf("remove the program files: %w", err)
	}
	if !quiet {
		message := "RCAgentX has been removed from this laptop."
		if leftover != "" {
			message += "\n\nIts saved data could not be deleted because a file is in use. Delete this folder yourself:\n" + leftover
		}
		install.Notify(message)
	}
	return nil
}

// removeTree deletes dir and everything in it. Where dir itself is a link to
// another place (a redirected profile folder), deleting it in one go is
// refused, so its contents are deleted one by one and then the link.
func removeTree(dir string) error {
	if err := os.RemoveAll(dir); err == nil {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
			return err
		}
	}
	return os.Remove(dir)
}
