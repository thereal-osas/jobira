package recruitment

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(
	r chi.Router,
	handler *Handler,
	authMiddleware func(http.Handler) http.Handler,
) {
	r.Route("/recruitment", func(r chi.Router) {
		r.Use(authMiddleware)
		r.Post("/applications/{applicationID}/confirm", handler.ConfirmHire)
	})
}
