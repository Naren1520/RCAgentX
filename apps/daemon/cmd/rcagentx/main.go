// Command rcagentx is the laptop daemon. It pairs this laptop with an
// RCAgentX account and lets the account's owner talk to the coding agents
// installed here.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

	"rcagentx/apps/daemon/internal/agents"
	"rcagentx/apps/daemon/internal/buildinfo"
	"rcagentx/apps/daemon/internal/creds"
	"rcagentx/apps/daemon/internal/link"
	"rcagentx/apps/daemon/internal/pairing"
	"rcagentx/apps/daemon/internal/power"
	"rcagentx/apps/daemon/internal/sessions"
)

const usage = `rcagentx connects this laptop's coding agents to your RCAgentX account.

Usage:
  rcagentx pair [--name NAME]     Link this laptop to your account
  rcagentx run [--dir FOLDER] [--allow-edits | --ask]
                                  Stay connected so you can reach your agents
  rcagentx status                 Show whether this laptop is paired
  rcagentx unpair                 Forget this laptop's credentials
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	switch os.Args[1] {
	case "pair":
		err = cmdPair(ctx, os.Args[2:])
	case "run":
		err = cmdRun(ctx, os.Args[2:])
	case "status":
		err = cmdStatus()
	case "unpair":
		err = cmdUnpair(ctx)
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func cmdPair(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("pair", flag.ExitOnError)
	host, _ := os.Hostname()
	if host == "" {
		host = "My laptop"
	}
	name := fs.String("name", host, "name shown for this laptop on the website")
	_ = fs.Parse(args)

	apiURL, relayURL := buildinfo.Servers()
	if err := creds.CheckURL(apiURL, "https", "http"); err != nil {
		return err
	}
	if err := creds.CheckURL(relayURL, "wss", "ws"); err != nil {
		return err
	}

	store, err := creds.Open()
	if err != nil {
		return err
	}
	client := pairing.NewClient(apiURL)
	start, err := client.Begin(ctx, *name, runtime.GOOS)
	if err != nil {
		return err
	}

	fmt.Printf("\nOpen %s on any device, sign in, and enter this code:\n\n", start.VerifyURL)
	fmt.Printf("    %s %s\n\n", start.Code[:4], start.Code[4:])
	fmt.Printf("The code is valid for %d minutes. Waiting for you to enter it...\n", start.ExpiresIn/60)

	approved, err := client.Wait(ctx, start)
	if err != nil {
		return err
	}
	if err := store.Save(creds.Credentials{
		APIURL: apiURL, RelayURL: relayURL,
		DeviceID: approved.DeviceID, DeviceName: *name, DeviceToken: approved.DeviceToken,
	}); err != nil {
		return err
	}
	fmt.Printf("\nPaired as %q. Start it with:\n\n    rcagentx run --dir <your project folder>\n\n", *name)
	return nil
}

func cmdRun(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	dir := fs.String("dir", ".", "project folder the agents work in")
	allowEdits := fs.Bool("allow-edits", false, "let agents edit files in the folder (default: read-only)")
	ask := fs.Bool("ask", false, "agents ask on your phone before each change")
	_ = fs.Parse(args)

	store, err := creds.Open()
	if err != nil {
		return err
	}
	c, err := store.Load()
	if errors.Is(err, creds.ErrNotPaired) {
		return errors.New("this laptop is not paired yet; run `rcagentx pair` first")
	}
	if err != nil {
		return err
	}
	if err := creds.CheckURL(c.RelayURL, "wss", "ws"); err != nil {
		return err
	}

	workDir, err := filepath.Abs(*dir)
	if err != nil {
		return fmt.Errorf("resolve folder: %w", err)
	}
	if info, err := os.Stat(workDir); err != nil || !info.IsDir() {
		return fmt.Errorf("%s is not a folder", workDir)
	}
	mode := agents.ModeReadOnly
	switch {
	case *allowEdits && *ask:
		return errors.New("choose one of --allow-edits and --ask")
	case *allowEdits:
		mode = agents.ModeAcceptEdits
	case *ask:
		mode = agents.ModeAsk
	}

	dataDir, err := creds.Dir()
	if err != nil {
		return err
	}
	registry := agents.NewRegistry()
	// One transcript folder per pairing, so another account pairing this
	// laptop later never sees these.
	mgr, err := sessions.NewManager(ctx, filepath.Join(dataDir, "sessions", c.DeviceID), workDir, mode, registry)
	if err != nil {
		return err
	}

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	fmt.Printf("RCAgentX is running as %q\n", c.DeviceName)
	fmt.Printf("  Folder:  %s\n", workDir)
	switch mode {
	case agents.ModeAcceptEdits:
		fmt.Println("  Access:  agents may edit files in this folder")
	case agents.ModeAsk:
		fmt.Println("  Access:  agents ask on your phone before each change (Claude Code; other agents stay read-only)")
	default:
		fmt.Println("  Access:  read-only (add --allow-edits to let agents change files)")
	}
	for _, a := range registry.List(ctx) {
		state := a.Note
		if a.Available {
			state = "ready " + a.Version
		}
		fmt.Printf("  %-12s %s\n", a.Label+":", state)
	}
	fmt.Printf("  %s\n\nPress Ctrl+C to stop.\n\n", power.Note)

	power.KeepAwake(ctx)
	return link.New(c.RelayURL, c.DeviceToken, registry, mgr).Run(ctx)
}

func cmdStatus() error {
	store, err := creds.Open()
	if err != nil {
		return err
	}
	c, err := store.Load()
	if errors.Is(err, creds.ErrNotPaired) {
		fmt.Println("Not paired. Run `rcagentx pair`.")
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Printf("Paired as %q (device %s)\nRelay: %s\n", c.DeviceName, c.DeviceID, c.RelayURL)
	return nil
}

func cmdUnpair(ctx context.Context) error {
	store, err := creds.Open()
	if err != nil {
		return err
	}
	c, err := store.Load()
	if errors.Is(err, creds.ErrNotPaired) {
		fmt.Println("This laptop is not paired.")
		return nil
	}
	if err != nil {
		return err
	}
	// End the access on the server too, then forget everything locally.
	revokeErr := pairing.NewClient(c.APIURL).RevokeSelf(ctx, c.DeviceToken)
	if dataDir, err := creds.Dir(); err == nil {
		_ = os.RemoveAll(filepath.Join(dataDir, "sessions", c.DeviceID))
	}
	if err := store.Delete(); err != nil {
		return err
	}
	if revokeErr != nil {
		fmt.Println("Removed from this laptop, but the server could not be reached. Also remove the laptop on the website to end its access.")
		return nil
	}
	fmt.Println("This laptop is unpaired and its access has ended.")
	return nil
}
