package bookings

import (
	"context"
	"errors"

	"github.com/rodrigueghenda/jobira/internal/domain/propertyprofiles"
)

type BookingPropertyAuthorizer interface {
	GetByID(
		ctx context.Context,
		requesterID uint,
		propertyID uint,
	) (*propertyprofiles.Property, error)
}

type BookingJobAttribution struct {
	HiringCompanyID *uint
	PropertyID      *uint
}

func (a *CompanyAttributionAdapter) GetJobAttribution(
	ctx context.Context,
	jobID uint,
	clientID uint,
	authorizer BookingPropertyAuthorizer,
) (*BookingJobAttribution, error) {
	if jobID == 0 || clientID == 0 {
		return nil, ErrInvalidInput
	}

	job, err := a.jobs.GetByID(ctx, jobID)
	if err != nil {
		return nil, err
	}

	if job == nil {
		return nil, ErrInvalidInput
	}

	if job.ClientID != clientID {
		return nil, ErrForbidden
	}

	result := &BookingJobAttribution{}

	if job.CompanyID != nil {
		if *job.CompanyID == 0 {
			return nil, ErrInvalidInput
		}

		companyID := *job.CompanyID
		result.HiringCompanyID = &companyID
	}

	if job.PropertyID == nil {
		return result, nil
	}

	if *job.PropertyID == 0 {
		return nil, ErrInvalidInput
	}

	if authorizer == nil {
		return nil, ErrForbidden
	}

	property, err := authorizer.GetByID(
		ctx,
		clientID,
		*job.PropertyID,
	)

	if err != nil {
		if errors.Is(err, propertyprofiles.ErrInvalidInput) {
			return nil, ErrInvalidInput
		}

		if errors.Is(err, propertyprofiles.ErrForbidden) ||
			errors.Is(err, propertyprofiles.ErrPropertyNotFound) ||
			errors.Is(err, propertyprofiles.ErrPropertyInactive) {
			return nil, ErrForbidden
		}

		return nil, err
	}

	if property == nil || property.ID != *job.PropertyID || !property.IsActive {
		return nil, ErrForbidden
	}

	if !sameAttributionCompany(
		property.CompanyID,
		job.CompanyID,
	) {
		return nil, ErrForbidden
	}

	propertyID := *job.PropertyID
	result.PropertyID = &propertyID

	return result, nil
}

func sameAttributionCompany(a, b *uint) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}

	return *a == *b
}
