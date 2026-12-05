package reputation

import (
	"github.com/go-chi/chi/v5"
	"net/http"
)

func RegisterRoutes(
	r chi.Router,
	handler *Handler, guards ...func(http.Handler) http.Handler) {
	r.Route("/reputation", func(r chi.Router) {
		r.With(guards...).Get("/leaderboard", handler.ListLeaderboard)
		r.With(guards...).Get("/leaderboard/solo", handler.ListSoloLeaderboard)
		r.Get("/{cleanerID}", handler.GetByCleanerID)
	})
}
