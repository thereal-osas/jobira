package jobs

import "context"

// AuthorizePendingPaymentPurpose validates the stored
// opportunity before payment creation or checkout.
func (s *Service) AuthorizePendingPaymentPurpose(
	ctx context.Context,
	requesterID uint,
	job *Job,
) error {
	if s == nil || ctx == nil || requesterID == 0 ||
		job == nil || job.ID == 0 {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if job.ClientID != requesterID ||
		job.Status != StatusPendingPayment {
		return ErrForbidden
	}

	if _, ok := s.repo.(publishingFamilyResolver); !ok {
		return ErrForbidden
	}

	return s.authorizeJobMutationPurpose(
		ctx,
		requesterID,
		job,
		nil,
		job.ListingType,
		job.JobType,
		job.PropertyID,
	)
}
