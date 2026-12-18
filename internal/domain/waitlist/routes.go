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
		// A POST, not a DELETE: admin DELETE requests are refused across the
		// API. This is the one exception, for people who ask to leave the list,
		// and each use is recorded in the admin audit log.
		r.Post("/{id}/remove", handler.Remove)
		r.Post("/{id}/stop-marketing", handler.StopMarketing)
	})
}
