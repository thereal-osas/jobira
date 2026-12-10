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

type historicalPriceMock struct {
	MockRepository
	historicalPlan  *BillingPlan
	historicalErr   error
	historicalCalls int
}

func (m *historicalPriceMock) GetHistoricalPlanByID(
	ctx context.Context,
	planID uint,
) (*BillingPlan, error) {
	m.historicalCalls++
	return m.historicalPlan, m.historicalErr
}

func TestHistoricalPriceRepositorySecurity(t *testing.T) {
	const query = `SELECT id, name, role_type, price_pence, COALESCE\(stripe_price_id, ''\) FROM subscription_plans WHERE id = \$1 LIMIT 1`

	t.Run("historical_plan_available", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectQuery(query).
			WithArgs(2).
			WillReturnRows(
				sqlmock.NewRows([]string{
					"id", "name", "role_type",
					"price_pence", "stripe_price_id",
				}).AddRow(
					2, "Retired plan", "cleaner",
					1500, activationFixturePriceID,
				),
			)

		plan, err := NewSQLRepository(db).
			GetHistoricalPlanByID(context.Background(), 2)

		if err != nil || plan == nil ||
			plan.ID != 2 ||
			plan.StripePriceID != activationFixturePriceID {
			t.Fatalf("unexpected historical plan: %v %v", plan, err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("missing_plan", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectQuery(query).
			WithArgs(2).
			WillReturnError(sql.ErrNoRows)

		_, err = NewSQLRepository(db).
			GetHistoricalPlanByID(context.Background(), 2)

		if !errors.Is(err, ErrPlanNotFound) {
			t.Fatalf("expected missing plan, got %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("database_failure", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		expected := errors.New("database unavailable")

		mock.ExpectQuery(query).
			WithArgs(2).
			WillReturnError(expected)

		_, err = NewSQLRepository(db).
			GetHistoricalPlanByID(context.Background(), 2)

		if !errors.Is(err, expected) {
			t.Fatalf("expected database failure, got %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("invalid_plan_id", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		_, err = NewSQLRepository(db).
			GetHistoricalPlanByID(context.Background(), 0)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected invalid input, got %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestHistoricalPriceServiceSecurity(t *testing.T) {
	start := time.Date(
		2026, time.October, 11, 12, 0, 0, 0, time.UTC,
	)
	end := start.AddDate(0, 1, 0)
	databaseErr := errors.New("historical lookup failed")

	cases := []struct {
		name            string
		modify          func(*historicalPriceMock, *stripe.Subscription)
		planID          uint
		cancelContext   bool
		nilSubscription bool
		expected        error
		calls           int
	}{
		{
			name:   "cancelled_matching_price",
			planID: 2,
			calls:  1,
		},
		{
			name:   "active_subscription_rejected",
			planID: 2,
			modify: func(m *historicalPriceMock, s *stripe.Subscription) {
				s.Status = stripe.SubscriptionStatusActive
			},
			expected: ErrWebhookInvalid,
		},
		{
			name:   "trial_subscription_rejected",
			planID: 2,
			modify: func(m *historicalPriceMock, s *stripe.Subscription) {
				s.Status = stripe.SubscriptionStatusTrialing
			},
			expected: ErrWebhookInvalid,
		},
		{
			name:   "failed_payment_subscription_rejected",
			planID: 2,
			modify: func(m *historicalPriceMock, s *stripe.Subscription) {
				s.Status = stripe.SubscriptionStatusPastDue
			},
			expected: ErrWebhookInvalid,
		},
		{
			name:   "incorrect_price",
			planID: 2,
			modify: func(m *historicalPriceMock, s *stripe.Subscription) {
				m.historicalPlan.StripePriceID = "price_incorrect"
			},
			expected: ErrSubscriptionPriceMismatch,
			calls:    1,
		},
		{
			name:   "incorrect_plan_identity",
			planID: 2,
			modify: func(m *historicalPriceMock, s *stripe.Subscription) {
				m.historicalPlan.ID = 999
			},
			expected: ErrPlanNotFound,
			calls:    1,
		},
		{
			name:   "missing_plan",
			planID: 2,
			modify: func(m *historicalPriceMock, s *stripe.Subscription) {
				m.historicalPlan = nil
			},
			expected: ErrPlanNotFound,
			calls:    1,
		},
		{
			name:   "database_failure",
			planID: 2,
			modify: func(m *historicalPriceMock, s *stripe.Subscription) {
				m.historicalErr = databaseErr
			},
			expected: databaseErr,
			calls:    1,
		},
		{
			name:     "invalid_plan_id",
			expected: ErrInvalidInput,
		},
		{
			name:            "nil_subscription",
			planID:          2,
			nilSubscription: true,
			expected:        ErrWebhookInvalid,
		},
		{
			name:          "cancelled_context",
			planID:        2,
			cancelContext: true,
			expected:      context.Canceled,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &historicalPriceMock{
				historicalPlan: &BillingPlan{
					ID:            2,
					StripePriceID: activationFixturePriceID,
				},
			}

			subscription := activationPriceFixture(start, end)
			subscription.Status = stripe.SubscriptionStatusCanceled

			if tc.modify != nil {
				tc.modify(repo, subscription)
			}

			if tc.nilSubscription {
				subscription = nil
			}

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			if tc.cancelContext {
				cancel()
			}

			service := NewService(
				repo, StripeConfig{}, nil, nil,
			)

			err := service.verifyHistoricalSubscriptionPrice(
				ctx, tc.planID, subscription,
			)

			if !errors.Is(err, tc.expected) {
				t.Fatalf("expected %v, got %v", tc.expected, err)
			}

			if repo.historicalCalls != tc.calls {
				t.Fatalf(
					"expected %d lookups, got %d",
					tc.calls, repo.historicalCalls,
				)
			}

			if repo.activateCalled || repo.replaceCalled ||
				repo.markCompleteCalled {
				t.Fatal("historical verification mutated checkout or subscription")
			}
		})
	}
}
