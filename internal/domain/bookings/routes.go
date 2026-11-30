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
	r.Route("/bookings", func(r chi.Router) {
		r.Use(authMiddleware)

		r.Post("/", handler.Create)
		r.Get("/me", handler.ListMine)

		// Recurring booking cancellation.
		r.Post("/recurring", handler.CreateRecurring)
		r.Post("/recurring/{seriesID}/cancel", handler.CancelRecurring)
		r.Get("/{bookingID}", handler.GetByID)

		// Rate agreement workflow.
		r.Get("/{bookingID}/rate-agreement", handler.GetRateAgreement)
		r.Put("/{bookingID}/rate-agreement", handler.UpsertRateAgreement)
		r.Post("/{bookingID}/rate-agreement/approve", handler.ApproveRateAgreement)

		r.Patch("/{bookingID}/confirm", handler.Confirm)
		r.Patch("/{bookingID}/start", handler.Start)
		r.Patch("/{bookingID}/complete", handler.Complete)
		r.Patch("/{bookingID}/cancel", handler.Cancel)
		r.Patch("/{bookingID}/close", handler.Close)

		// No-show workflow.
		r.Post("/{bookingID}/no-show", handler.ReportNoShow)
		r.Post("/{bookingID}/no-show/respond", handler.RespondToNoShow)
		r.Patch("/{bookingID}/no-show/review", handler.ReviewNoShow)
	})
}
