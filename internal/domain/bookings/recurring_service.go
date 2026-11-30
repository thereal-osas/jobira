package bookings

import (
	"context"
	"time"
)

// SetRecurringBookingRepository connects recurring booking persistence
// to the existing booking service.
func (s *Service) SetRecurringBookingRepository(
	repo RecurringBookingRepository,
) {
	s.recurringBookingRepo = repo
}

// CreateRecurring creates a series of pending booking requests.
// All appointments must satisfy the cleaner's availability rules.
func (s *Service) CreateRecurring(
	ctx context.Context,
	clientID uint,
	req CreateRecurringBookingRequest,
) (*RecurringBookingSeriesResponse, error) {
	if clientID == 0 ||
		req.JobID == 0 ||
		req.CleanerID == 0 ||
		s.recurringBookingRepo == nil ||
		s.companyAttribution == nil ||
		s.availabilityChecker == nil {
		return nil, ErrInvalidInput
	}

	// Generate all appointment times on the server.
	slots, err := GenerateRecurringSchedule(req)
	if err != nil {
		return nil, err
	}

	// Confirm the job belongs to this client or their authorised company.
	attribution, err := s.companyAttribution.GetJobAttribution(
		ctx,
		req.JobID,
		clientID,
		s.bookingPropertyAuthorizer,
	)
	if err != nil {
		return nil, err
	}
	if attribution == nil {
		return nil, ErrInvalidInput
	}

	if err := s.authorizeHiringCompany(
		ctx,
		clientID,
		attribution.HiringCompanyID,
	); err != nil {
		return nil, err
	}

	bufferMinutes, err := s.availabilityChecker.BookingBufferMinutes(
		ctx,
		req.CleanerID,
	)
	if err != nil {
		return nil, err
	}

	if bufferMinutes < 0 {
		return nil, ErrInvalidInput
	}

	buffer := time.Duration(bufferMinutes) * time.Minute

	// Validate every appointment before attempting persistence.
	for _, slot := range slots {
		if err := s.availabilityChecker.ValidateBookingSlot(
			ctx,
			req.CleanerID,
			slot.StartAt,
			slot.EndAt,
		); err != nil {
			return nil, err
		}

		conflict, err := s.repo.HasScheduleConflict(
			ctx,
			req.CleanerID,
			slot.StartAt.Add(-buffer),
			slot.EndAt.Add(buffer),
			0,
		)
		if err != nil {
			return nil, err
		}

		if conflict {
			return nil, ErrBookingConflict
		}
	}

	return s.recurringBookingRepo.CreateSeriesWithBookings(
		ctx,
		CreateRecurringSeriesParams{
			ClientID:        clientID,
			CleanerID:       req.CleanerID,
			JobID:           req.JobID,
			ApplicationID:   req.ApplicationID,
			HiringCompanyID: attribution.HiringCompanyID,
			PropertyID:      attribution.PropertyID,
			Frequency:       req.Frequency,
			Timezone:        req.Timezone,
			LocalStartTime:  req.LocalStartTime,
			DurationMinutes: req.DurationMinutes,
			StartsOn:        req.StartsOn,
			EndsOn:          req.EndsOn,
			BufferMinutes:   bufferMinutes,
			Slots:           slots,
		},
	)
}
