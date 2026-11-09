package profilemedia

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(
	r chi.Router,
	handler *Handler,
	authMiddleware func(http.Handler) http.Handler,
	uploadTicketHandlers ...*UploadTicketHandler,
) {
	r.Route("/profile-media", func(r chi.Router) {

		// Public cleaner/profile media.
		r.Get("/users/{userID}", handler.ListByUser)

		// Public company media.
		r.Get("/companies/{companyID}", handler.ListByCompany)

		// Authenticated personal media management.
		r.Group(func(r chi.Router) {
			r.Use(authMiddleware)

			// Media creation must go through the verified S3 finalisation flow.
			// Legacy direct-creation endpoint intentionally disabled.
			r.Get("/me", handler.ListMine)
			r.Put("/me/{mediaID}", handler.UpdateMine)
			r.Delete("/me/{mediaID}", handler.DeleteMine)

			r.Put(
				"/companies/{companyID}/{mediaID}",
				handler.UpdateForCompany,
			)

			r.Delete(
				"/companies/{companyID}/{mediaID}",
				handler.DeleteForCompany,
			)

			if len(uploadTicketHandlers) > 0 && uploadTicketHandlers[0] != nil {
				uploadTicketHandler := uploadTicketHandlers[0]

				r.Post(
					"/me/upload-ticket",
					uploadTicketHandler.CreateMine,
				)

				r.Post(
					"/companies/{companyID}/upload-ticket",
					uploadTicketHandler.CreateForCompany,
				)
			}
		})
	})
}

func RegisterUploadTicketRoutes(
	r chi.Router,
	handler *UploadTicketHandler,
	authMiddleware func(http.Handler) http.Handler,
) {
	r.Route("/profile-media", func(r chi.Router) {
		r.Use(authMiddleware)

		r.Post(
			"/me/upload-ticket",
			handler.CreateMine,
		)

		r.Post(
			"/companies/{companyID}/upload-ticket",
			handler.CreateForCompany,
		)
	})
}

func RegisterFinalizeRoutes(
	r chi.Router,
	handler *FinalizeHandler,
	authMiddleware func(http.Handler) http.Handler,
) {
	if handler == nil {
		return
	}

	r.With(authMiddleware).Post(
		"/profile-media/me/finalize",
		handler.FinalizeMine,
	)

	r.With(authMiddleware).Post(
		"/profile-media/companies/{companyID}/finalize",
		handler.FinalizeForCompany,
	)
}
