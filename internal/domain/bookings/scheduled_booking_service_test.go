package bookings

import (
	"context"
	"testing"
	"time"
)

func TestService_Create_ScheduledForwardsBuffer(t *testing.T) {
	scheduledCalls := 0

	repo := &mockRepository{
		createFn: func(ctx context.Context, booking *Booking) error {
			t.Fatal("ordinary Create must not be called for scheduled bookings")
			return nil
		},
		createScheduledFn: func(
			ctx context.Context,
			booking *Booking,
			bufferMinutes int,
		) error {
			scheduledCalls++

			if bufferMinutes != 30 {
				t.Fatalf("expected 30-minute buffer, got %d", bufferMinutes)
			}

			if booking.CleanerID != 30 {
				t.Fatalf("expected cleaner 30, got %d", booking.CleanerID)
			}

			if booking.Status != "pending" {
				t.Fatalf("expected pending status, got %s", booking.Status)
			}

			if booking.ScheduledAt == nil || booking.ScheduledEndAt == nil {
				t.Fatal("expected scheduled start and end")
			}

			booking.ID = 99
			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)
	service.SetCompanyAttribution(&mockBookingCompanyAttribution{})

	service.SetAvailabilityChecker(&mockRecurringAvailabilityChecker{
		bufferFn: func(ctx context.Context, cleanerID uint) (int, error) {
			if cleanerID != 30 {
				t.Fatalf("expected cleaner 30, got %d", cleanerID)
			}
			return 30, nil
		},
	})

	startAt := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Second)
	endAt := startAt.Add(2 * time.Hour)

	booking, err := service.Create(
		context.Background(),
		5,
		CreateBookingRequest{
			JobID:          10,
			CleanerID:      30,
			ScheduledAt:    startAt.Format(time.RFC3339),
			ScheduledEndAt: endAt.Format(time.RFC3339),
		},
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if booking == nil || booking.ID != 99 {
		t.Fatalf("expected booking ID 99, got %+v", booking)
	}

	if scheduledCalls != 1 {
		t.Fatalf("expected one scheduled creation, got %d", scheduledCalls)
	}
}
