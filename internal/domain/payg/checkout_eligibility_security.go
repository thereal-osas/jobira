package payg

import (
	"context"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
)

func (s *Service) authoritativePostingFee(
	ctx context.Context,
	jobID uint,
	userID uint,
	requestedJobType string,
) (*Postingfee, error) {
	if ctx == nil || jobID == 0 || userID == 0 ||
		s.jobService == nil {
		return nil, ErrInvalidInput
	}

	requestedFee, err := s.GetPostingFee(ctx, requestedJobType)
	if err != nil {
		return nil, err
	}

	job, err := s.jobService.GetByID(ctx, jobID)
	if err != nil {
		return nil, err
	}

	if job == nil || job.ID != jobID || job.ClientID != userID {
		return nil, ErrInvalidPayment
	}

	if job.Status != jobs.StatusPendingPayment {
		return nil, ErrInvalidStatus
	}

	if err := s.jobService.AuthorizePendingPaymentPurpose(ctx, userID, job); err != nil {
		return nil, err
	}

	storedFee, err := s.GetPostingFee(ctx, job.JobType)
	if err != nil {
		return nil, err
	}

	if requestedFee.JobType != storedFee.JobType {
		return nil, ErrInvalidPayment
	}

	storedFee.AmountPence = commercialPostingAmount(storedFee.AmountPence, job.JobPurpose, job.ListingType)

	return storedFee, nil
}

func validateCheckoutEligibility(
	payment *PostingPayment,
	paymentID uint,
	jobID uint,
	userID uint,
	fee *Postingfee,
) error {
	if payment == nil || fee == nil ||
		paymentID == 0 || jobID == 0 || userID == 0 {
		return ErrInvalidPayment
	}

	if payment.ID != paymentID ||
		payment.JobID != jobID ||
		payment.UserID != userID ||
		payment.JobType != fee.JobType ||
		payment.AmountPence != fee.AmountPence ||
		payment.Currency != fee.Currency ||
		payment.AmountPence <= 0 ||
		payment.Currency != "gbp" {
		return ErrInvalidPayment
	}

	if payment.Status != PaymentStatusPending {
		return ErrInvalidStatus
	}

	if payment.StripePaymentIntentID != "" {
		return ErrInvalidPaymentIntent
	}

	return nil
}
