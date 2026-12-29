// Command relay is the WebSocket gateway between browsers and laptop daemons.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"rcagentx/apps/relay/internal/deviceauth"
	"rcagentx/apps/relay/internal/gateway"
	"rcagentx/packages/common/authn"
	"rcagentx/packages/common/config"
	"rcagentx/packages/common/httpx"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("relay stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	if err := config.LoadDotEnv(".env"); err != nil {
		return err
	}
	var r config.Reader
	addr := r.Optional("RELAY_ADDR", ":8081")
	databaseURL := r.Required("DATABASE_URL")
	supabaseURL := r.Required("SUPABASE_URL")
	jwtSecret := r.Optional("SUPABASE_JWT_SECRET", "")
	origins := r.List("ALLOWED_ORIGINS", r.Optional("WEB_URL", "http://localhost:3000"))
	if err := r.Err(); err != nil {
		return err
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

	hub := gateway.NewHub()
	gw := gateway.NewServer(hub, verifier, deviceauth.NewStore(db), origins)

	// Connection attempts are limited per address; messages are limited per
	// connection inside the gateway.
	connLimiter := httpx.NewLimiter(ctx, 60, 20)

	mux := http.NewServeMux()
	mux.Handle("GET /ws/browser", connLimiter.ByIP(http.HandlerFunc(gw.HandleBrowser)))
	mux.Handle("GET /ws/device", connLimiter.ByIP(http.HandlerFunc(gw.HandleDevice)))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		devices, browsers := hub.Counts()
		httpx.JSON(w, http.StatusOK, map[string]any{"status": "ok", "devices": devices, "browsers": browsers})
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
	return srv.Shutdown(shutdownCtx)
}
