package billing

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSubscriptionReplacementRejectsStaleCheckout(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	start := time.Now().UTC()
	end := start.AddDate(0, 1, 0)

	mock.ExpectBegin()

	mock.ExpectQuery(
		`SELECT id FROM users WHERE id = \$1 FOR UPDATE`,
	).
		WithArgs(uint(5)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(5),
		)

	mock.ExpectExec(
		`(?s)INSERT INTO user_subscriptions.*incoming.id > existing.id`,
	).
		WithArgs(
			uint(5),
			uint(2),
			"sub_old",
			start,
			end,
			sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(0, 0))

	mock.ExpectRollback()

	err := repo.ReplaceUserSubscriptionFromCheckout(
		context.Background(),
		5,
		2,
		"sub_old",
		start,
		end,
	)

	if !errors.Is(err, ErrStaleSubscriptionPeriod) {
		t.Fatalf("expected stale subscription error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSubscriptionReplacementPeriodAndCancellationProtection(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	start := time.Now().UTC()
	end := start.AddDate(0, 1, 0)

	mock.ExpectBegin()

	mock.ExpectQuery(
		`SELECT id FROM users WHERE id = \$1 FOR UPDATE`,
	).
		WithArgs(uint(5)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(5),
		)

	mock.ExpectExec(
		`(?s)INSERT INTO user_subscriptions.*cancel_at = CASE.*IS DISTINCT FROM EXCLUDED.stripe_subscription_id.*THEN NULL.*ELSE user_subscriptions.cancel_at.*user_subscriptions.current_period_end <=.*EXCLUDED.current_period_end.*user_subscriptions.current_period_start <=.*EXCLUDED.current_period_start.*incoming.id > existing.id`,
	).
		WithArgs(
			uint(5),
			uint(2),
			"sub_new",
			start,
			end,
			sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectCommit()

	err := repo.ReplaceUserSubscriptionFromCheckout(
		context.Background(),
		5,
		2,
		"sub_new",
		start,
		end,
	)

	if err != nil {
		t.Fatal(err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSubscriptionReplacementAcknowledgesStaleWebhook(t *testing.T) {
	repo := &MockRepository{
		plan: &BillingPlan{
			ID:            2,
			StripePriceID: activationFixturePriceID,
		},

		markCompleteResult: true,
		replaceErr:         ErrStaleSubscriptionPeriod,
	}

	cfg := checkoutConfig()
	cfg.WebhookSecret = "whsec_test"

	service := NewService(repo, cfg, nil, nil)

	start := time.Now().UTC()
	end := start.AddDate(0, 1, 0)

	service.subscriptionRetriever = &MockStripeSubscriptionRetriever{
		subscription: activationPriceFixture(start, end),
	}

	payload := stripeEventPayload(
		"checkout.session.completed",
		`{
            "id":"cs_123",
            "object":"checkout.session",
            "customer":"cus_123",
            "subscription":"sub_123",
            "metadata":{
                "user_id":"5",
                "plan_id":"2"
            }
        }`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(
			payload,
			cfg.WebhookSecret,
		).Header,
	)

	if err != nil {
		t.Fatalf("stale event should be acknowledged: %v", err)
	}

	if !repo.replaceCalled {
		t.Fatal("expected protected replacement attempt")
	}
}
