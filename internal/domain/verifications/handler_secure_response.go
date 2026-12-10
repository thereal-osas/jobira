package verifications

import (
	"errors"
	"net/http"

	"github.com/rodrigueghenda/jobira/internal/platform/kycstorage"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

func handleSecureVerificationCreateResult(
	w http.ResponseWriter,
	request *VerificationRequest,
	err error,
) {
	switch {
	case errors.Is(err, ErrInvalidInput),
		errors.Is(err, ErrInvalidVerificationType),
		errors.Is(err, kycstorage.ErrInvalidUploadRecord):
		response.Error(w, http.StatusBadRequest, "invalid verification submission")

	case errors.Is(err, ErrForbidden):
		response.Error(w, http.StatusForbidden, "forbidden")

	case errors.Is(err, kycstorage.ErrVerifiedUploadNotFound),
		errors.Is(err, ErrVerifiedUploadUnavailable):
		response.Error(w, http.StatusConflict, "verified upload unavailable")

	case err != nil:
		response.Error(w, http.StatusInternalServerError, "internal server error")

	default:
		response.JSON(w, http.StatusCreated, request)
	}
}
