package health

import "github.com/go-chi/chi/v5"

func RegisterRoutes(r chi.Router, handler *Handler) {
	r.Get("/health", handler.HealthCheck)
}

func RegisterReadinessRoutes(r chi.Router, handler *ReadinessHandler) {
	r.Get("/ready", handler.Ready)
}
