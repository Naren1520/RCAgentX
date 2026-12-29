// Command api is the RCAgentX REST API: accounts' devices and pairing.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/go-chi/chi/v5"

	"rcagentx/apps/api/internal/devices"
	"rcagentx/apps/api/internal/pairing"
	"rcagentx/apps/api/internal/platform"
	"rcagentx/packages/common/apperr"
	"rcagentx/packages/common/authn"
	"rcagentx/packages/common/config"
	"rcagentx/packages/common/httpx"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("api stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	if err := config.LoadDotEnv(".env"); err != nil {
		return err
	}
	cfg, err := platform.LoadConfig()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := platform.OpenDB(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	verifier, err := authn.NewVerifier(ctx, authn.Config{SupabaseURL: cfg.SupabaseURL, JWTSecret: cfg.JWTSecret})
	if err != nil {
		return err
	}

	deviceSvc := devices.NewService(devices.NewStore(db))
	deviceHandler := devices.NewHandler(deviceSvc)

	pairingSvc := pairing.NewService(db, deviceSvc, cfg.WebURL)
	pairingHandler := pairing.NewHandler(pairingSvc, httpx.NewLimiter(ctx, 10, 10))
	go pairingSvc.Sweep(ctx)

	r := chi.NewRouter()
	r.Use(httpx.RequestID, httpx.Recover, httpx.AccessLog, httpx.SecurityHeaders,
		httpx.CORS(cfg.AllowedOrigins), httpx.BodyLimit(16<<10))

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := db.Ping(r.Context()); err != nil {
			httpx.Error(w, r, apperr.New(http.StatusServiceUnavailable, "unavailable", "Database is unreachable.").Wrap(err))
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Route("/v1", func(r chi.Router) {
		// Unauthenticated daemon endpoints: tight per-address limit.
		r.Group(func(r chi.Router) {
			r.Use(httpx.NewLimiter(ctx, 60, 30).ByIP)
			pairingHandler.PublicRoutes(r)
		})
		r.Group(func(r chi.Router) {
			r.Use(httpx.NewLimiter(ctx, 300, 60).ByIP, verifier.Middleware)
			deviceHandler.Routes(r)
			pairingHandler.UserRoutes(r)
		})
	})

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		httpx.Error(w, r, apperr.NotFound("No such endpoint."))
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		httpx.Error(w, r, apperr.New(http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed."))
	})

	return platform.Serve(ctx, cfg.Addr, r)
}
