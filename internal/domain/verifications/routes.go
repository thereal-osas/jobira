package verifications

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(
	r chi.Router,
	handler *Handler,
	authMiddleware func(http.Handler) http.Handler,
	reviewerMiddleware func(http.Handler) http.Handler,
) {
	r.Route("/verifications", func(r chi.Router) {
		r.Use(authMiddleware)

		r.Post("/", handler.Create)
		r.Get("/me", handler.ListMine)
		r.Get("/{requestID}", handler.GetByID)
	})

	r.Route("/companies/{companyID}/verifications", func(r chi.Router) {
		r.Use(authMiddleware)

		r.Post("/", handler.CreateCompanyVerification)
		r.Get("/", handler.ListCompanyVerifications)
	})

	r.Route("/admin/verifications", func(r chi.Router) {
		r.Use(authMiddleware)
		r.Use(reviewerMiddleware)

		r.Get("/", handler.ListAll)
		r.Get("/pending", handler.ListPending)
		r.Get("/{requestID}/document", handler.OpenDocument)
		r.Patch("/{requestID}", handler.Review)
	})
}

// RegisterKYCUploadTicketRoutes registers private upload-ticket endpoints.
// The service must be configured before this function is called.
func RegisterKYCUploadTicketRoutes(
	r chi.Router,
	handler *KYCUploadTicketHandler,
	authMiddleware func(http.Handler) http.Handler,
) {
	if handler == nil || handler.service == nil {
		return
	}

	r.Route("/verifications/uploads", func(r chi.Router) {
		r.Use(authMiddleware)
		r.Post("/ticket", handler.CreateMine)
	})

	r.Route("/companies/{companyID}/verifications/uploads", func(r chi.Router) {
		r.Use(authMiddleware)
		r.Post("/ticket", handler.CreateForCompany)
	})
}

func RegisterKYCUploadConfirmationRoutes(
	r chi.Router,
	handler *KYCUploadConfirmationHandler,
	authMiddleware func(http.Handler) http.Handler,
) {
	if handler == nil || handler.service == nil {
		return
	}

	r.With(authMiddleware).Post(
		"/verifications/uploads/confirm",
		handler.ConfirmMine,
	)

	r.With(authMiddleware).Post(
		"/companies/{companyID}/verifications/uploads/confirm",
		handler.ConfirmForCompany,
	)
}
