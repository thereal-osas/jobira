package jobs

import (
	"context"
	"strings"
)

func (s *Service) authorizeJobMutationPurpose(
	ctx context.Context,
	requesterID uint,
	job *Job,
	requestedPurpose *string,
	listingType string,
	jobType string,
	propertyID *uint,
) error {
	return s.authorizeJobMutationPurposeAs(
		ctx, requesterID, job, requestedPurpose,
		listingType, jobType, propertyID, false,
	)
}

func (s *Service) authorizeJobMutationPurposeAs(
	ctx context.Context,
	requesterID uint,
	job *Job,
	requestedPurpose *string,
	listingType string,
	jobType string,
	propertyID *uint,
	administratorMutation bool,
) error {
	if ctx == nil || requesterID == 0 || job == nil {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if requestedPurpose != nil {
		proposed := strings.TrimSpace(*requestedPurpose)

		if proposed != job.JobPurpose {
			return ErrForbidden
		}
	}

	// Purpose immutability is checked above. The SQL repository
	// performs the remaining eligibility checks inside its
	// transaction using the database-verified actor.
	if administratorMutation || job.CompanyID != nil {
		if _, ok := s.repo.(*SQLRepository); ok {
			// Workspace mutations are authorized against the
			// persisted actor, membership, publishing family
			// and property inside the protected transaction.
			return nil
		}
	}

	return s.authorizeNewJobPurpose(
		ctx,
		requesterID,
		CreateJobRequest{
			CompanyID:   job.CompanyID,
			PropertyID:  propertyID,
			JobPurpose:  job.JobPurpose,
			ListingType: listingType,
			JobType:     jobType,
		},
	)
}
