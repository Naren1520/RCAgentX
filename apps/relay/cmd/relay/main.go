// Command relay is the WebSocket gateway between browsers and laptop daemons.
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"rcagentx/apps/relay/internal/bus"
	"rcagentx/apps/relay/internal/deviceauth"
	"rcagentx/apps/relay/internal/gateway"
	"rcagentx/packages/common/authn"
	"rcagentx/packages/common/config"
	"rcagentx/packages/common/httpx"
	"rcagentx/packages/common/observe"
	"rcagentx/packages/common/voicegrant"
)

func main() {
	// `<binary> healthcheck` is the container health probe.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		if err := httpx.Healthcheck(cmp.Or(os.Getenv("RELAY_ADDR"), ":8081")); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	// Local .env first, so the logger and error reporting see its settings.
	if err := config.LoadDotEnv(".env"); err != nil {
		slog.Error("relay stopped", "err", err)
		os.Exit(1)
	}
	flush, err := observe.Setup("relay")
	if err != nil {
		slog.Warn("error reporting is off: SENTRY_DSN is not usable", "err", err)
	}
	err = run()
	if err != nil {
		slog.Error("relay stopped", "err", err)
	}
	flush()
	if err != nil {
		os.Exit(1)
	}
}

func run() error {
	var r config.Reader
	addr := r.Optional("RELAY_ADDR", ":8081")
	databaseURL := r.Required("DATABASE_URL")
	supabaseURL := r.Required("SUPABASE_URL")
	jwtSecret := r.Optional("SUPABASE_JWT_SECRET", "")
	voiceSecret := r.Optional("VOICE_GRANT_SECRET", "")
	metricsAddr := r.Optional("RELAY_METRICS_ADDR", "")
	// May hold a password: never log it.
	busURL := r.Optional("RELAY_BUS_URL", "")
	origins := r.List("ALLOWED_ORIGINS", r.Optional("WEB_URL", "http://localhost:3000"))
	if err := r.Err(); err != nil {
		return err
	}
	if v := os.Getenv("TRUSTED_PROXIES"); v != "" {
		if err := httpx.TrustProxies(strings.Split(v, ",")); err != nil {
			return err
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return errors.New("DATABASE_URL is not a valid Postgres connection string")
	}
	defer db.Close()
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	err = db.Ping(pingCtx)
	cancel()
	if err != nil {
		return errors.Join(errors.New("database unreachable"), err)
	}

	verifier, err := authn.NewVerifier(ctx, authn.Config{SupabaseURL: supabaseURL, JWTSecret: jwtSecret})
	if err != nil {
		return err
	}

	// Voice grants are accepted only when a signing secret is configured.
	var grants *voicegrant.Signer
	if voiceSecret != "" {
		if grants, err = voicegrant.NewSigner(voiceSecret); err != nil {
			return err
		}
	}

	// Empty RELAY_BUS_URL: this is the only relay copy. Otherwise the copies
	// find each other through the Redis server it names.
	relayBus, err := bus.Open(busURL)
	if err != nil {
		return err
	}
	defer func() {
		if err := relayBus.Close(); err != nil {
			slog.Warn("relay bus did not close cleanly", "err", err)
		}
	}()
	hub := gateway.NewSharedHub(relayBus)
	if err := hub.Start(ctx); err != nil {
		return err
	}
	hubDone := make(chan struct{})
	go func() {
		defer close(hubDone)
		hub.Run(ctx)
	}()
	gateway.RegisterMetrics(hub)
	observe.ServeMetrics(ctx, metricsAddr)
	gw := gateway.NewServer(hub, gateway.GrantVerifier{Users: verifier, Grants: grants}, deviceauth.NewStore(db), origins)

	// Connection attempts are limited per address; messages are limited per
	// connection inside the gateway.
	connLimiter := httpx.NewLimiter(ctx, 60, 20)

	mux := http.NewServeMux()
	mux.Handle("GET /ws/browser", connLimiter.ByIP(http.HandlerFunc(gw.HandleBrowser)))
	mux.Handle("GET /ws/device", connLimiter.ByIP(http.HandlerFunc(gw.HandleDevice)))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		devices, browsers := hub.Counts()
		// The bus state is reported, not enforced: a copy that lost the bus
		// still serves its own connections and must not be restarted for it.
		busName, busOK := hub.BusStatus()
		httpx.JSON(w, http.StatusOK, map[string]any{
			"status": "ok", "devices": devices, "browsers": browsers,
			"bus": map[string]any{"kind": busName, "connected": busOK},
		})
	})

	// No read/write timeouts: WebSocket connections are long lived and are
	// policed by pings and per-message deadlines instead.
	srv := &http.Server{
		Addr:              addr,
		Handler:           httpx.Recover(mux),
		ReadHeaderTimeout: 5 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	slog.Info("shutting down")
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	err = srv.Shutdown(shutdownCtx)
	stop()
	// The hub marks its laptops offline for the other copies before it ends.
	<-hubDone
	return err
}
