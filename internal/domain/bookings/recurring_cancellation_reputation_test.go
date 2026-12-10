package bookings

import (
	"context"
	"errors"
	"testing"
)

func TestCancelRecurringCleanerRefreshesReputationOnce(t *testing.T) {
	refreshCount := 0

	repo := &mockRecurringCancellationRepository{
		cancelFn: func(
			ctx context.Context,
			params CancelRecurringSeriesParams,
		) (*CancelRecurringSeriesResult, error) {
			return &CancelRecurringSeriesResult{
				SeriesID:          12,
				ClientID:          10,
				CleanerID:         20,
				CancelledBookings: 3,
				Status:            "cancelled",
			}, nil
		},
	}

	service := &Service{}
	service.SetRecurringBookingCancellationRepository(repo)

	service.SetReputationRefresher(
		func(ctx context.Context, cleanerID uint) error {
			refreshCount++

			if cleanerID != 20 {
				t.Fatalf("unexpected cleaner ID: %d", cleanerID)
			}

			return nil
		},
	)

	_, err := service.CancelRecurring(
		context.Background(),
		12,
		20,
		"cleaner",
		"schedule changed",
	)
	if err != nil {
		t.Fatal(err)
	}

	if refreshCount != 1 {
		t.Fatalf("expected one reputation refresh, got %d", refreshCount)
	}
}

func TestCancelRecurringClientDoesNotRefreshCleanerReputation(t *testing.T) {
	refreshCount := 0

	repo := &mockRecurringCancellationRepository{
		cancelFn: func(
			ctx context.Context,
			params CancelRecurringSeriesParams,
		) (*CancelRecurringSeriesResult, error) {
			return &CancelRecurringSeriesResult{
				SeriesID:          12,
				ClientID:          10,
				CleanerID:         20,
				CancelledBookings: 2,
				Status:            "cancelled",
			}, nil
		},
	}

	service := &Service{}
	service.SetRecurringBookingCancellationRepository(repo)

	service.SetReputationRefresher(
		func(ctx context.Context, cleanerID uint) error {
			refreshCount++
			return nil
		},
	)

	_, err := service.CancelRecurring(
		context.Background(),
		12,
		10,
		"client",
		"no longer needed",
	)
	if err != nil {
		t.Fatal(err)
	}

	if refreshCount != 0 {
		t.Fatalf("client cancellation triggered %d reputation refreshes", refreshCount)
	}
}

func TestCancelRecurringNoAppointmentsSkipsReputation(t *testing.T) {
	refreshCount := 0

	repo := &mockRecurringCancellationRepository{
		cancelFn: func(
			ctx context.Context,
			params CancelRecurringSeriesParams,
		) (*CancelRecurringSeriesResult, error) {
			return &CancelRecurringSeriesResult{
				SeriesID:          12,
				ClientID:          10,
				CleanerID:         20,
				CancelledBookings: 0,
				Status:            "cancelled",
			}, nil
		},
	}

	service := &Service{}
	service.SetRecurringBookingCancellationRepository(repo)

	service.SetReputationRefresher(
		func(ctx context.Context, cleanerID uint) error {
			refreshCount++
			return nil
		},
	)

	_, err := service.CancelRecurring(
		context.Background(),
		12,
		20,
		"cleaner",
		"schedule changed",
	)
	if err != nil {
		t.Fatal(err)
	}

	if refreshCount != 0 {
		t.Fatalf("expected no reputation refresh, got %d", refreshCount)
	}
}

func TestCancelRecurringReputationFailureDoesNotReverseCancellation(t *testing.T) {
	repo := &mockRecurringCancellationRepository{
		cancelFn: func(
			ctx context.Context,
			params CancelRecurringSeriesParams,
		) (*CancelRecurringSeriesResult, error) {
			return &CancelRecurringSeriesResult{
				SeriesID:          12,
				ClientID:          10,
				CleanerID:         20,
				CancelledBookings: 1,
				Status:            "cancelled",
			}, nil
		},
	}

	service := &Service{}
	service.SetRecurringBookingCancellationRepository(repo)

	service.SetReputationRefresher(
		func(ctx context.Context, cleanerID uint) error {
			return errors.New("reputation unavailable")
		},
	)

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
