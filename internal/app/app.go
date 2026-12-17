package app

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	billingdomain "github.com/rodrigueghenda/jobira/internal/domain/billing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/config"
	bookingsdomain "github.com/rodrigueghenda/jobira/internal/domain/bookings"
	jwtsecurity "github.com/rodrigueghenda/jobira/internal/security/jwt"
	"github.com/rodrigueghenda/jobira/internal/transport/http/middleware"
)

type App struct {
	billingService  *billingdomain.Service
	Cfg             config.Config
	DB              *sql.DB
	R               *chi.Mux
	bookingsService *bookingsdomain.Service
}

func New(cfg config.Config, db *sql.DB) (*App, error) {
	if db == nil {
		return nil, fmt.Errorf("database is required")
	}

	r := chi.NewRouter()

	clientIP, err := middleware.ClientIPResolver(cfg.TrustedProxies, cfg.ClientIPHeader)
	if err != nil {
		return nil, fmt.Errorf("TRUSTED_PROXIES: %w", err)
	}

	// The Stripe webhook gets its own allowance so retries during an
	// incident never compete with (or lock out) real users.
	apiLimiter := middleware.NewRateLimiterWithKey(orDefault(cfg.RateLimitPerMinute, 100), time.Minute, clientIP)
	webhookLimiter := middleware.NewRateLimiterWithKey(orDefault(cfg.WebhookRateLimitPerMinute, 300), time.Minute, clientIP)
	isWebhook := func(r *http.Request) bool { return r.URL.Path == "/stripe/webhook" }

	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.HideServerErrors)
	r.Use(middleware.Recover)
	r.Use(corsWithOrigins(cfg.CORSAllowedOrigins))
	r.Use(middleware.SplitRateLimit(isWebhook, webhookLimiter, apiLimiter))

	// Before launch only the waitlist, sign-in and admin are open (LAUNCH_MODE).
	launchGate := middleware.NewLaunchGate(
		cfg.LaunchMode == config.LaunchModeWaitlist,
		jwtsecurity.NewIssuer(cfg.JWTSecret),
		cfg.TeamEmails,
	)
	r.Use(launchGate.Middleware)
	r.Get("/launch", launchGate.LaunchStatus)

	app := &App{
		Cfg: cfg,
		DB:  db,
		R:   r,
	}

	app.registerRoutes()

	return app, nil
}

func (a *App) StartCommercialRecoveryWorker(
	ctx context.Context,
) <-chan struct{} {
	if a == nil || a.billingService == nil {
		done := make(chan struct{})
		close(done)
		return done
	}

	return a.billingService.StartCommercialRecoveryWorker(ctx)
}

// orDefault guards against a Config built by hand (e.g. in tests) where a
// zero limit would otherwise block every request.
func orDefault(value int, def int) int {
	if value <= 0 {
		return def
	}

	return value
}
