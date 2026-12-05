package jobs

import (
	"context"

	"github.com/rodrigueghenda/jobira/internal/domain/commercialpolicy"
)

type publishingFamilyResolver interface {
	ResolvePublishingFamily(
		context.Context,
		uint,
		*uint,
	) (string, error)
}

func (s *Service) authorizeNewJobPurpose(
	ctx context.Context,
	requesterID uint,
	req CreateJobRequest,
) error {
	if ctx == nil || requesterID == 0 {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	resolver, ok := s.repo.(publishingFamilyResolver)

	if !ok {
		return ErrForbidden
	}

	if req.JobPurpose == "" {
		return ErrInvalidInput
	}

	if req.CompanyID != nil && req.PropertyID != nil {
		if repo, ok := s.repo.(*SQLRepository); ok {
			return repo.authorizeWorkspaceCreation(
				ctx, requesterID, req,
			)
		}
	}

	family, err := resolver.ResolvePublishingFamily(
		ctx,
		requesterID,
		req.CompanyID,
	)
	if err != nil {
		return err
	}

	purpose := commercialpolicy.JobPurpose(req.JobPurpose)

	// Reject unauthorized account and category combinations
	// before accessing property information.
	if err := authorizePublishingPurpose(
		family,
		purpose,
		req.ListingType,
		req.JobType,
		"",
	); err != nil {
		return err
	}

	propertyType := ""

	if req.PropertyID != nil {
		if err := s.validateJobProperty(
			ctx,
			requesterID,
			req.CompanyID,
			req.PropertyID,
		); err != nil {
			return err
		}

		property, err := s.PropertyAuthorizer.GetByID(
			ctx,
			requesterID,
			*req.PropertyID,
		)
		if err != nil {
			return err
		}

		if property == nil ||
			!property.IsActive ||
			!sameOptionalUint(property.CompanyID, req.CompanyID) {
			return ErrForbidden
		}

		if err := authorizePropertyPurposeMatch(
			string(purpose),
			property.PropertyPurpose,
		); err != nil {
			return err
		}

		propertyType = property.PropertyType

		if propertyType == "" {
			return ErrForbidden
		}
	}

	return authorizePublishingPurpose(
		family,
		purpose,
		req.ListingType,
		req.JobType,
		propertyType,
	)
}
