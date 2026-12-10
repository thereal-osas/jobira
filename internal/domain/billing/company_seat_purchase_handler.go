package billing

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"

	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

const maxCompanySeatPurchaseBodyBytes int64 = 4096

type companySeatPurchaseExecutor func(
	context.Context,
	uint,
	string,
	CompanySeatPurchaseRequest,
) (*CompanySeatPurchaseResult, error)

func (h *Handler) PurchaseCompanySeats(
	w http.ResponseWriter,
	r *http.Request,
) {
	currentUser, err := identity.FromContext(r.Context())

	if err != nil || currentUser.UserID == 0 {
		response.Error(
			w,
			http.StatusUnauthorized,
			"unauthorized",
		)
		return
	}

	executeCompanySeatPurchaseHTTP(
		w,
		r,
		currentUser.UserID,
		os.Getenv("JOBIRA_COMPANY_SEAT_PURCHASES_ENABLED") == "1",
		h.service.ExecuteCompanySeatPurchase,
	)
}

func executeCompanySeatPurchaseHTTP(
	w http.ResponseWriter,
	r *http.Request,
	userID uint,
	enabled bool,
	execute companySeatPurchaseExecutor,
) {
	if userID == 0 {
		response.Error(
			w,
			http.StatusUnauthorized,
			"unauthorized",
		)
		return
	}

	if !enabled || execute == nil {
		response.Error(
			w,
			http.StatusServiceUnavailable,
			"Additional seat purchases are not currently available.",
		)
		return
	}

	keys := r.Header.Values("Idempotency-Key")

	if len(keys) != 1 ||
		!companySeatRequestIDPattern.MatchString(keys[0]) {
		response.Error(
			w,
			http.StatusBadRequest,
			"A valid Idempotency-Key is required.",
		)
		return
	}

	r.Body = http.MaxBytesReader(
		w,
		r.Body,
		maxCompanySeatPurchaseBodyBytes,
	)

	defer r.Body.Close()

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var req CompanySeatPurchaseRequest

	if err := decoder.Decode(&req); err != nil {
		var sizeErr *http.MaxBytesError

		if errors.As(err, &sizeErr) {
			response.Error(
				w,
				http.StatusRequestEntityTooLarge,
				"request body too large",
			)
			return
		}

		response.Error(
			w,
			http.StatusBadRequest,
			"invalid request body",
		)
		return
	}

	var trailing interface{}

	if err := decoder.Decode(&trailing); err != io.EOF {
		response.Error(
			w,
			http.StatusBadRequest,
			"invalid trailing request content",
		)
		return
	}

	if req.Quantity <= 0 ||
		req.Quantity > 2147483643 {
		response.Error(
			w,
			http.StatusBadRequest,
			"invalid additional seat quantity",
		)
		return
	}

	result, err := execute(
		r.Context(),
		userID,
		keys[0],
		req,
	)

	switch {
	case errors.Is(err, ErrInvalidInput):
		response.Error(
			w,
			http.StatusBadRequest,
			"invalid purchase request",
		)
		return

	case errors.Is(err, ErrCompanySeatPurchaseForbidden):
		response.Error(
			w,
			http.StatusForbidden,
			"Additional seats are unavailable for this account.",
		)
		return

	case errors.Is(err, ErrCompanySeatPurchaseConflict):
		response.Error(
			w,
			http.StatusConflict,
			"Purchase conflicts with the current subscription or another purchase.",
		)
		return

	case err != nil:
		response.Error(
			w,
			http.StatusServiceUnavailable,
			"Purchase could not be confirmed. Retry using the same Idempotency-Key.",
		)
		return
	}

	if result == nil ||
		result.RequestID != keys[0] ||
		result.Quantity != req.Quantity ||
		result.InvoiceID == "" {
		response.Error(
			w,
			http.StatusServiceUnavailable,
			"Purchase confirmation unavailable. Retry using the same Idempotency-Key.",
		)
		return
	}

	switch result.Status {
	case "expired":
		response.JSON(w, http.StatusOK, result)
	case "paid":
		response.JSON(w, http.StatusOK, result)

	case "submitted", "payment_pending":
		response.JSON(w, http.StatusAccepted, result)

	default:
		response.Error(
			w,
			http.StatusServiceUnavailable,
			"Purchase confirmation unavailable.",
		)
	}
}
