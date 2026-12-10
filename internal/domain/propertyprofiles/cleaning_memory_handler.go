package propertyprofiles

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type CleaningMemoryHandler struct {
	repo *SQLRepository
}

func NewCleaningMemoryHandler(
	repo *SQLRepository,
) *CleaningMemoryHandler {
	return &CleaningMemoryHandler{repo: repo}
}

func cleaningMemoryError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		response.Error(w, 400, "invalid cleaning memory request")
	case errors.Is(err, ErrPropertyNotFound):
		response.Error(w, 404, "property or booking not found")
	default:
		response.Error(w, 500, "cleaning memory unavailable")
	}
}

func cleaningMemoryID(value string) (uint, error) {
	id, err := strconv.ParseUint(value, 10, strconv.IntSize)
	if err != nil || id == 0 {
		return 0, ErrInvalidInput
	}
	return uint(id), nil
}

func decodeCleaningPreferences(
	w http.ResponseWriter,
	r *http.Request,
) (CleaningPreferenceRequest, error) {
	var req CleaningPreferenceRequest

	var body struct {
		CleaningInstructions *string `json:"cleaning_instructions"`
	}

	r.Body = http.MaxBytesReader(w, r.Body, 65536)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&body); err != nil {
		return req, ErrInvalidInput
	}

	if body.CleaningInstructions == nil {
		return req, ErrInvalidInput
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		return req, ErrInvalidInput
	}

	req.CleaningInstructions = *body.CleaningInstructions

	return normalizeCleaningPreferences(req)
}

func (h *CleaningMemoryHandler) serve(
	w http.ResponseWriter,
	r *http.Request,
	action string,
) {
	w.Header().Set("Cache-Control", "no-store")

	actor, err := identity.FromContext(r.Context())

	if err != nil || actor.UserID == 0 {
		response.Error(w, 401, "unauthorized")
		return
	}

	propertyID, err := cleaningMemoryID(
		chi.URLParam(r, "propertyID"),
	)
	if err != nil {
		cleaningMemoryError(w, err)
		return
	}

	if h == nil || h.repo == nil {
		response.Error(w, 503, "cleaning memory unavailable")
		return
	}

	ctx, cancel := context.WithTimeout(
		r.Context(), 10*time.Second,
	)
	defer cancel()

	var result any

	switch action {
	case "memory":
		result, err = h.repo.GetPropertyCleaningMemory(
			ctx, actor.UserID, propertyID,
		)

	case "update":
		var req CleaningPreferenceRequest

		req, err = decodeCleaningPreferences(w, r)
		if err == nil {
			result, err = h.repo.UpdateCleaningPreferences(
				ctx, actor.UserID, propertyID, req,
			)
		}

	case "history":
		result, err = h.repo.GetPropertyCleaningHistory(
			ctx, actor.UserID, propertyID,
		)

	case "repeat":
		var bookingID uint

		bookingID, err = cleaningMemoryID(
			chi.URLParam(r, "bookingID"),
		)

		if err == nil {
			result, err = h.repo.PreparePropertyRepeatBooking(
				ctx, actor.UserID, propertyID, bookingID,
			)
		}

	default:
		err = ErrInvalidInput
	}

	if err != nil {
		cleaningMemoryError(w, err)
		return
	}

	response.JSON(w, 200, result)
}

func RegisterCleaningMemoryRoutes(
	r chi.Router,
	h *CleaningMemoryHandler,
	authMiddleware func(http.Handler) http.Handler,
) {
	r.Route("/household-cleaning-memory/{propertyID}", func(r chi.Router) {
		r.Use(authMiddleware)

		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			h.serve(w, r, "memory")
		})

		r.Put("/preferences", func(w http.ResponseWriter, r *http.Request) {
			h.serve(w, r, "update")
		})

		r.Get("/history", func(w http.ResponseWriter, r *http.Request) {
			h.serve(w, r, "history")
		})

		r.Get("/repeat/{bookingID}", func(w http.ResponseWriter, r *http.Request) {
			h.serve(w, r, "repeat")
		})
	})
}
