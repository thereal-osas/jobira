package app

import (
	"database/sql"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/config"
	bookingsdomain "github.com/rodrigueghenda/jobira/internal/domain/bookings"
	"github.com/rodrigueghenda/jobira/internal/transport/http/middleware"
)

type App struct {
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

	clientIP, err := middleware.ClientIPResolver(cfg.TrustedProxies)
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
	r.Use(middleware.CORS(cfg.CORSAllowedOrigins))
	r.Use(middleware.SplitRateLimit(isWebhook, webhookLimiter, apiLimiter))

	app := &App{
		Cfg: cfg,
		DB:  db,
		R:   r,
	}

	app.registerRoutes()

	return app, nil
}

// orDefault guards against a Config built by hand (e.g. in tests) where a
// zero limit would otherwise block every request.
func orDefault(value int, def int) int {
	if value <= 0 {
		return def
	}

	return value
}
