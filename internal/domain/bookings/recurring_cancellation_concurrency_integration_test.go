package bookings

import (
	"database/sql"
	"errors"
	"sync"
	"testing"
)

func TestIntegration_RecurringCancellationVersusCompletion(t *testing.T) {
	db, ctx := setupRecurringCancellationTestDB(t)
	db.SetMaxOpenConns(4)

	recurringRepo := NewSQLRecurringBookingRepository(db)
	bookingRepo := NewSQLRepository(db)

	start := make(chan struct{})

	var wg sync.WaitGroup
	var completionErr error
	var cancellationErr error
	var cancellationResult *CancelRecurringSeriesResult

	wg.Add(2)

	go func() {
		defer wg.Done()
		<-start

		completionErr = bookingRepo.Complete(ctx, 2, "completed")
	}()

	go func() {
		defer wg.Done()
		<-start

		cancellationResult, cancellationErr =
			recurringRepo.CancelRecurringSeries(
				ctx,
				CancelRecurringSeriesParams{
					SeriesID: 1,
					UserID:   10,
					Role:     "client",
					Reason:   "recurring schedule cancelled",
				},
			)
	}()

	close(start)
	wg.Wait()

	if cancellationErr != nil {
		t.Fatalf("series cancellation failed: %v", cancellationErr)
	}

	if cancellationResult == nil ||
		cancellationResult.Status != "cancelled" {
		t.Fatalf("unexpected cancellation result: %+v", cancellationResult)
	}

	var status string
	var completedAt, cancelledAt sql.NullTime

	err := db.QueryRowContext(ctx, `
SELECT status, completed_at, cancelled_at
FROM bookings
WHERE id = 2
`).Scan(&status, &completedAt, &cancelledAt)

	if err != nil {
		t.Fatal(err)
	}

	switch status {
	case "completed":
		if completionErr != nil {
			t.Fatalf("completed booking returned error: %v", completionErr)
		}
		if !completedAt.Valid || cancelledAt.Valid {
			t.Fatal("completed booking has inconsistent timestamps")
		}

	case "cancelled":
		if !errors.Is(completionErr, ErrBookingConflict) {
			t.Fatalf(
				"expected completion conflict, got %v",
				completionErr,
			)
		}
		if !cancelledAt.Valid || completedAt.Valid {
			t.Fatal("cancelled booking has inconsistent timestamps")
		}

	default:
		t.Fatalf("unexpected final booking status %q", status)
	}

	var seriesStatus string

	if err := db.QueryRowContext(ctx, `
SELECT status
FROM booking_recurring_series
WHERE id = 1
`).Scan(&seriesStatus); err != nil {
		t.Fatal(err)
	}

	if seriesStatus != "cancelled" {
		t.Fatalf("expected cancelled series, got %q", seriesStatus)
	}

	var otherBookingStatus string

	if err := db.QueryRowContext(ctx, `
SELECT status
FROM bookings
WHERE id = 1
`).Scan(&otherBookingStatus); err != nil {
		t.Fatal(err)
	}

	if otherBookingStatus != "cancelled" {
		t.Fatalf(
			"expected other future booking cancelled, got %q",
			otherBookingStatus,
		)
	}

	expectedCancelled := 2
	if status == "completed" {
		expectedCancelled = 1
	}

	if cancellationResult.CancelledBookings != expectedCancelled {
		t.Fatalf(
			"expected %d cancelled bookings, got %d",
			expectedCancelled,
			cancellationResult.CancelledBookings,
		)
	}

	t.Logf(
		"race resolved: booking=%s, completionErr=%v, cancelled=%d",
		status,
		completionErr,
		cancellationResult.CancelledBookings,
	)
}
