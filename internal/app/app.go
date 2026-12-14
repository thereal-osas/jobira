package app

import (
	"context"
	"database/sql"
	"fmt"
	billingdomain "github.com/rodrigueghenda/jobira/internal/domain/billing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/config"
	bookingsdomain "github.com/rodrigueghenda/jobira/internal/domain/bookings"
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

	rateLimiter := middleware.NewRateLimiter(
		100,
		time.Minute,
	)

	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.Recover)
	r.Use(jobiraCORS)
	r.Use(rateLimiter.Middleware)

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
