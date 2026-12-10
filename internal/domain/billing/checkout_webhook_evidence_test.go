package billing

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stripe/stripe-go/v86"
)

type webhookPurchaseEvidenceMock struct {
	MockRepository
	evidence        string
	evidenceErr     error
	evidenceCalls   int
	activePlanErr   error
	activePlanCalls int
}

func (m *webhookPurchaseEvidenceMock) GetCheckoutPurchasePrice(
	ctx context.Context,
	record *CheckoutSessionRecord,
) (string, error) {
	m.evidenceCalls++
	return m.evidence, m.evidenceErr
}

func (m *webhookPurchaseEvidenceMock) GetPlanByID(
	ctx context.Context,
	planID uint,
) (*BillingPlan, error) {
	m.activePlanCalls++
	return m.plan, m.activePlanErr
}

func TestCheckoutWebhookEvidenceRepository(t *testing.T) {
	databaseErr := errors.New("database unavailable")

	cases := []struct {
		name     string
		price    string
		queryErr error
		invalid  bool
		expected error
	}{
		{
			name:  "immutable_price",
			price: "price_original",
		},
		{
			name: "legacy_unknown_price",
		},
		{
			name:     "identity_mismatch",
			queryErr: sql.ErrNoRows,
			expected: ErrCheckoutSessionNotFound,
		},
		{
			name:     "database_failure",
			queryErr: databaseErr,
			expected: databaseErr,
		},
		{
			name:     "invalid_identity",
			invalid:  true,
			expected: ErrInvalidInput,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			record := &CheckoutSessionRecord{
				UserID:           5,
				PlanID:           2,
				StripeSessionID:  "cs_purchase",
				StripeCustomerID: "cus_purchase",
			}

			if tc.invalid {
				record.UserID = 0
			} else {
				expectation := mock.ExpectQuery(
					`(?s)SELECT COALESCE\(purchase_stripe_price_id, ''\).*WHERE stripe_session_id = \$1.*AND user_id = \$2.*AND plan_id = \$3.*AND COALESCE\(stripe_customer_id, ''\) = \$4`,
				).WithArgs(
					"cs_purchase", 5, 2, "cus_purchase",
				)

				if tc.queryErr != nil {
					expectation.WillReturnError(tc.queryErr)
				} else {
					expectation.WillReturnRows(
						sqlmock.NewRows([]string{"price"}).
							AddRow(tc.price),
					)
				}
			}

			price, err := NewSQLRepository(db).
				GetCheckoutPurchasePrice(
					context.Background(), record,
				)

			if !errors.Is(err, tc.expected) {
				t.Fatalf("expected %v, got %v", tc.expected, err)
			}

			if err == nil && price != tc.price {
				t.Fatalf("expected price %q, got %q", tc.price, price)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCheckoutWebhookEvidenceSecurity(t *testing.T) {
	databaseErr := errors.New("evidence lookup failed")

	cases := []struct {
		name   string
		modify func(
			*webhookPurchaseEvidenceMock,
			*CheckoutSessionRecord,
			*stripe.Subscription,
		)
		expected  error
		planCalls int
	}{
		{
			name:      "active_original_price",
			planCalls: 1,
		},
		{
			name: "active_plan_price_changed",
			modify: func(m *webhookPurchaseEvidenceMock, r *CheckoutSessionRecord, s *stripe.Subscription) {
				m.plan.StripePriceID = "price_new"
			},
			planCalls: 1,
		},
		{
			name: "cancelled_original_price",
			modify: func(m *webhookPurchaseEvidenceMock, r *CheckoutSessionRecord, s *stripe.Subscription) {
				s.Status = stripe.SubscriptionStatusCanceled
			},
		},
		{
			name: "cancelled_disabled_plan",
			modify: func(m *webhookPurchaseEvidenceMock, r *CheckoutSessionRecord, s *stripe.Subscription) {
				s.Status = stripe.SubscriptionStatusCanceled
				m.activePlanErr = ErrPlanNotFound
			},
		},
		{
			name: "active_disabled_plan_rejected",
			modify: func(m *webhookPurchaseEvidenceMock, r *CheckoutSessionRecord, s *stripe.Subscription) {
				m.activePlanErr = ErrPlanNotFound
			},
			expected:  ErrPlanNotFound,
			planCalls: 1,
		},
		{
			name: "trial_disabled_plan_rejected",
			modify: func(m *webhookPurchaseEvidenceMock, r *CheckoutSessionRecord, s *stripe.Subscription) {
				s.Status = stripe.SubscriptionStatusTrialing
				m.activePlanErr = ErrPlanNotFound
			},
			expected:  ErrPlanNotFound,
			planCalls: 1,
		},
		{
			name: "incorrect_purchased_price",
			modify: func(m *webhookPurchaseEvidenceMock, r *CheckoutSessionRecord, s *stripe.Subscription) {
				s.Items.Data[0].Price.ID = "price_wrong"
			},
			expected: ErrSubscriptionPriceMismatch,
		},
		{
			name: "conflicting_record_evidence",
			modify: func(m *webhookPurchaseEvidenceMock, r *CheckoutSessionRecord, s *stripe.Subscription) {
				r.PurchaseStripePriceID = "price_conflicting"
			},
			expected: ErrSubscriptionPriceMismatch,
		},
		{
			name: "invalid_stored_evidence",
			modify: func(m *webhookPurchaseEvidenceMock, r *CheckoutSessionRecord, s *stripe.Subscription) {
				m.evidence = "invalid_price"
			},
			expected: ErrWebhookInvalid,
		},
		{
			name: "evidence_database_failure",
			modify: func(m *webhookPurchaseEvidenceMock, r *CheckoutSessionRecord, s *stripe.Subscription) {
				m.evidenceErr = databaseErr
			},
			expected: databaseErr,
		},
		{
			name: "wrong_active_plan_identity",
			modify: func(m *webhookPurchaseEvidenceMock, r *CheckoutSessionRecord, s *stripe.Subscription) {
				m.plan.ID = 999
			},
			expected:  ErrPlanNotFound,
			planCalls: 1,
		},
		{
			name: "legacy_active_price",
			modify: func(m *webhookPurchaseEvidenceMock, r *CheckoutSessionRecord, s *stripe.Subscription) {
				m.evidence = ""
			},
			planCalls: 1,
		},
		{
			name: "legacy_active_disabled_plan",
			modify: func(m *webhookPurchaseEvidenceMock, r *CheckoutSessionRecord, s *stripe.Subscription) {
				m.evidence = ""
				m.activePlanErr = ErrPlanNotFound
			},
			expected:  ErrPlanNotFound,
			planCalls: 1,
		},
		{
			name: "failed_payment_state_rejected",
			modify: func(m *webhookPurchaseEvidenceMock, r *CheckoutSessionRecord, s *stripe.Subscription) {
				s.Status = stripe.SubscriptionStatusPastDue
			},
			expected: ErrWebhookInvalid,
		},
		{
			name: "invalid_checkout_identity",
			modify: func(m *webhookPurchaseEvidenceMock, r *CheckoutSessionRecord, s *stripe.Subscription) {
				r.UserID = 0
			},
			expected: ErrWebhookInvalid,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &webhookPurchaseEvidenceMock{
				MockRepository: MockRepository{
					plan: &BillingPlan{
						ID:            2,
						StripePriceID: activationFixturePriceID,
					},
				},
				evidence: activationFixturePriceID,
			}

			record := &CheckoutSessionRecord{
				UserID:           5,
				PlanID:           2,
				StripeSessionID:  "cs_123",
				StripeCustomerID: "cus_123",
			}

			start := time.Now().UTC()
			subscription := activationPriceFixture(
				start, start.AddDate(0, 1, 0),
			)

			if tc.modify != nil {
				tc.modify(repo, record, subscription)
			}

			service := NewService(
				repo, StripeConfig{}, nil, nil,
			)

			err := service.verifyCheckoutPurchaseEvidence(
				context.Background(), record, subscription,
			)

			if !errors.Is(err, tc.expected) {
				t.Fatalf("expected %v, got %v", tc.expected, err)
			}

			if repo.activePlanCalls != tc.planCalls {
				t.Fatalf(
					"expected %d active plan lookups, got %d",
					tc.planCalls, repo.activePlanCalls,
				)
			}

			if repo.activateCalled ||
				repo.replaceCalled ||
				repo.markCompleteCalled {
				t.Fatal("verification unexpectedly mutated billing state")
			}
		})
	}
}
