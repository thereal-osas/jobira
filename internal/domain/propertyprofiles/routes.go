package propertyprofiles

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(
	r chi.Router,
	handler *Handler,
	authMiddleware func(http.Handler) http.Handler,
) {
	r.Route("/properties", func(r chi.Router) {
		r.Use(authMiddleware)

		r.Post("/", handler.Create)
		r.Get("/mine", handler.ListMine)
		r.Get("/{propertyID}", handler.GetByID)
		r.Put("/{propertyID}", handler.Update)
		r.Delete("/{propertyID}", handler.Archive)
	})

	r.Route("/companies/{companyID}/properties", func(r chi.Router) {
		r.Use(authMiddleware)

		r.Get("/", handler.ListCompany)
	})
}
