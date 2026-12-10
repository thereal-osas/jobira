package bookings

import (
	"context"
	"errors"
	"testing"
)

type mockRecurringCancellationRepository struct {
	cancelFn func(
		context.Context,
		CancelRecurringSeriesParams,
	) (*CancelRecurringSeriesResult, error)
}

func (m *mockRecurringCancellationRepository) CancelRecurringSeries(
	ctx context.Context,
	params CancelRecurringSeriesParams,
) (*CancelRecurringSeriesResult, error) {
	if m.cancelFn == nil {
		return nil, errors.New("unexpected repository call")
	}
	return m.cancelFn(ctx, params)
}

func TestCancelRecurringSuccess(t *testing.T) {
	called := false

	repo := &mockRecurringCancellationRepository{
		cancelFn: func(
			ctx context.Context,
			params CancelRecurringSeriesParams,
		) (*CancelRecurringSeriesResult, error) {
			called = true

			if params.SeriesID != 12 ||
				params.UserID != 20 ||
				params.Role != "cleaner" ||
				params.Reason != "schedule changed" {
				t.Fatalf("unexpected params: %+v", params)
			}

			return &CancelRecurringSeriesResult{
				SeriesID:          12,
				CancelledBookings: 3,
				Status:            "cancelled",
			}, nil
		},
	}

	service := &Service{}
	service.SetRecurringBookingCancellationRepository(repo)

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

	if !called {
		t.Fatal("repository was not called")
	}

	if result == nil ||
		result.SeriesID != 12 ||
		result.CancelledBookings != 3 ||
		result.Status != "cancelled" {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestCancelRecurringInvalidInput(t *testing.T) {
	repo := &mockRecurringCancellationRepository{
		cancelFn: func(
			context.Context,
			CancelRecurringSeriesParams,
		) (*CancelRecurringSeriesResult, error) {
			t.Fatal("repository must not be called")
			return nil, nil
		},
	}

	service := &Service{}
	service.SetRecurringBookingCancellationRepository(repo)

	tests := []struct {
		name     string
		seriesID uint
		userID   uint
		reason   string
	}{
		{"missing series", 0, 10, "cancel"},
		{"missing user", 1, 0, "cancel"},
		{"empty reason", 1, 10, ""},
		{"whitespace reason", 1, 10, "   "},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := service.CancelRecurring(
				context.Background(),
				tc.seriesID,
				tc.userID,
				"client",
				tc.reason,
			)

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected invalid input, got %v", err)
			}
		})
	}
}

func TestCancelRecurringMissingRepository(t *testing.T) {
	service := &Service{}

	_, err := service.CancelRecurring(
		context.Background(),
		1,
		10,
		"client",
		"cancel",
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected invalid input, got %v", err)
	}
}

func TestCancelRecurringRepositoryError(t *testing.T) {
	repo := &mockRecurringCancellationRepository{
		cancelFn: func(
			context.Context,
			CancelRecurringSeriesParams,
		) (*CancelRecurringSeriesResult, error) {
			return nil, ErrForbidden
		},
	}

	service := &Service{}
	service.SetRecurringBookingCancellationRepository(repo)

	_, err := service.CancelRecurring(
		context.Background(),
		1,
		99,
		"client",
		"cancel",
	)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected forbidden, got %v", err)
	}
}
