package payg

import (
	"context"
	"strconv"
	"strings"

	"github.com/stripe/stripe-go/v86"
)

func validatePaymentEvidence(
	payment *PostingPayment,
	session *stripe.CheckoutSession,
) error {
	if payment == nil || session == nil {
		return ErrInvalidPayment
	}

	if payment.ID == 0 ||
		payment.JobID == 0 ||
		payment.UserID == 0 ||
		payment.AmountPence <= 0 {
		return ErrInvalidPayment
	}

	if strings.TrimSpace(session.ID) == "" ||
		payment.StripeCheckoutSessionID != session.ID {
		return ErrInvalidStripeSession
	}

	if string(session.Mode) != "payment" ||
		string(session.Status) != "complete" ||
		string(session.PaymentStatus) != "paid" {
		return ErrInvalidStatus
	}

	if session.Metadata["payment_type"] != "job_posting" ||
		session.Metadata["payment_id"] != strconv.FormatUint(uint64(payment.ID), 10) ||
		session.Metadata["job_id"] != strconv.FormatUint(uint64(payment.JobID), 10) ||
		session.Metadata["user_id"] != strconv.FormatUint(uint64(payment.UserID), 10) ||
		session.Metadata["job_type"] != payment.JobType {
		return ErrInvalidPayment
	}

	if session.ClientReferenceID != strconv.FormatUint(uint64(payment.JobID), 10) {
		return ErrInvalidPayment
	}

	if payment.Currency != "gbp" ||
		string(session.Currency) != payment.Currency ||
		session.AmountTotal != int64(payment.AmountPence) {
		return ErrInvalidPayment
	}

	if session.PaymentIntent == nil ||
		strings.TrimSpace(session.PaymentIntent.ID) == "" {
		return ErrInvalidPaymentIntent
	}

	if payment.StripePaymentIntentID != "" &&
		payment.StripePaymentIntentID != session.PaymentIntent.ID {
		return ErrInvalidPaymentIntent
	}

	switch payment.Status {
	case PaymentStatusPending:
		return nil

	case PaymentStatusPaid:
		if payment.StripePaymentIntentID != session.PaymentIntent.ID {
			return ErrInvalidPaymentIntent
		}

		return nil

	default:
		return ErrInvalidStatus
	}
}

func (s *Service) ValidateCheckoutPayment(
	ctx context.Context,
	session *stripe.CheckoutSession,
) (*PostingPayment, error) {
	if ctx == nil || s.repo == nil || session == nil {
		return nil, ErrInvalidInput
	}

	if strings.TrimSpace(session.ID) == "" {
		return nil, ErrInvalidStripeSession
	}

	payment, err := s.repo.GetByCheckoutSessionID(
		ctx,
		session.ID,
	)

	if err != nil {
		return nil, err
	}

	if err := validatePaymentEvidence(payment, session); err != nil {
		return nil, err
	}

	return payment, nil
}
