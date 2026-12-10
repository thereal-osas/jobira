package bookings

import (
	"context"
	"fmt"
	"log"
	"strings"
)

// SetRecurringBookingCancellationRepository configures atomic
// recurring-series cancellation.
func (s *Service) SetRecurringBookingCancellationRepository(
	repo RecurringBookingCancellationRepository,
) {
	s.recurringCancellationRepo = repo
}

// CancelRecurring cancels eligible future appointments in a series.
// The caller must supply an authenticated user ID and trusted role.
func (s *Service) CancelRecurring(
	ctx context.Context,
	seriesID uint,
	userID uint,
	role string,
	reason string,
) (*CancelRecurringSeriesResult, error) {
	reason = strings.TrimSpace(reason)

	if seriesID == 0 || userID == 0 || reason == "" {
		return nil, ErrInvalidInput
	}

	if s.recurringCancellationRepo == nil {
		return nil, ErrInvalidInput
	}

	result, err := s.recurringCancellationRepo.CancelRecurringSeries(
		ctx,
		CancelRecurringSeriesParams{
			SeriesID: seriesID,
			UserID:   userID,
			Role:     role,
			Reason:   reason,
		},
	)
	if err != nil {
		return nil, err
	}

	if result == nil {
		return nil, ErrInvalidInput
	}

	if s.bookingTimeLineService != nil {
		for _, occurrence := range result.Occurrences {
			if err := s.bookingTimeLineService.Record(
				ctx,
				occurrence.BookingID,
				userID,
				occurrence.PreviousStatus,
				"cancelled",
				reason,
			); err != nil {
				log.Printf(
					"Recurring cancellation timeline failed: series=%d booking=%d error=%v",
					seriesID,
					occurrence.BookingID,
					err,
				)
			}
		}
	}
	if result.CancelledBookings > 0 {
		if userID == result.CleanerID &&
			s.reputationRefresher != nil {
			if err := s.reputationRefresher(
				ctx,
				result.CleanerID,
			); err != nil {
				log.Printf(
					"Recurring cancellation reputation refresh failed: series=%d cleaner=%d error=%v",
					seriesID,
					result.CleanerID,
					err,
				)
			}
		}

		message := fmt.Sprintf(
			"%d upcoming booking(s) in your recurring series were cancelled. Reason: %s",
			result.CancelledBookings,
			reason,
		)

		if result.ClientID != userID {
			s.sendBookingNotification(
				ctx,
				result.ClientID,
				"Recurring bookings cancelled",
				message,
			)
		}

		if result.CleanerID != userID &&
			result.CleanerID != result.ClientID {
			s.sendBookingNotification(
				ctx,
				result.CleanerID,
				"Recurring bookings cancelled",
				message,
			)
		}
	}

	return result, nil
}
