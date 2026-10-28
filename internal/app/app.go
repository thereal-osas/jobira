package app

import (
	"database/sql"
	"fmt"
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

	rateLimiter := middleware.NewRateLimiter(
		100,
		time.Minute,
	)

	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.Recover)
	r.Use(middleware.CORS(cfg.CORSAllowedOrigins))
	r.Use(rateLimiter.Middleware)

	app := &App{
		Cfg: cfg,
		DB:  db,
		R:   r,
	}

	app.registerRoutes()

	return app, nil
}
