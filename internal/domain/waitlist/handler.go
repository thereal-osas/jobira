package waitlist

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Join(w http.ResponseWriter, r *http.Request) {
	var req JoinRequest

	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	status, err := h.service.Join(r.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidEmail),
			errors.Is(err, ErrInvalidRole),
			errors.Is(err, ErrInvalidPostcode):
			response.Error(w, http.StatusBadRequest, err.Error())
		default:
			log.Printf("waitlist: join failed: %v", err)
			response.Error(w, http.StatusInternalServerError, "could not join the waitlist")
		}

		return
	}

	code := http.StatusCreated
	if status.AlreadyJoined {
		code = http.StatusOK
	}

	response.JSON(w, code, status)
}

func (h *Handler) Status(w http.ResponseWriter, r *http.Request) {
	status, err := h.service.StatusByReferralCode(r.Context(), chi.URLParam(r, "code"))
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidInput):
			response.Error(w, http.StatusBadRequest, err.Error())
		case errors.Is(err, ErrNotFound):
			response.Error(w, http.StatusNotFound, err.Error())
		default:
			log.Printf("waitlist: status lookup failed: %v", err)
			response.Error(w, http.StatusInternalServerError, "could not load waitlist status")
		}

		return
	}

	response.JSON(w, http.StatusOK, status)
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()

	filters := ListFilters{
		Role:    query.Get("role"),
		Service: query.Get("service"),
		Search:  query.Get("search"),
	}

	for name, target := range map[string]*int{"limit": &filters.Limit, "offset": &filters.Offset} {
		raw := query.Get(name)
		if raw == "" {
			continue
		}

		value, err := strconv.Atoi(raw)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "invalid "+name+" value")
			return
		}

		*target = value
	}

	result, err := h.service.List(r.Context(), filters)
	if err != nil {
		if errors.Is(err, ErrInvalidRole) {
			response.Error(w, http.StatusBadRequest, err.Error())
			return
		}

		log.Printf("waitlist: list failed: %v", err)
		response.Error(w, http.StatusInternalServerError, "could not load the waitlist")

		return
	}

	response.JSON(w, http.StatusOK, result)
}

func (h *Handler) Export(w http.ResponseWriter, r *http.Request) {
	signups, err := h.service.ListAll(r.Context())
	if err != nil {
		log.Printf("waitlist: export failed: %v", err)
		response.Error(w, http.StatusInternalServerError, "could not export the waitlist")

		return
	}

	filename := "jobira-waitlist-" + time.Now().UTC().Format("2006-01-02") + ".csv"

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.WriteHeader(http.StatusOK)

	writer := csv.NewWriter(w)

	_ = writer.Write([]string{
		"id", "email", "full_name", "role", "service", "postcode_area", "source",
		"marketing_consent", "referral_code", "referred_by_id",
		"referral_count", "registered", "created_at",
	})

	for _, signup := range signups {
		referredBy := ""
		if signup.ReferredByID != nil {
			referredBy = strconv.FormatUint(uint64(*signup.ReferredByID), 10)
		}

		_ = writer.Write([]string{
			strconv.FormatUint(uint64(signup.ID), 10),
			csvSafe(signup.Email),
			csvSafe(signup.FullName),
			signup.Role,
			csvSafe(signup.Service),
			signup.Postcode,
			csvSafe(signup.Source),
			strconv.FormatBool(signup.MarketingConsent),
			signup.ReferralCode,
			referredBy,
			strconv.Itoa(signup.ReferralCount),
			strconv.FormatBool(signup.Registered),
			signup.CreatedAt.UTC().Format(time.RFC3339),
		})
	}

	writer.Flush()
}

// csvSafe stops spreadsheet apps from treating user input as a formula.
func csvSafe(value string) string {
	if value != "" && strings.ContainsAny(value[:1], "=+-@\t\r") {
		return "'" + value
	}

	return value
}

// Remove takes someone off the waitlist at their request.
func (h *Handler) Remove(w http.ResponseWriter, r *http.Request) {
	h.handleRequest(w, r, h.service.Remove)
}

// StopMarketing stops news and updates for someone, at their request.
func (h *Handler) StopMarketing(w http.ResponseWriter, r *http.Request) {
	h.handleRequest(w, r, h.service.StopMarketing)
}

func (h *Handler) handleRequest(w http.ResponseWriter, r *http.Request, apply func(context.Context, uint, uint) error) {
	admin, err := identity.FromContext(r.Context())
	if err != nil || admin.UserID == 0 {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id, err := strconv.ParseUint(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id == 0 {
		response.Error(w, http.StatusBadRequest, "invalid waitlist entry")
		return
	}

	switch err := apply(r.Context(), uint(id), admin.UserID); {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, ErrNotFound):
		response.Error(w, http.StatusNotFound, err.Error())
	default:
		log.Printf("waitlist: request for entry %d failed: %v", id, err)
		response.Error(w, http.StatusInternalServerError, "could not update the waitlist")
	}
}
