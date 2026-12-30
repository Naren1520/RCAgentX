// Package platform holds the API's plumbing: configuration, the database pool
// and the HTTP server lifecycle. No business logic lives here.
package platform

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"rcagentx/packages/common/config"
)

// Config is everything the API reads from the environment.
type Config struct {
	Addr           string
	DatabaseURL    string
	SupabaseURL    string
	JWTSecret      string
	WebURL         string
	AllowedOrigins []string

	// Voice is optional: without these the voice endpoint answers 503.
	LiveKitURL       string
	LiveKitKey       string
	LiveKitSecret    string
	VoiceGrantSecret string

	// Payments are optional: without these nobody can pay for a plan here.
	RazorpayKeyID         string
	RazorpayKeySecret     string
	RazorpayWebhookSecret string
	// RazorpayAPIURL is only for testing against a stand-in on this machine.
	RazorpayAPIURL string

	// The support chat is optional: without a key the Contact page shows
	// only its form.
	// The support assistant asks Gemini first, then the fallback provider,
	// then Claude, using whichever of them has a key.
	GeminiKey     string
	GeminiModel   string
	FallbackKey   string
	FallbackURL   string
	FallbackModel string
	AnthropicKey  string
	SupportModel  string
	// SupportDailyAnswers caps the answers written in 24 hours, and so the cost.
	SupportDailyAnswers int
	// SupportAPIURL is only for testing against a stand-in on this machine.
	SupportAPIURL string

	// TrustedProxies are the networks our reverse proxy connects from.
	TrustedProxies []string

	// MetricsAddr is a private address for Prometheus to scrape; empty turns it off.
	MetricsAddr string

	// RedisURL is optional: with it the cache is shared by every instance of
	// the API; without it each instance keeps its own in memory.
	RedisURL string
}

// LoadConfig reads and validates the environment.
func LoadConfig() (Config, error) {
	var r config.Reader
	cfg := Config{
		Addr:        r.Optional("API_ADDR", ":8080"),
		DatabaseURL: r.Required("DATABASE_URL"),
		SupabaseURL: r.Required("SUPABASE_URL"),
		JWTSecret:   r.Optional("SUPABASE_JWT_SECRET", ""),
		WebURL:      r.Optional("WEB_URL", "http://localhost:3000"),

		LiveKitURL:       r.Optional("LIVEKIT_URL", ""),
		LiveKitKey:       r.Optional("LIVEKIT_API_KEY", ""),
		LiveKitSecret:    r.Optional("LIVEKIT_API_SECRET", ""),
		VoiceGrantSecret: r.Optional("VOICE_GRANT_SECRET", ""),
		MetricsAddr:      r.Optional("API_METRICS_ADDR", ""),
		RedisURL:         r.Optional("REDIS_URL", ""),

		RazorpayKeyID:         r.Optional("RAZORPAY_KEY_ID", ""),
		RazorpayKeySecret:     r.Optional("RAZORPAY_KEY_SECRET", ""),
		RazorpayWebhookSecret: r.Optional("RAZORPAY_WEBHOOK_SECRET", ""),
		RazorpayAPIURL:        r.Optional("RAZORPAY_API_URL", ""),

		GeminiKey:     r.Optional("GEMINI_API_KEY", ""),
		GeminiModel:   r.Optional("GEMINI_MODEL", ""),
		FallbackKey:   r.Optional("FALLBACK_LLM_API_KEY", ""),
		FallbackURL:   r.Optional("FALLBACK_LLM_BASE_URL", ""),
		FallbackModel: r.Optional("FALLBACK_LLM_MODEL", ""),
		AnthropicKey:  r.Optional("ANTHROPIC_API_KEY", ""),
		SupportModel:  r.Optional("SUPPORT_MODEL", ""),
		SupportAPIURL: r.Optional("SUPPORT_API_URL", ""),
	}
	cfg.SupportDailyAnswers = 1000
	if v := r.Optional("SUPPORT_DAILY_ANSWERS", ""); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 1_000_000 {
			return Config{}, errors.New("SUPPORT_DAILY_ANSWERS must be a whole number of 1 or more")
		}
		cfg.SupportDailyAnswers = n
	}
	// Visitors' messages go to this address, so it may only be the model
	// provider itself or a test stand-in here.
	if u := cfg.SupportAPIURL; u != "" && !strings.HasPrefix(u, "http://localhost:") && !strings.HasPrefix(u, "http://127.0.0.1:") {
		return Config{}, errors.New("SUPPORT_API_URL may only point at a test stand-in on this machine; leave it empty to use the model provider")
	}
	// The fallback key and visitors' messages go to this address.
	if u := cfg.FallbackURL; u != "" && !strings.HasPrefix(u, "https://") {
		return Config{}, errors.New("FALLBACK_LLM_BASE_URL must start with https://")
	}
	cfg.AllowedOrigins = r.List("ALLOWED_ORIGINS", cfg.WebURL)
	if v := r.Optional("TRUSTED_PROXIES", ""); v != "" {
		cfg.TrustedProxies = strings.Split(v, ",")
	}
	// Card and bank details never pass through us, but the keys do go to this
	// address, so it may only be Razorpay itself or a test stand-in here.
	if u := cfg.RazorpayAPIURL; u != "" && !strings.HasPrefix(u, "http://localhost:") && !strings.HasPrefix(u, "http://127.0.0.1:") {
		return Config{}, errors.New("RAZORPAY_API_URL may only point at a test stand-in on this machine; leave it empty to use Razorpay")
	}
	return cfg, r.Err()
}

// OpenDB connects to Postgres and verifies the connection.
func OpenDB(ctx context.Context, url string) (*pgxpool.Pool, error) {
	poolCfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		// pgx includes the URL in parse errors; never log the password.
		return nil, errors.New("platform: DATABASE_URL is not a valid Postgres connection string")
	}
	poolCfg.MaxConns = 20
	poolCfg.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("platform: create pool: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("platform: database unreachable: %w", err)
	}
	return pool, nil
}

// Serve runs handler until ctx is cancelled, then drains in-flight requests.
func Serve(ctx context.Context, addr string, handler http.Handler) error {
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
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
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
