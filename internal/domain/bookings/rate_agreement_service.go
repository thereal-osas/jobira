package bookings

import (
	"context"
	"errors"
)

func (s *Service) rateAgreementBooking(
	ctx context.Context,
	bookingID uint,
	userID uint,
) (*Booking, error) {
	if bookingID == 0 || userID == 0 {
		return nil, ErrInvalidInput
	}

	booking, err := s.repo.GetByID(ctx, bookingID)
	if err != nil {
		return nil, err
	}

	if booking.ClientID != userID &&
		booking.CleanerID != userID {
		return nil, ErrForbidden
	}

	if booking.ClientID == booking.CleanerID {
		return nil, ErrRateAgreementConflict
	}

	return booking, nil
}

func (s *Service) GetRateAgreement(
	ctx context.Context,
	bookingID uint,
	userID uint,
) (*RateAgreement, error) {
	if s.rateAgreementRepo == nil {
		return nil, errors.New("rate agreement repository not configured")
	}

	if _, err := s.rateAgreementBooking(
		ctx, bookingID, userID,
	); err != nil {
		return nil, err
	}

	return s.rateAgreementRepo.GetByBookingID(ctx, bookingID)
}

func (s *Service) UpsertRateAgreement(
	ctx context.Context,
	bookingID uint,
	userID uint,
	expectedVersion int,
	req UpsertRateAgreementRequest,
) (*RateAgreement, error) {
	if s.rateAgreementRepo == nil {
		return nil, errors.New("rate agreement repository not configured")
	}

	booking, err := s.rateAgreementBooking(
		ctx, bookingID, userID,
	)
	if err != nil {
		return nil, err
	}

	if booking.Status != "pending" {
		return nil, ErrRateAgreementConflict
	}

	if expectedVersion < 0 {
		return nil, ErrInvalidRateAgreement
	}

	if err := req.NormalizeAndValidate(); err != nil {
		return nil, err
	}

	return s.rateAgreementRepo.Upsert(
		ctx,
		bookingID,
		userID,
		expectedVersion,
		req,
	)
}

func (s *Service) ApproveRateAgreement(
	ctx context.Context,
	bookingID uint,
	userID uint,
	expectedVersion int,
) (*RateAgreement, error) {
	if s.rateAgreementRepo == nil {
		return nil, errors.New("rate agreement repository not configured")
	}

	booking, err := s.rateAgreementBooking(
		ctx, bookingID, userID,
	)
	if err != nil {
		return nil, err
	}

	if booking.Status != "pending" {
		return nil, ErrRateAgreementConflict
	}

	if expectedVersion <= 0 {
		return nil, ErrInvalidRateAgreement
	}

	return s.rateAgreementRepo.Approve(
		ctx,
		bookingID,
		userID,
		expectedVersion,
	)
}
