package bookings

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type rateAgreementUpdateBody struct {
	ExpectedVersion int `json:"expected_version"`
	UpsertRateAgreementRequest
}

type rateAgreementApprovalBody struct {
	ExpectedVersion int `json:"expected_version"`
}

func writeRateAgreementError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput),
		errors.Is(err, ErrInvalidRateAgreement):
		response.Error(w, http.StatusBadRequest, err.Error())

	case errors.Is(err, ErrForbidden):
		response.Error(w, http.StatusForbidden, err.Error())

	case errors.Is(err, ErrBookingNotFound),
		errors.Is(err, ErrRateAgreementNotFound):
		response.Error(w, http.StatusNotFound, err.Error())

	case errors.Is(err, ErrRateAgreementConflict),
		errors.Is(err, ErrBookingConflict),
		errors.Is(err, ErrAgreementNotApproved):
		response.Error(w, http.StatusConflict, err.Error())

	default:
		response.Error(w, http.StatusInternalServerError, "internal server error")
	}
}

func decodeRateAgreementBody(r *http.Request, dst interface{}) error {
	if r.Body == nil {
		return ErrInvalidRateAgreement
	}

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dst); err != nil {
		return ErrInvalidRateAgreement
	}

	var extra interface{}
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return ErrInvalidRateAgreement
	}

	return nil
}

func (h *Handler) GetRateAgreement(
	w http.ResponseWriter,
	r *http.Request,
) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	bookingID, err := parseIDParam(r, "bookingID")
	if err != nil || bookingID == 0 {
		response.Error(w, http.StatusBadRequest, "invalid booking id")
		return
	}

	agreement, err := h.service.GetRateAgreement(
		r.Context(),
		bookingID,
		currentUser.UserID,
	)
	if err != nil {
		writeRateAgreementError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, agreement)
}

func (h *Handler) UpsertRateAgreement(
	w http.ResponseWriter,
	r *http.Request,
) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	bookingID, err := parseIDParam(r, "bookingID")
	if err != nil || bookingID == 0 {
		response.Error(w, http.StatusBadRequest, "invalid booking id")
		return
	}

	var body rateAgreementUpdateBody
	if err := decodeRateAgreementBody(r, &body); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid rate agreement request")
		return
	}

	agreement, err := h.service.UpsertRateAgreement(
		r.Context(),
		bookingID,
		currentUser.UserID,
		body.ExpectedVersion,
		body.UpsertRateAgreementRequest,
	)
	if err != nil {
		writeRateAgreementError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, agreement)
}

func (h *Handler) ApproveRateAgreement(
	w http.ResponseWriter,
	r *http.Request,
) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	bookingID, err := parseIDParam(r, "bookingID")
	if err != nil || bookingID == 0 {
		response.Error(w, http.StatusBadRequest, "invalid booking id")
		return
	}

	var body rateAgreementApprovalBody
	if err := decodeRateAgreementBody(r, &body); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid approval request")
		return
	}

	agreement, err := h.service.ApproveRateAgreement(
		r.Context(),
		bookingID,
		currentUser.UserID,
		body.ExpectedVersion,
	)
	if err != nil {
		writeRateAgreementError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, agreement)
}
