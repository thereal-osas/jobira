package applications

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

type atomicApplicationResult struct {
	affected int64
	err      error
}

func (r atomicApplicationResult) LastInsertId() (int64, error) {
	return 0, nil
}

func (r atomicApplicationResult) RowsAffected() (int64, error) {
	return r.affected, r.err
}

func validAtomicApplication() *Application {
	return &Application{
		JobID:        10,
		CleanerID:    20,
		CoverMessage: "Available for this job",
		ProposedRate: 1500,
	}
}

func allowAtomicApplication(
	context.Context,
	*sql.Tx,
	uint,
) error {
	return nil
}

func TestAtomicApplicationSecurity_InvalidInput(t *testing.T) {
	repo := &SQLRepository{}

	cases := []struct {
		name        string
		application *Application
	}{
		{"nil_application", nil},
		{"missing_job", &Application{
			CleanerID:    20,
			CoverMessage: "Available",
		}},
		{"missing_cleaner", &Application{
			JobID:        10,
			CoverMessage: "Available",
		}},
		{"blank_message", &Application{
			JobID:        10,
			CleanerID:    20,
			CoverMessage: "   ",
		}},
		{"negative_rate", &Application{
			JobID:        10,
			CleanerID:    20,
			CoverMessage: "Available",
			ProposedRate: -1,
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := repo.CreateWithApplicationUsage(
				context.Background(),
				tc.application,
				allowAtomicApplication,
			)

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected invalid input, got %v", err)
			}
		})
	}
}

func TestAtomicApplicationSecurity_MandatoryAccess(t *testing.T) {
	repo := &SQLRepository{}

	cases := []struct {
		name    string
		rate    int
		message string
	}{
		{"normal_application", 1500, "Available"},
		{"zero_rate_application", 0, "Available"},
		{"custom_rate_application", 2500, "Available today"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			application := validAtomicApplication()
			application.ProposedRate = tc.rate
			application.CoverMessage = tc.message

			err := repo.CreateWithApplicationUsage(
				context.Background(),
				application,
				nil,
			)

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("missing access check accepted: %v", err)
			}

			if application.ID != 0 {
				t.Fatal("application unexpectedly modified")
			}
		})
	}
}

func TestAtomicApplicationSecurity_CounterResults(t *testing.T) {
	cases := []struct {
		name    string
		result  sql.Result
		allowed bool
	}{
		{"exactly_one", atomicApplicationResult{affected: 1}, true},
		{"zero_rows", atomicApplicationResult{affected: 0}, false},
		{"multiple_rows", atomicApplicationResult{affected: 2}, false},
		{"negative_rows", atomicApplicationResult{affected: -1}, false},
		{"nil_result", nil, false},
		{"driver_failure", atomicApplicationResult{
			err: errors.New("driver failure"),
		}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := requireApplicationUsageRow(tc.result)

			if (err == nil) != tc.allowed {
				t.Fatalf("allowed=%v, error=%v", tc.allowed, err)
			}
		})
	}
}

func TestAtomicApplicationSecurity_CancelledRequest(t *testing.T) {
	repo := &SQLRepository{}

	cases := []struct {
		name string
		rate int
	}{
		{"cancelled_standard_rate", 1500},
		{"cancelled_zero_rate", 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()

			application := validAtomicApplication()
			application.ProposedRate = tc.rate

			err := repo.CreateWithApplicationUsage(
				ctx,
				application,
				allowAtomicApplication,
			)

			if !errors.Is(err, context.Canceled) {
				t.Fatalf("expected cancellation, got %v", err)
			}

			if application.ID != 0 ||
				!application.CreatedAt.IsZero() ||
				!application.UpdatedAt.IsZero() {
				t.Fatal("cancelled request modified application")
			}
		})
	}
}
