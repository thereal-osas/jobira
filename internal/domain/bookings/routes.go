package bookings

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(
	r chi.Router,
	handler *Handler,
	authMiddleware func(http.Handler) http.Handler,
) {
	RegisterRoutesWithExistingWork(
		r, handler, authMiddleware, authMiddleware,
	)
}

func RegisterRoutesWithExistingWork(
	r chi.Router,
	handler *Handler,
	authMiddleware func(http.Handler) http.Handler,
	existingWorkMiddleware func(http.Handler) http.Handler,
) {
	r.Route("/bookings", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware)

			r.Post("/", handler.Create)
			r.Post("/recurring", handler.CreateRecurring)
			r.Put("/{bookingID}/rate-agreement", handler.UpsertRateAgreement)
			r.Post("/{bookingID}/rate-agreement/approve", handler.ApproveRateAgreement)
			r.Patch("/{bookingID}/confirm", handler.Confirm)
		})

		r.Group(func(r chi.Router) {
			r.Use(existingWorkMiddleware)

			r.Get("/me", handler.ListMine)
			r.Post("/recurring/{seriesID}/cancel", handler.CancelRecurring)
			r.Get("/{bookingID}", handler.GetByID)
			r.Get("/{bookingID}/rate-agreement", handler.GetRateAgreement)

			r.Patch("/{bookingID}/start", handler.Start)
			r.Patch("/{bookingID}/complete", handler.Complete)
			r.Patch("/{bookingID}/cancel", handler.Cancel)
			r.Patch("/{bookingID}/close", handler.Close)

			r.Post("/{bookingID}/no-show", handler.ReportNoShow)
			r.Post("/{bookingID}/no-show/respond", handler.RespondToNoShow)
			r.Patch("/{bookingID}/no-show/review", handler.ReviewNoShow)
		})
	})
}
