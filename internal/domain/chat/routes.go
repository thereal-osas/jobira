package chat

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func RegisterRoutes(
	router chi.Router,
	handler *Handler,
	authMiddleware func(http.Handler) http.Handler,
) {
	RegisterRoutesWithExistingWork(
		router, handler, authMiddleware, authMiddleware,
	)
}

func RegisterRoutesWithExistingWork(
	router chi.Router,
	handler *Handler,
	authMiddleware func(http.Handler) http.Handler,
	existingWorkAuthMiddleware func(http.Handler) http.Handler,
) {
	router.Route("/chat", func(r chi.Router) {
		r.With(authMiddleware).Post(
			"/conversations",
			handler.CreateConversation,
		)

		r.Group(func(existing chi.Router) {
			existing.Use(existingWorkAuthMiddleware)

			existing.Get(
				"/conversations",
				handler.ListConversations,
			)

			existing.Get(
				"/conversations/{conversationID}",
				handler.GetConversation,
			)

			existing.Post(
				"/conversations/{conversationID}/messages",
				handler.SendMessage,
			)

			existing.Get(
				"/conversations/{conversationID}/messages",
				handler.ListMessages,
			)

			existing.Post(
				"/conversations/{conversationID}/read",
				handler.MarkAsRead,
			)
		})
	})
}
