package repeatbookings

import (
	"context"
	"errors"

	"github.com/rodrigueghenda/jobira/internal/domain/propertyprofiles"
)

type PropertyAuthorizer interface {
	GetByID(
		ctx context.Context,
		requesterID uint,
		propertyID uint,
	) (*propertyprofiles.Property, error)
}

func (s *Service) SetPropertyAuthorizer(
	authorizer PropertyAuthorizer,
) {
	s.propertyAuthorizer = authorizer
}

func (s *Service) authorizeBookingProperty(
	ctx context.Context,
	clientID uint,
	booking *BookingSnapshot,
) error {
	if booking == nil || clientID == 0 {
		return ErrInvalidInput
	}

	if booking.ClientID != clientID {
		return ErrForbidden
	}

	if booking.HiringCompanyID != nil &&
		*booking.HiringCompanyID == 0 {
		return ErrInvalidInput
	}

	if booking.PropertyID == nil {
		return nil
	}

	if *booking.PropertyID == 0 {
		return ErrInvalidInput
	}

	if s.propertyAuthorizer == nil {
		return ErrForbidden
	}

	property, err := s.propertyAuthorizer.GetByID(
		ctx,
		clientID,
		*booking.PropertyID,
	)

	if err != nil {
		if errors.Is(err, propertyprofiles.ErrInvalidInput) {
			return ErrInvalidInput
		}

		if errors.Is(err, propertyprofiles.ErrForbidden) ||
			errors.Is(err, propertyprofiles.ErrPropertyNotFound) ||
			errors.Is(err, propertyprofiles.ErrPropertyInactive) {
			return ErrForbidden
		}

		return err
	}

	if property == nil || !property.IsActive {
		return ErrForbidden
	}

	if property.ID != *booking.PropertyID {
		return ErrForbidden
	}

	if !samePropertyCompany(
		property.CompanyID,
		booking.HiringCompanyID,
	) {
		return ErrForbidden
	}

	return nil
}

func samePropertyCompany(a, b *uint) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}

	return *a == *b
}
