package repeatbookings

import (
	"context"
	"errors"

	"github.com/rodrigueghenda/jobira/internal/domain/companyaccounts"
)

type CompanyAuthorizer interface {
	CanManageCompany(
		ctx context.Context,
		companyID uint,
		userID uint,
	) (bool, error)
}

func (s *Service) SetCompanyAuthorizer(
	authorizer CompanyAuthorizer,
) {
	s.companyAuthorizer = authorizer
}

func (s *Service) authorizeBookingCompany(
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

	if booking.HiringCompanyID == nil {
		return nil
	}

	companyID := *booking.HiringCompanyID

	if companyID == 0 {
		return ErrInvalidInput
	}

	if s.companyAuthorizer == nil {
		return ErrForbidden
	}

	allowed, err := s.companyAuthorizer.CanManageCompany(
		ctx,
		companyID,
		clientID,
	)

	if err != nil {
		if errors.Is(err, companyaccounts.ErrForbidden) ||
			errors.Is(err, companyaccounts.ErrMemberNotFound) ||
			errors.Is(err, companyaccounts.ErrCompanyNotFound) {
			return ErrForbidden
		}

		return err
	}

	if !allowed {
		return ErrForbidden
	}

	return nil
}
