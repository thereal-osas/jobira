package payg

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(
	r chi.Router,
	handler *Handler,
	authMiddleware func(http.Handler) http.Handler,
) {
	r.Route("/payg", (func(r chi.Router) {
		r.Get("/fee", handler.GetPostingFee)

		r.Group(func(r chi.Router) {
			r.Use(authMiddleware)

			r.Post("/payment", handler.CreatePayment)
			r.Post("/checkout", handler.CreateCheckoutSession)
			r.Get("/payments/me", handler.ListMine)
		})
	}))
}
