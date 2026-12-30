// Command api is the RCAgentX REST API: accounts' devices and pairing.
package main

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"

	"rcagentx/apps/api/internal/billing"
	"rcagentx/apps/api/internal/devices"
	"rcagentx/apps/api/internal/invoices"
	"rcagentx/apps/api/internal/pairing"
	"rcagentx/apps/api/internal/payments"
	"rcagentx/apps/api/internal/platform"
	"rcagentx/apps/api/internal/support"
	"rcagentx/apps/api/internal/voice"
	"rcagentx/packages/common/apperr"
	"rcagentx/packages/common/authn"
	"rcagentx/packages/common/cache"
	"rcagentx/packages/common/config"
	"rcagentx/packages/common/httpx"
	"rcagentx/packages/common/idempotency"
	"rcagentx/packages/common/jobs"
	"rcagentx/packages/common/observe"
	"rcagentx/packages/common/voicegrant"
)

func main() {
	// `<binary> healthcheck` is the container health probe.
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		if err := httpx.Healthcheck(cmp.Or(os.Getenv("API_ADDR"), ":8080")); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	// Local .env first, so the logger and error reporting see its settings.
	if err := config.LoadDotEnv(".env"); err != nil {
		slog.Error("api stopped", "err", err)
		os.Exit(1)
	}
	flush, err := observe.Setup("api")
	if err != nil {
		slog.Warn("error reporting is off: SENTRY_DSN is not usable", "err", err)
	}
	stopTracing, err := observe.SetupTracing(context.Background(), "api")
	if err != nil {
		slog.Warn("tracing is off", "err", err)
	}
	err = run()
	if err != nil {
		slog.Error("api stopped", "err", err)
	}
	// Send the spans still waiting, but never hold up a shutdown for long.
	traceCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if terr := stopTracing(traceCtx); terr != nil {
		slog.Warn("tracing: could not send the last spans", "err", terr)
	}
	cancel()
	flush()
	if err != nil {
		os.Exit(1)
	}
}

func run() error {
	cfg, err := platform.LoadConfig()
	if err != nil {
		return err
	}

	if err := httpx.TrustProxies(cfg.TrustedProxies); err != nil {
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

	shared, err := cache.Open(ctx, cfg.RedisURL, "api")
	if err != nil {
		return err
	}
	defer func() { _ = shared.Close() }()
	slog.Info("cache ready", "kind", shared.Kind())

	billingSvc := billing.NewService(db, shared)

	// Background work: a queue in Postgres, worked by every instance.
	queue := jobs.NewQueue(db, "public.jobs")
	worker := jobs.NewWorker(queue, jobs.Options{OnDone: observe.JobDone})
	go queue.Sweep(ctx)
	for _, status := range []string{"queued", "running", "dead"} {
		observe.Gauge("rcagentx_jobs", "Background jobs by status.", prometheus.Labels{"status": status}, jobCount(ctx, queue, status))
	}

	// Answers to repeated requests, shared by every instance.
	idem := idempotency.NewPostgres(db, "public.idempotency_keys")
	go idem.Sweep(ctx)

	payCfg := payments.Config{KeyID: cfg.RazorpayKeyID, KeySecret: cfg.RazorpayKeySecret, WebhookSecret: cfg.RazorpayWebhookSecret, BaseURL: cfg.RazorpayAPIURL}
	if !payCfg.Enabled() {
		slog.Info("payments disabled: RAZORPAY_KEY_ID, RAZORPAY_KEY_SECRET or RAZORPAY_WEBHOOK_SECRET is not set")
	}
	invoiceSvc := invoices.NewService(db)
	invoiceHandler := invoices.NewHandler(invoiceSvc)
	paymentSvc := payments.NewService(payCfg, db, payments.NewClient(payCfg), billingSvc, invoiceSvc)
	paymentHandler := payments.NewHandler(paymentSvc, httpx.NewLimiter(ctx, 10, 5))
	paymentSvc.UseJobs(queue, worker.Wake)
	worker.Handle(payments.JobIssueInvoice, paymentSvc.IssueInvoiceJob)
	go paymentSvc.Sweep(ctx)
	billingHandler := billing.NewHandler(billingSvc, payCfg.Enabled())

	pairingSvc := pairing.NewService(db, billingSvc, cfg.WebURL)
	pairingHandler := pairing.NewHandler(pairingSvc, httpx.NewLimiter(ctx, 10, 10))
	go pairingSvc.Sweep(ctx)

	voiceCfg := voice.Config{LiveKitURL: cfg.LiveKitURL, LiveKitKey: cfg.LiveKitKey, LiveKitSecret: cfg.LiveKitSecret}
	var signer *voicegrant.Signer
	if voiceCfg.Enabled() {
		if signer, err = voicegrant.NewSigner(cfg.VoiceGrantSecret); err != nil {
			return err
		}
	} else {
		slog.Info("voice calls disabled: LIVEKIT_URL, LIVEKIT_API_KEY or LIVEKIT_API_SECRET is not set")
	}
	voiceHandler := voice.NewHandler(voice.NewService(voiceCfg, signer, deviceSvc, billingSvc, voice.NewRooms(voiceCfg)), httpx.NewLimiter(ctx, 6, 3))

	// Asked in this order; a provider that fails hands over to the next.
	var providers support.Chain
	if cfg.GeminiKey != "" {
		model := cmp.Or(cfg.GeminiModel, support.DefaultGeminiModel)
		providers = append(providers, support.NewProvider("gemini", support.NewCompat("gemini", support.GeminiBaseURL, cfg.GeminiKey, model)))
	}
	if cfg.FallbackKey != "" {
		url := cmp.Or(cfg.FallbackURL, support.DefaultFallbackBaseURL)
		model := cmp.Or(cfg.FallbackModel, support.DefaultFallbackModel)
		providers = append(providers, support.NewProvider("fallback", support.NewCompat("fallback", url, cfg.FallbackKey, model)))
	}
	if cfg.AnthropicKey != "" {
		providers = append(providers, support.NewProvider("claude", support.NewClaude(cfg.AnthropicKey, cfg.SupportModel, cfg.SupportAPIURL)))
	}
	var assistant support.Assistant
	if len(providers) > 0 {
		assistant = providers
		names := make([]string, len(providers))
		for i, p := range providers {
			names[i] = p.Name
		}
		slog.Info("support chat on", "providers", strings.Join(names, ", "))
	} else {
		slog.Info("support chat disabled: none of GEMINI_API_KEY, FALLBACK_LLM_API_KEY or ANTHROPIC_API_KEY is set")
	}
	supportSvc := support.NewService(db, assistant, cfg.SupportDailyAnswers)
	// From one address: three new chats at once and six more an hour; ten
	// messages at once and two more a minute.
	supportHandler := support.NewHandler(supportSvc, verifier, httpx.NewLimiter(ctx, 0.1, 3), httpx.NewLimiter(ctx, 2, 10))
	go supportSvc.Sweep(ctx)

	observe.ServeMetrics(ctx, cfg.MetricsAddr)

	// Every handler is registered; start working the queue. Run returns
	// once ctx is cancelled and the jobs in hand have finished.
	workerDone := make(chan struct{})
	go func() { defer close(workerDone); worker.Run(ctx) }()
	defer func() {
		select {
		case <-workerDone:
		case <-time.After(20 * time.Second):
			slog.Warn("jobs: stopped waiting for running jobs; they will be retried")
		}
	}()

	r := chi.NewRouter()
	r.Use(httpx.RequestID, httpx.Recover, observe.Trace(routePattern), observe.HTTPMetrics(routePattern), httpx.AccessLog,
		httpx.SecurityHeaders, httpx.CORS(cfg.AllowedOrigins), httpx.Compress, httpx.BodyLimit(16<<10))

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
			deviceHandler.SelfRoutes(r)
			billingHandler.PublicRoutes(r)
			voiceHandler.WebhookRoutes(r)
			paymentHandler.WebhookRoutes(r)
			supportHandler.Routes(r)
		})
		r.Group(func(r chi.Router) {
			r.Use(httpx.NewLimiter(ctx, 300, 60).ByIP, verifier.Middleware,
				// After sign-in, so a key belongs to one account.
				idempotency.Middleware(idem, idempotencyScope, httpx.Error))
			deviceHandler.Routes(r)
			pairingHandler.UserRoutes(r)
			voiceHandler.Routes(r)
			billingHandler.Routes(r)
			paymentHandler.Routes(r)
			invoiceHandler.Routes(r)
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

// idempotencyScope ties an Idempotency-Key to the signed-in account.
func idempotencyScope(r *http.Request) string {
	user, err := authn.UserFrom(r.Context())
	if err != nil {
		return ""
	}
	return user.ID.String()
}

// jobCount reads one status's job count for a gauge. Scrapes are rare, and a
// failed read reports zero instead of failing the scrape.
func jobCount(ctx context.Context, q *jobs.Queue, status string) func() float64 {
	return func() float64 {
		readCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		counts, err := q.Counts(readCtx)
		if err != nil {
			return 0
		}
		return float64(counts[status])
	}
}

// routePattern names a request by the route it matched, for metrics.
func routePattern(r *http.Request) string {
	if rc := chi.RouteContext(r.Context()); rc != nil {
		return rc.RoutePattern()
	}
	return ""
}
