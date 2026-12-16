package accountclosure

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(
	r chi.Router,
	handler *Handler,
	authMiddleware func(http.Handler) http.Handler,
) {
	r.With(authMiddleware).Post(
		"/user/closure",
		handler.RequestClosure,
	)
}
