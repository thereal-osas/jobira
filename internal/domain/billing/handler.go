package billing

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) CreateCheckoutSession(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req CreateCheckoutSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	session, err := h.service.CreateCheckoutSession(r.Context(), currentUser.UserID, req)
	if errors.Is(err, ErrIncompatibleSubscriptionFamily) {
		response.Error(w, http.StatusForbidden, "subscription is not available for this account family")
		return
	}
	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrPlanNotFound) {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}

	if errors.Is(err, ErrStripePriceMissing) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrCheckoutSessionError) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrCustomerCreationInProgress) {
		response.Error(
			w,
			http.StatusConflict,
			"Billing setup is already in progress. Please try again shortly.",
		)
		return
	}

	if errors.Is(err, ErrCustomerReconciliationRequired) {
		response.Error(
			w,
			http.StatusServiceUnavailable,
			"Billing setup needs verification. Please contact support.",
		)
		return
	}

	if errors.Is(err, ErrCustomerConflict) {
		response.Error(
			w,
			http.StatusConflict,
			"Billing account verification failed. Please contact support.",
		)
		return
	}

	if err != nil {
		response.Error(
			w,
			http.StatusInternalServerError,
			"Unable to create checkout session. Please try again later.",
		)
		return
	}

	response.JSON(w, http.StatusOK, session)
}

func (h *Handler) CreateBillingPortalSession(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	portalSession, err := h.service.CreateBillingPortalSession(r.Context(), currentUser.UserID)
	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrCustomerNotFound) {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}

	if errors.Is(err, ErrPortalSessionError) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, "Unable to complete billing request. Please try again later.")
		return
	}

	response.JSON(w, http.StatusOK, portalSession)
}

const maxStripeWebhookBodyBytes int64 = 1 << 20

func (h *Handler) StripeWebhook(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(
		w,
		r.Body,
		maxStripeWebhookBodyBytes,
	)
	defer r.Body.Close()

	payload, err := io.ReadAll(r.Body)
	if err != nil {
		var sizeErr *http.MaxBytesError

		if errors.As(err, &sizeErr) {
			response.Error(
				w,
				http.StatusRequestEntityTooLarge,
				"webhook body too large",
			)
			return
		}

		response.Error(
			w,
			http.StatusBadRequest,
			"invalid webhook body",
		)
		return
	}

	signatureHeader := r.Header.Get("Stripe-Signature")

	if err := h.service.HandleWebhook(
		r.Context(),
		payload,
		signatureHeader,
	); err != nil {
		log.Printf("STRIPE WEBHOOK ERROR: %v", err)

		if errors.Is(err, ErrWebhookInvalid) ||
			errors.Is(err, ErrInvalidInput) {
			response.Error(
				w,
				http.StatusBadRequest,
				"invalid webhook event",
			)
			return
		}

		response.Error(
			w,
			http.StatusInternalServerError,
			"webhook processing failed",
		)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{
		"message": "webhook received",
	})
}

func (h *Handler) ValidatePromoCode(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req ValidatePromoCodeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	promo, err := h.service.ValidatePromoCode(r.Context(), currentUser.UserID, req)
	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrPromoCodeNotFound) {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}

	if errors.Is(err, ErrPromoCodeInvalid) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, "Unable to complete billing request. Please try again later.")
		return
	}

	response.JSON(w, http.StatusOK, promo)
}
