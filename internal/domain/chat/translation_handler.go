package chat

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
)

type TranslationHandler struct {
	service *TranslationService
}

func NewTranslationHandler(
	service *TranslationService,
) *TranslationHandler {
	return &TranslationHandler{service: service}
}

func translationHTTPError(
	w http.ResponseWriter, err error,
) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid language preference")
	case errors.Is(err, ErrForbidden):
		writeError(w, http.StatusForbidden, "access denied")
	default:
		writeError(w, http.StatusInternalServerError, "translation preference operation failed")
	}
}

func (h *TranslationHandler) GetPreference(
	w http.ResponseWriter, r *http.Request,
) {
	userID, _, err := getAuthUser(r)

	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	preference, err := h.service.GetPreference(
		r.Context(), userID,
	)

	if err != nil {
		translationHTTPError(w, err)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, preference)
}

func (h *TranslationHandler) SavePreference(
	w http.ResponseWriter, r *http.Request,
) {
	userID, _, err := getAuthUser(r)

	if err != nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var request struct {
		PreferredLanguage    string `json:"preferred_language"`
		AutomaticTranslation *bool  `json:"automatic_translation"`
	}

	r.Body = http.MaxBytesReader(w, r.Body, 4096)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if err := decoder.Decode(new(interface{})); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if request.AutomaticTranslation == nil {
		writeError(w, http.StatusBadRequest, "automatic_translation is required")
		return
	}

	preference, err := h.service.SavePreference(
		r.Context(), userID,
		LanguagePreference{
			PreferredLanguage:    request.PreferredLanguage,
			AutomaticTranslation: *request.AutomaticTranslation,
		},
	)

	if err != nil {
		translationHTTPError(w, err)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, preference)
}

func RegisterTranslationRoutes(
	router chi.Router,
	handler *TranslationHandler,
	authMiddleware func(http.Handler) http.Handler,
) {
	router.Route("/chat-language", func(r chi.Router) {
		r.Use(authMiddleware)
		r.Get("/me", handler.GetPreference)
		r.Put("/me", handler.SavePreference)
	})
}
