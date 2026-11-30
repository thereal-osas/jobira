package bookings

import (
	"context"
	"errors"
	"testing"

	bookingtimeline "github.com/rodrigueghenda/jobira/internal/domain/bookingtimeline"
)

type recurringTimelineEntry struct {
	BookingID  uint
	ChangedBy  uint
	FromStatus string
	ToStatus   string
	Note       string
}

type recurringTimelineMock struct {
	entries []recurringTimelineEntry
	fail    bool
}

func (m *recurringTimelineMock) CreateHistory(
	ctx context.Context,
	bookingID uint,
	changedBy uint,
	fromStatus string,
	toStatus string,
	note string,
) error {
	if m.fail {
		return errors.New("timeline unavailable")
	}

	m.entries = append(m.entries, recurringTimelineEntry{
		BookingID:  bookingID,
		ChangedBy:  changedBy,
		FromStatus: fromStatus,
		ToStatus:   toStatus,
		Note:       note,
	})

	return nil
}

func (m *recurringTimelineMock) ListByBookingID(
	ctx context.Context,
	bookingID uint,
) ([]bookingtimeline.StatusHistory, error) {
	return nil, nil
}

func (m *recurringTimelineMock) GetBookingAccess(
	ctx context.Context,
	bookingID uint,
) (uint, uint, string, error) {
	return 0, 0, "", nil
}

func TestCancelRecurringTimelineRecordsAffectedBookings(t *testing.T) {
	timelineRepo := &recurringTimelineMock{}

	cancellationRepo := &mockRecurringCancellationRepository{
		cancelFn: func(
			ctx context.Context,
			params CancelRecurringSeriesParams,
		) (*CancelRecurringSeriesResult, error) {
			return &CancelRecurringSeriesResult{
				SeriesID:          12,
				CancelledBookings: 2,
				Status:            "cancelled",
				Occurrences: []CancelledRecurringOccurrence{
					{
						BookingID:      101,
						PreviousStatus: "pending",
					},
					{
						BookingID:      102,
						PreviousStatus: "confirmed",
					},
				},
			}, nil
		},
	}

	service := &Service{
		bookingTimeLineService: bookingtimeline.NewService(timelineRepo),
	}
	service.SetRecurringBookingCancellationRepository(cancellationRepo)

	result, err := service.CancelRecurring(
		context.Background(),
		12,
		20,
		"cleaner",
		"  schedule changed  ",
	)
	if err != nil {
		t.Fatal(err)
	}

	if result.CancelledBookings != 2 {
		t.Fatalf("expected 2 cancellations, got %d", result.CancelledBookings)
	}

	if len(timelineRepo.entries) != 2 {
		t.Fatalf("expected 2 timeline entries, got %d", len(timelineRepo.entries))
	}

	expected := []recurringTimelineEntry{
		{101, 20, "pending", "cancelled", "schedule changed"},
		{102, 20, "confirmed", "cancelled", "schedule changed"},
	}

	for i, entry := range timelineRepo.entries {
		if entry != expected[i] {
			t.Fatalf("entry %d: got %+v, expected %+v", i, entry, expected[i])
		}
	}
}

func TestCancelRecurringTimelineSkippedOnCancellationFailure(t *testing.T) {
	timelineRepo := &recurringTimelineMock{}

	cancellationRepo := &mockRecurringCancellationRepository{
		cancelFn: func(
			ctx context.Context,
			params CancelRecurringSeriesParams,
		) (*CancelRecurringSeriesResult, error) {
			return nil, ErrForbidden
		},
	}

	service := &Service{
		bookingTimeLineService: bookingtimeline.NewService(timelineRepo),
	}
	service.SetRecurringBookingCancellationRepository(cancellationRepo)

	_, err := service.CancelRecurring(
		context.Background(),
		12,
		20,
		"cleaner",
		"schedule changed",
	)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}

	if len(timelineRepo.entries) != 0 {
		t.Fatal("timeline must not be written when cancellation fails")
	}
}

func TestCancelRecurringTimelineFailureDoesNotReverseCancellation(t *testing.T) {
	timelineRepo := &recurringTimelineMock{fail: true}

	cancellationRepo := &mockRecurringCancellationRepository{
		cancelFn: func(
			ctx context.Context,
			params CancelRecurringSeriesParams,
		) (*CancelRecurringSeriesResult, error) {
			return &CancelRecurringSeriesResult{
				SeriesID:          12,
				CancelledBookings: 1,
				Status:            "cancelled",
				Occurrences: []CancelledRecurringOccurrence{
					{
						BookingID:      101,
						PreviousStatus: "confirmed",
					},
				},
			}, nil
		},
	}

	service := &Service{
		bookingTimeLineService: bookingtimeline.NewService(timelineRepo),
	}
	service.SetRecurringBookingCancellationRepository(cancellationRepo)

	result, err := service.CancelRecurring(
		context.Background(),
		12,
		20,
		"cleaner",
		"schedule changed",
	)

	if err != nil {
		t.Fatalf("committed cancellation must remain successful: %v", err)
	}

	if result == nil || result.CancelledBookings != 1 {
		t.Fatalf("unexpected cancellation result: %+v", result)
	}
}
