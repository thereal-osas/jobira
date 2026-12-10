package jobs

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lib/pq"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func TestDeletionSecurityPaymentConstraint(t *testing.T) {
	for _, code := range []string{"23001", "23503"} {
		t.Run(code, func(t *testing.T) {
			for _, wrapped := range []bool{false, true} {
				var err error = &pq.Error{
					Code:       pq.ErrorCode(code),
					Constraint: "job_posting_payments_job_id_fkey",
				}

				if wrapped {
					err = fmt.Errorf("delete failed: %w", err)
				}

				result := classifyJobDeletionError(err)

				if !errors.Is(result, ErrJobPaymentHistoryProtected) {
					t.Fatalf("unexpected error: %v", result)
				}
			}
		})
	}
}

func TestDeletionSecurityUnrelatedErrors(t *testing.T) {
	tests := []error{
		nil,
		errors.New("database unavailable"),
		&pq.Error{
			Code:       "23503",
			Constraint: "unrelated_foreign_key",
		},
		&pq.Error{
			Code:       "23001",
			Constraint: "job_posting_payments_user_id_fkey",
		},
		&pq.Error{
			Code:       "23505",
			Constraint: "job_posting_payments_job_id_fkey",
		},
		&pq.Error{
			Code: "40001",
		},
	}

	for i, expected := range tests {
		t.Run(fmt.Sprintf("case_%d", i), func(t *testing.T) {
			if actual := classifyJobDeletionError(expected); actual != expected {
				t.Fatalf("expected %v, got %v", expected, actual)
			}
		})
	}
}

func TestDeletionSecurityRepository(t *testing.T) {
	dbFailure := errors.New("database unavailable")

	tests := []struct {
		name     string
		dbError  error
		rows     int64
		expected error
	}{
		{
			name: "restrict_violation",
			dbError: &pq.Error{
				Code:       "23001",
				Constraint: "job_posting_payments_job_id_fkey",
			},
			expected: ErrJobPaymentHistoryProtected,
		},
		{
			name: "foreign_key_violation",
			dbError: &pq.Error{
				Code:       "23503",
				Constraint: "job_posting_payments_job_id_fkey",
			},
			expected: ErrJobPaymentHistoryProtected,
		},
		{
			name: "legitimate_deletion",
			rows: 1,
		},
		{
			name:     "missing_job",
			rows:     0,
			expected: ErrJobNotFound,
		},
		{
			name:     "unrelated_failure",
			dbError:  dbFailure,
			expected: dbFailure,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()

			if err != nil {
				t.Fatal(err)
			}

			defer db.Close()

			job := legacyMutationJob(42)

			mock.ExpectBegin()

			expectLegacyMutationLock(mock, job.ID).
				WillReturnRows(legacyMutationLockRows(job))

			expectLegacyActor(mock)

			expectation := mock.ExpectExec(
				`DELETE FROM jobs\s+WHERE id = \$1`,
			).WithArgs(uint(42))

			if tt.dbError != nil {
				expectation.WillReturnError(tt.dbError)
			} else {
				expectation.WillReturnResult(
					sqlmock.NewResult(0, tt.rows),
				)
			}

			if tt.expected == nil {
				mock.ExpectCommit()
			} else {
				mock.ExpectRollback()
			}

			repo := NewSQLRepository(db)
			err = repo.Delete(legacyMutationContext(), job.ID)

			if !errors.Is(err, tt.expected) {
				t.Fatalf("expected %v, got %v", tt.expected, err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

type deletionSecurityRepository struct {
	*MockRepository
	deleteErr   error
	deleteCalls int
}

func (r *deletionSecurityRepository) Delete(
	ctx context.Context,
	id uint,
) error {
	r.deleteCalls++
	return r.deleteErr
}

func TestDeletionSecurityHTTP(t *testing.T) {
	tests := []struct {
		name           string
		owner          uint
		lookupErr      error
		deleteErr      error
		expectedStatus int
		expectedCalls  int
	}{
		{
			name:           "payment_history_conflict",
			owner:          5,
			deleteErr:      ErrJobPaymentHistoryProtected,
			expectedStatus: http.StatusConflict,
			expectedCalls:  1,
		},
		{
			name:  "wrapped_payment_history_conflict",
			owner: 5,
			deleteErr: fmt.Errorf(
				"delete: %w",
				ErrJobPaymentHistoryProtected,
			),
			expectedStatus: http.StatusConflict,
			expectedCalls:  1,
		},
		{
			name:           "unauthorised_owner",
			owner:          99,
			expectedStatus: http.StatusForbidden,
			expectedCalls:  0,
		},
		{
			name:           "missing_job",
			lookupErr:      ErrJobNotFound,
			expectedStatus: http.StatusNotFound,
			expectedCalls:  0,
		},
		{
			name:           "database_failure",
			owner:          5,
			deleteErr:      errors.New("database unavailable"),
			expectedStatus: http.StatusInternalServerError,
			expectedCalls:  1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &deletionSecurityRepository{
				MockRepository: &MockRepository{
					GetByIDFunc: func(
						ctx context.Context,
						id uint,
					) (*Job, error) {
						if tt.lookupErr != nil {
							return nil, tt.lookupErr
						}

						return &Job{
							ID:       id,
							ClientID: tt.owner,
							Status:   StatusOpen,
						}, nil
					},
				},
				deleteErr: tt.deleteErr,
			}

			handler := NewHandler(NewService(repo, nil, nil))

			req := authenticatedRequestWithURLParam(
				http.MethodDelete,
				"/jobs/42",
				"",
				"id", "42",
				identity.UserIdentity{
					UserID: 5,
					Role:   "user",
				},
			)

			rec := httptest.NewRecorder()

			handler.Delete(rec, req)

			if rec.Code != tt.expectedStatus {
				t.Fatalf(
					"expected %d, got %d: %s",
					tt.expectedStatus,
					rec.Code,
					rec.Body.String(),
				)
			}

			if repo.deleteCalls != tt.expectedCalls {
				t.Fatalf(
					"expected %d deletion calls, got %d",
					tt.expectedCalls,
					repo.deleteCalls,
				)
			}
		})
	}
}
