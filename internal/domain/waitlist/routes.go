package waitlist

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(
	r chi.Router,
	handler *Handler,
	authMiddleware func(http.Handler) http.Handler,
	adminOnlyMiddleware func(http.Handler) http.Handler,
) {
	// Public: people join before they have an account.
	r.Route("/waitlist", func(r chi.Router) {
		r.Post("/", handler.Join)
		r.Get("/{code}", handler.Status)
	})

	r.Route("/admin/waitlist", func(r chi.Router) {
		r.Use(authMiddleware)
		r.Use(adminOnlyMiddleware)

		r.Get("/", handler.List)
		r.Get("/export", handler.Export)
	})
}
