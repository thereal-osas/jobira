package payg

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lib/pq"
)

const atomicPaymentUpdatePattern = `UPDATE job_posting_payments SET stripe_payment_intent_id = \$3, status = 'paid', updated_at = NOW\(\) WHERE id = \$1 AND stripe_checkout_session_id = \$2 AND status = 'pending' AND \( NULLIF\(BTRIM\(stripe_payment_intent_id\), ''\) IS NULL OR stripe_payment_intent_id = \$3 \) RETURNING .*`

func newAtomicPaymentRepository(
	t *testing.T,
) (*SQLRepository, sqlmock.Sqlmock) {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		db.Close()
	})

	return NewSQLRepository(db), mock
}

func atomicPaymentRows(
	sessionID string,
	intentID string,
	status string,
) *sqlmock.Rows {
	now := time.Now().UTC()

	return sqlmock.NewRows([]string{
		"id",
		"job_id",
		"user_id",
		"job_type",
		"amount_pence",
		"currency",
		"stripe_checkout_session_id",
		"stripe_payment_intent_id",
		"status",
		"created_at",
		"updated_at",
	}).AddRow(
		10,
		20,
		30,
		JobTypeDomestic,
		500,
		"gbp",
		sessionID,
		intentID,
		status,
		now,
		now,
	)
}

func TestAtomicPaymentInputProtection(t *testing.T) {
	cases := []struct {
		name    string
		ctx     context.Context
		id      uint
		session string
		intent  string
	}{
		{"nil context", nil, 10, "cs_test", "pi_test"},
		{"zero payment ID", context.Background(), 0, "cs_test", "pi_test"},
		{"empty session", context.Background(), 10, "", "pi_test"},
		{"empty intent", context.Background(), 10, "cs_test", ""},
		{"blank session", context.Background(), 10, " ", "pi_test"},
		{"blank intent", context.Background(), 10, "cs_test", " "},
		{"padded session", context.Background(), 10, " cs_test ", "pi_test"},
		{"padded intent", context.Background(), 10, "cs_test", " pi_test "},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, _ := newAtomicPaymentRepository(t)

			payment, err := repo.CompletePaymentAtomic(
				tc.ctx,
				tc.id,
				tc.session,
				tc.intent,
			)

			if payment != nil || !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected invalid input, got %v, %v", payment, err)
			}
		})
	}
}

func TestAtomicPaymentSuccessfulCompletion(t *testing.T) {
	for _, intent := range []string{
		"pi_first",
		"pi_second",
		"pi_third",
	} {
		t.Run(intent, func(t *testing.T) {
			repo, mock := newAtomicPaymentRepository(t)

			mock.ExpectQuery(
				atomicPaymentUpdatePattern,
			).WithArgs(
				uint(10),
				"cs_test",
				intent,
			).WillReturnRows(
				atomicPaymentRows(
					"cs_test",
					intent,
					PaymentStatusPaid,
				),
			)

			payment, err := repo.CompletePaymentAtomic(
				context.Background(),
				10,
				"cs_test",
				intent,
			)

			if err != nil {
				t.Fatal(err)
			}

			if payment == nil ||
				payment.ID != 10 ||
				payment.JobID != 20 ||
				payment.UserID != 30 ||
				payment.AmountPence != 500 ||
				payment.Currency != "gbp" ||
				payment.Status != PaymentStatusPaid ||
				payment.StripeCheckoutSessionID != "cs_test" ||
				payment.StripePaymentIntentID != intent {
				t.Fatalf("incorrect completed payment: %+v", payment)
			}
		})
	}
}

func TestAtomicPaymentReplayAndStateProtection(t *testing.T) {
	cases := []struct {
		name     string
		session  string
		intent   string
		status   string
		expected error
	}{
		{"exact paid replay", "cs_test", "pi_test", PaymentStatusPaid, nil},
		{"wrong checkout", "cs_other", "pi_test", PaymentStatusPaid, ErrInvalidPayment},
		{"different paid intent", "cs_test", "pi_other", PaymentStatusPaid, ErrInvalidPaymentIntent},
		{"different pending intent", "cs_test", "pi_other", PaymentStatusPending, ErrInvalidPaymentIntent},
		{"paid without intent", "cs_test", "", PaymentStatusPaid, ErrInvalidPaymentIntent},
		{"failed payment", "cs_test", "", PaymentStatusFailed, ErrInvalidStatus},
		{"cancelled payment", "cs_test", "", PaymentStatusCancelled, ErrInvalidStatus},
		{"expired payment", "cs_test", "", PaymentStatusExpired, ErrInvalidStatus},
		{"unknown status", "cs_test", "", "unknown", ErrInvalidStatus},
		{"unexplained pending result", "cs_test", "", PaymentStatusPending, ErrInvalidPayment},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := newAtomicPaymentRepository(t)

			mock.ExpectQuery(
				atomicPaymentUpdatePattern,
			).WithArgs(
				uint(10),
				"cs_test",
				"pi_test",
			).WillReturnError(sql.ErrNoRows)

			mock.ExpectQuery(
				`SELECT .* FROM job_posting_payments WHERE id = \$1`,
			).WithArgs(
				uint(10),
			).WillReturnRows(
				atomicPaymentRows(
					tc.session,
					tc.intent,
					tc.status,
				),
			)

			payment, err := repo.CompletePaymentAtomic(
				context.Background(),
				10,
				"cs_test",
				"pi_test",
			)

			if !errors.Is(err, tc.expected) {
				t.Fatalf("expected %v, got %v", tc.expected, err)
			}

			if tc.expected == nil {
				if payment == nil ||
					payment.Status != PaymentStatusPaid ||
					payment.StripePaymentIntentID != "pi_test" {
					t.Fatal("exact replay must return existing paid payment")
				}
			} else if payment != nil {
				t.Fatal("rejected payment must not be returned as successful")
			}
		})
	}
}

func TestAtomicPaymentDatabaseConflictProtection(t *testing.T) {
	dbFailure := errors.New("simulated database failure")

	unknownConstraint := &pq.Error{
		Code:       "23505",
		Constraint: "unknown_constraint",
	}

	cases := []struct {
		name     string
		dbErr    error
		expected error
	}{
		{
			"duplicate Stripe intent",
			&pq.Error{
				Code:       "23505",
				Constraint: "uq_payg_payment_intent",
			},
			ErrInvalidPaymentIntent,
		},
		{
			"duplicate active job payment",
			&pq.Error{
				Code:       "23505",
				Constraint: "uq_payg_active_payment_per_job",
			},
			ErrDuplicatePayment,
		},
		{
			"unknown unique constraint",
			unknownConstraint,
			unknownConstraint,
		},
		{
			"database failure",
			dbFailure,
			dbFailure,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, mock := newAtomicPaymentRepository(t)

			mock.ExpectQuery(
				atomicPaymentUpdatePattern,
			).WithArgs(
				uint(10),
				"cs_test",
				"pi_test",
			).WillReturnError(tc.dbErr)

			payment, err := repo.CompletePaymentAtomic(
				context.Background(),
				10,
				"cs_test",
				"pi_test",
			)

			if payment != nil || !errors.Is(err, tc.expected) {
				t.Fatalf("expected %v, got %v, %v", tc.expected, payment, err)
			}
		})
	}

	t.Run("payment not found", func(t *testing.T) {
		repo, mock := newAtomicPaymentRepository(t)

		mock.ExpectQuery(
			atomicPaymentUpdatePattern,
		).WithArgs(
			uint(10),
			"cs_test",
			"pi_test",
		).WillReturnError(sql.ErrNoRows)

		mock.ExpectQuery(
			`SELECT .* FROM job_posting_payments WHERE id = \$1`,
		).WithArgs(
			uint(10),
		).WillReturnError(sql.ErrNoRows)

		payment, err := repo.CompletePaymentAtomic(
			context.Background(),
			10,
			"cs_test",
			"pi_test",
		)

		if payment != nil || !errors.Is(err, ErrPaymentNotFound) {
			t.Fatalf("expected payment not found, got %v, %v", payment, err)
		}
	})
}
