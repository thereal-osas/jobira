package admin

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
	r.Route("/admin", func(r chi.Router) {
		r.Use(authMiddleware)
		r.Use(adminOnlyMiddleware)

		r.Get("/dashboard", handler.Dashboard)
		r.Get("/users", handler.ListUsers)
		r.Get("/jobs", handler.ListJobs)
		r.Get("/reputation/leaderboard", handler.ReputationLeaderboard)
		r.Post("/users/{userID}/suspend", handler.SuspendUser)
		r.Patch("/users/{userID}/reactivate", handler.ReactivateUser)
		r.Post("/media/{mediaID}/approve", handler.ApprovedMedia)
r.Post("/media/{mediaID}/reject", handler.RejectMedia)
	})
}
