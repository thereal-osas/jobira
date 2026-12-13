package jobs

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func protectedUpdateFixture() *Job {
	return &Job{
		ID:          42,
		ClientID:    7,
		Title:       "Cleaner required",
		Description: "Domestic cleaning",
		Location:    "London",
		JobType:     "domestic",
		ListingType: "shift",
		Budget:      1500,
		Status:      StatusOpen,
		UpdatedAt: time.Now().UTC().Truncate(
			time.Microsecond,
		),
	}
}

func expectProtectedUpdate(
	mock sqlmock.Sqlmock,
	job *Job,
	expectedStatus string,
) *sqlmock.ExpectedExec {
	return mock.ExpectExec(
		`UPDATE jobs[\s\S]*AND status = \$14[\s\S]*AND updated_at = \$15[\s\S]*NOT EXISTS[\s\S]*job_posting_payments`,
	).WithArgs(
		job.Title,
		job.Description,
		job.Location,
		job.Latitude,
		job.Longitude,
		job.JobType,
		job.ListingType,
		job.Budget,
		job.Status,
		sqlmock.AnyArg(),
		job.ID,
		job.propertyIDChanged,
		job.PropertyID,
		expectedStatus,
		job.UpdatedAt,
		job.JobPurpose,
		job.RequiresRightToWork,
	)
}

func TestProtectedUpdateInputSecurity(t *testing.T) {
	tests := []string{
		"nil_context",
		"nil_job",
		"zero_id",
		"zero_version",
		"cancelled_context",
	}

	for _, name := range tests {
		t.Run(name, func(t *testing.T) {
			repo, _ := newPaidPublicationTest(t)

			ctx := context.Background()
			job := protectedUpdateFixture()
			version := job.UpdatedAt
			expected := ErrInvalidInput

			switch name {
			case "nil_context":
				ctx = nil
			case "nil_job":
				job = nil
			case "zero_id":
				job.ID = 0
			case "zero_version":
				version = time.Time{}
			case "cancelled_context":
				cancelled, cancel := context.WithCancel(ctx)
				cancel()
				ctx = cancelled
				expected = context.Canceled
			}

			err := executeProtectedUpdate(ctx, repo.db, job, StatusOpen, version)

			if !errors.Is(err, expected) {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestProtectedUpdateStatusSecurity(t *testing.T) {
	tests := []struct {
		from string
		to   string
	}{
		{StatusPendingPayment, StatusOpen},
		{StatusPendingPayment, StatusPaused},
		{StatusPendingPayment, StatusClosed},
		{StatusClosed, StatusOpen},
		{StatusOpen, StatusPendingPayment},
		{StatusPaused, StatusPendingPayment},
		{"unknown", StatusOpen},
	}

	for _, tt := range tests {
		t.Run(tt.from+"_to_"+tt.to, func(t *testing.T) {
			repo, _ := newPaidPublicationTest(t)

			job := protectedUpdateFixture()
			job.Status = tt.to

			err := executeProtectedUpdate(context.Background(), repo.db,
				job,
				tt.from,
				job.UpdatedAt,
			)

			if !errors.Is(
				err, ErrInvalidStatusTransition,
			) {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestProtectedUpdateAllowedTransitions(t *testing.T) {
	tests := []struct {
		from string
		to   string
	}{
		{StatusOpen, StatusPaused},
		{StatusPaused, StatusOpen},
		{StatusOpen, StatusClosed},
		{StatusPaused, StatusClosed},
		{StatusOpen, StatusOpen},
		{StatusPendingPayment, StatusPendingPayment},
	}

	for _, tt := range tests {
		t.Run(tt.from+"_to_"+tt.to, func(t *testing.T) {
			repo, mock := newPaidPublicationTest(t)

			job := protectedUpdateFixture()
			job.Status = tt.to

			expectProtectedUpdate(mock, job, tt.from).
				WillReturnResult(
					sqlmock.NewResult(0, 1),
				)

			err := executeProtectedUpdate(context.Background(), repo.db,
				job,
				tt.from,
				job.UpdatedAt,
			)

			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestProtectedUpdateConflictSecurity(t *testing.T) {
	tests := []string{
		"stale_version",
		"stale_status",
		"payment_category_conflict",
		"deleted_job",
		"database_failure",
		"rows_affected_failure",
	}

	for _, name := range tests {
		t.Run(name, func(t *testing.T) {
			repo, mock := newPaidPublicationTest(t)

			job := protectedUpdateFixture()
			expected := ErrConcurrentJobUpdate

			expectation := expectProtectedUpdate(
				mock, job, StatusOpen,
			)

			switch name {
			case "database_failure":
				expected = errors.New("database unavailable")
				expectation.WillReturnError(expected)

			case "rows_affected_failure":
				expected = errors.New("rows unavailable")
				expectation.WillReturnResult(
					sqlmock.NewErrorResult(expected),
				)

			default:
				expectation.WillReturnResult(
					sqlmock.NewResult(0, 0),
				)
			}

			err := executeProtectedUpdate(context.Background(), repo.db,
				job,
				StatusOpen,
				job.UpdatedAt,
			)

			if !errors.Is(err, expected) {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
