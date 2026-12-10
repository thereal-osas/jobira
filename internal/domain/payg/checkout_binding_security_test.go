package payg

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/stripe/stripe-go/v86"
)

func newCheckoutBindingService(
	payment *PostingPayment,
	creator StripeCheckoutCreator,
) *Service {
	return NewStripeServiceWithCheckoutCreator(
		&mockPaygRepository{payment: payment},
		StripeConfig{
			SecretKey:  "sk_test_fake",
			SuccessURL: "http://localhost/success",
			CancelURL:  "http://localhost/cancel",
		},
		checkoutSecurityJobs(
			payment.JobID,
			payment.UserID,
			payment.JobType,
			jobs.StatusPendingPayment,
		),
		creator,
	)
}

func TestCheckoutBindingStableIdempotency(t *testing.T) {
	cases := []struct {
		id       uint
		expected string
	}{
		{10, "jobira-payg-checkout-10-v1"},
		{11, "jobira-payg-checkout-11-v1"},
		{12, "jobira-payg-checkout-12-v1"},
	}

	for _, tc := range cases {
		t.Run(tc.expected, func(t *testing.T) {
			payment, _ := paymentEvidenceFixture()
			applyCurrentCheckoutFixturePrice(payment)
			payment.ID = tc.id
			payment.StripeCheckoutSessionID = ""

			calls := 0
			stripeErr := errors.New("simulated connection failure")

			service := newCheckoutBindingService(
				payment,
				func(params *stripe.CheckoutSessionParams) (*stripe.CheckoutSession, error) {
					calls++

					if params.IdempotencyKey == nil ||
						*params.IdempotencyKey != tc.expected {
						t.Fatalf("incorrect idempotency key: %v", params.IdempotencyKey)
					}

					return nil, stripeErr
				},
			)

			for i := 0; i < 2; i++ {
				_, err := service.CreateCheckoutSession(
					context.Background(),
					payment.ID,
					payment.JobID,
					payment.UserID,
					payment.JobType,
				)

				if !errors.Is(err, stripeErr) {
					t.Fatalf("expected simulated Stripe error, got %v", err)
				}
			}

			if calls != 2 {
				t.Fatalf("expected two attempts, got %d", calls)
			}
		})
	}
}

func TestCheckoutBindingRejectExisting(t *testing.T) {
	for _, sessionID := range []string{
		"cs_existing",
		"cs_another",
		" cs_existing ",
	} {
		t.Run(sessionID, func(t *testing.T) {
			payment, _ := paymentEvidenceFixture()
			applyCurrentCheckoutFixturePrice(payment)
			payment.StripeCheckoutSessionID = sessionID

			service := newCheckoutBindingService(
				payment,
				func(*stripe.CheckoutSessionParams) (*stripe.CheckoutSession, error) {
					t.Fatal("Stripe must not create a second checkout")
					return nil, nil
				},
			)

			_, err := service.CreateCheckoutSession(
				context.Background(),
				payment.ID,
				payment.JobID,
				payment.UserID,
				payment.JobType,
			)

			if !errors.Is(err, ErrDuplicatePayment) {
				t.Fatalf("expected duplicate payment, got %v", err)
			}
		})
	}
}

func TestCheckoutBindingInvalidStripeResponse(t *testing.T) {
	cases := []struct {
		name    string
		session *stripe.CheckoutSession
	}{
		{"nil response", nil},
		{"empty ID", &stripe.CheckoutSession{
			URL: "https://checkout.stripe.com/test",
		}},
		{"empty URL", &stripe.CheckoutSession{
			ID: "cs_test",
		}},
		{"blank ID", &stripe.CheckoutSession{
			ID:  " ",
			URL: "https://checkout.stripe.com/test",
		}},
		{"blank URL", &stripe.CheckoutSession{
			ID:  "cs_test",
			URL: " ",
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			payment, _ := paymentEvidenceFixture()
			applyCurrentCheckoutFixturePrice(payment)
			payment.StripeCheckoutSessionID = ""

			service := newCheckoutBindingService(
				payment,
				func(*stripe.CheckoutSessionParams) (*stripe.CheckoutSession, error) {
					return tc.session, nil
				},
			)

			repo := service.repo.(*mockPaygRepository)
			repo.setCheckoutSessionFunc = func(
				context.Context, uint, string,
			) error {
				t.Fatal("invalid Stripe response must not be persisted")
				return nil
			}

			_, err := service.CreateCheckoutSession(
				context.Background(),
				payment.ID,
				payment.JobID,
				payment.UserID,
				payment.JobType,
			)

			if !errors.Is(err, ErrCheckoutSessionError) {
				t.Fatalf("expected checkout error, got %v", err)
			}
		})
	}
}

func TestCheckoutBindingRepositoryProtection(t *testing.T) {
	cases := []struct {
		name            string
		rows            int64
		existingSession string
		status          string
		intent          string
		expected        error
	}{
		{"first binding", 1, "", PaymentStatusPending, "", nil},
		{"same binding retry", 1, "cs_new", PaymentStatusPending, "", nil},
		{"different binding", 0, "cs_old", PaymentStatusPending, "", ErrDuplicatePayment},
		{"paid payment", 0, "cs_new", PaymentStatusPaid, "", ErrInvalidStatus},
		{"cancelled payment", 0, "", PaymentStatusCancelled, "", ErrInvalidStatus},
		{"expired payment", 0, "", PaymentStatusExpired, "", ErrInvalidStatus},
		{"existing intent", 0, "", PaymentStatusPending, "pi_existing", ErrInvalidPaymentIntent},
		{"unexpected zero rows", 0, "", PaymentStatusPending, "", ErrInvalidStripeSession},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			repo := NewSQLRepository(db)

			mock.ExpectExec(
				`UPDATE job_posting_payments SET stripe_checkout_session_id = \$1, updated_at = \$2 WHERE id = \$3 AND status = 'pending' AND NULLIF\(BTRIM\(stripe_payment_intent_id\), ''\) IS NULL AND \( NULLIF\(BTRIM\(stripe_checkout_session_id\), ''\) IS NULL OR stripe_checkout_session_id = \$1 \)`,
			).WithArgs(
				"cs_new",
				sqlmock.AnyArg(),
				uint(10),
			).WillReturnResult(
				sqlmock.NewResult(0, tc.rows),
			)

			if tc.rows == 0 {
				payment, _ := paymentEvidenceFixture()
				applyCurrentCheckoutFixturePrice(payment)

				mock.ExpectQuery(
					`SELECT .* FROM job_posting_payments WHERE id = \$1`,
				).WithArgs(
					uint(10),
				).WillReturnRows(
					sqlmock.NewRows([]string{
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
						payment.ID,
						payment.JobID,
						payment.UserID,
						payment.JobType,
						payment.AmountPence,
						payment.Currency,
						tc.existingSession,
						tc.intent,
						tc.status,
						payment.CreatedAt,
						payment.UpdatedAt,
					),
				)
			}

			err = repo.SetStripeCheckoutSession(
				context.Background(), 10, "cs_new",
			)

			if !errors.Is(err, tc.expected) {
				t.Fatalf("expected %v, got %v", tc.expected, err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
