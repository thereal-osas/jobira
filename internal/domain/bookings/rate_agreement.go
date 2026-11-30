package bookings

import (
	"errors"
	"strings"
	"time"
)

const (
	RateTypeHourly = "hourly"
	RateTypeFixed  = "fixed"

	PaymentMethodCash         = "cash"
	PaymentMethodBankTransfer = "bank_transfer"
	PaymentMethodOtherDirect  = "other_direct"

	CurrencyGBP = "GBP"
)

var (
	ErrInvalidRateAgreement = errors.New("invalid booking rate agreement")
	ErrAgreementNotApproved = errors.New("booking rate agreement requires both approvals")
)

type RateAgreement struct {
	ID                uint       `json:"id"`
	BookingID         uint       `json:"booking_id"`
	AmountPence       int64      `json:"amount_pence"`
	Currency          string     `json:"currency"`
	RateType          string     `json:"rate_type"`
	PaymentMethod     string     `json:"payment_method"`
	Version           int        `json:"version"`
	ClientApprovedAt  *time.Time `json:"client_approved_at,omitempty"`
	CleanerApprovedAt *time.Time `json:"cleaner_approved_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

type UpsertRateAgreementRequest struct {
	AmountPence   int64  `json:"amount_pence"`
	Currency      string `json:"currency"`
	RateType      string `json:"rate_type"`
	PaymentMethod string `json:"payment_method"`
}

func (r *UpsertRateAgreementRequest) NormalizeAndValidate() error {
	r.Currency = strings.ToUpper(strings.TrimSpace(r.Currency))
	r.RateType = strings.ToLower(strings.TrimSpace(r.RateType))
	r.PaymentMethod = strings.ToLower(strings.TrimSpace(r.PaymentMethod))

	if r.Currency == "" {
		r.Currency = CurrencyGBP
	}

	if r.AmountPence <= 0 || r.Currency != CurrencyGBP {
		return ErrInvalidRateAgreement
	}

	if r.RateType != RateTypeHourly &&
		r.RateType != RateTypeFixed {
		return ErrInvalidRateAgreement
	}

	switch r.PaymentMethod {
	case PaymentMethodCash,
		PaymentMethodBankTransfer,
		PaymentMethodOtherDirect:
		return nil
	default:
		return ErrInvalidRateAgreement
	}
}

func (a RateAgreement) IsFullyApproved() bool {
	return a.ClientApprovedAt != nil &&
		a.CleanerApprovedAt != nil
}
