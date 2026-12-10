package bookings

import (
	"context"
	"errors"

	"github.com/rodrigueghenda/jobira/internal/domain/companyaccounts"
)

type HiringCompanyAuthorizer interface {
	CanManageCompany(
		ctx context.Context,
		companyID uint,
		userID uint,
	) (bool, error)
}

func (s *Service) SetHiringCompanyAuthorizer(
	authorizer HiringCompanyAuthorizer,
) {
	s.hiringCompanyAuthorizer = authorizer
}

func (s *Service) authorizeHiringCompany(
	ctx context.Context,
	clientID uint,
	companyID *uint,
) error {
	if clientID == 0 {
		return ErrInvalidInput
	}

	if companyID == nil {
		return nil
	}

	if *companyID == 0 {
		return ErrInvalidInput
	}

	if s.hiringCompanyAuthorizer == nil {
		return ErrForbidden
	}

	allowed, err := s.hiringCompanyAuthorizer.CanManageCompany(
		ctx,
		*companyID,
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
