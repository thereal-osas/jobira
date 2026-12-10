package availability

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestService_UpdateRecurring_Success(t *testing.T) {
	var saved *RecurringAvailability

	repo := &calendarMockRepository{
		updateRecurringFn: func(_ context.Context, recurring *RecurringAvailability) error {
			saved = recurring
			return nil
		},
	}

	updated, err := NewService(repo).UpdateRecurring(
		context.Background(),
		4,
		8,
		CreateRecurringAvailabilityRequest{Weekday: 2, StartTime: " 10:30 ", EndTime: "14:00"},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if saved == nil || saved.ID != 4 || saved.CleanerID != 8 || saved.Weekday != 2 {
		t.Fatalf("unexpected record passed to repository: %+v", saved)
	}

	if updated.StartTime != "10:30" || updated.EndTime != "14:00" || updated.Status != "available" {
		t.Fatalf("expected trimmed times and default status, got %+v", updated)
	}
}

func TestService_UpdateRecurring_RejectsBadInput(t *testing.T) {
	repo := &calendarMockRepository{
		updateRecurringFn: func(context.Context, *RecurringAvailability) error {
			t.Fatal("repository must not be called for invalid input")
			return nil
		},
	}

	service := NewService(repo)

	cases := map[string]struct {
		id  uint
		req CreateRecurringAvailabilityRequest
	}{
		"missing id":     {0, CreateRecurringAvailabilityRequest{Weekday: 1, StartTime: "09:00", EndTime: "17:00"}},
		"bad weekday":    {4, CreateRecurringAvailabilityRequest{Weekday: 7, StartTime: "09:00", EndTime: "17:00"}},
		"end not after":  {4, CreateRecurringAvailabilityRequest{Weekday: 1, StartTime: "17:00", EndTime: "09:00"}},
		"unknown status": {4, CreateRecurringAvailabilityRequest{Weekday: 1, StartTime: "09:00", EndTime: "17:00", Status: "maybe"}},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := service.UpdateRecurring(context.Background(), tc.id, 8, tc.req); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestCalendarSQLRepository_UpdateRecurring(t *testing.T) {
	repo, mock := newCalendarSQLRepositoryMock(t)
	now := time.Now()

	mock.ExpectQuery("UPDATE recurring_availability").
		WithArgs(uint(4), uint(8), 2, "10:00", "12:00", "busy", sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"created_at", "updated_at"}).AddRow(now, now))

	record := &RecurringAvailability{ID: 4, CleanerID: 8, Weekday: 2, StartTime: "10:00", EndTime: "12:00", Status: "busy"}
	if err := repo.UpdateRecurring(context.Background(), record); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !record.UpdatedAt.Equal(now) {
		t.Fatalf("expected updated_at to be scanned, got %v", record.UpdatedAt)
	}
}

func TestCalendarSQLRepository_UpdateRecurring_NotFound(t *testing.T) {
	repo, mock := newCalendarSQLRepositoryMock(t)

	mock.ExpectQuery("UPDATE recurring_availability").WillReturnError(sql.ErrNoRows)

	err := repo.UpdateRecurring(context.Background(), &RecurringAvailability{ID: 4, CleanerID: 9, Weekday: 1, StartTime: "09:00", EndTime: "10:00", Status: "available"})
	if !errors.Is(err, ErrRecurringAvailabilityNotFound) {
		t.Fatalf("expected ErrRecurringAvailabilityNotFound, got %v", err)
	}
}
