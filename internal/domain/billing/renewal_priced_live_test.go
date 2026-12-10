package billing

import (
	"context"
	"errors"
	"testing"
	"time"
)

func newLivePricedRenewalFixture(
	t *testing.T,
) (*SQLRepository, time.Time, time.Time) {
	t.Helper()

	repo, start, end := newLiveRenewalFixture(t)

	_, err := repo.db.Exec(`
        CREATE TABLE subscription_plans (
            id BIGINT PRIMARY KEY,
            stripe_price_id TEXT NOT NULL UNIQUE,
            is_active BOOLEAN NOT NULL DEFAULT TRUE
        );

        INSERT INTO subscription_plans (
            id,
            stripe_price_id,
            is_active
        ) VALUES
            (2, 'price_monthly', TRUE),
            (3, 'price_annual', TRUE),
            (4, 'price_inactive', FALSE);
    `)

	if err != nil {
		t.Fatal(err)
	}

	_, familyErr := repo.db.Exec(`
        ALTER TABLE subscription_plans
            ADD COLUMN role_type TEXT NOT NULL DEFAULT 'cleaner',
            ADD COLUMN plan_type TEXT NOT NULL DEFAULT 'solo'
    `)
	if familyErr != nil {
		t.Fatal(familyErr)
	}

	return repo, start, end
}

func assertLivePricedRenewalState(
	t *testing.T,
	repo *SQLRepository,
	expectedPlanID uint,
	expectedStart time.Time,
	expectedEnd time.Time,
) {
	t.Helper()

	var planID uint
	var start time.Time
	var end time.Time
	var status string

	err := repo.db.QueryRow(`
        SELECT
            plan_id,
            current_period_start,
            current_period_end,
            status
        FROM user_subscriptions
        WHERE user_id = 900001
    `).Scan(
		&planID,
		&start,
		&end,
		&status,
	)

	if err != nil {
		t.Fatal(err)
	}

	if planID != expectedPlanID {
		t.Fatalf(
			"expected plan %d, got %d",
			expectedPlanID,
			planID,
		)
	}

	if !start.Equal(expectedStart) ||
		!end.Equal(expectedEnd) {
		t.Fatalf(
			"unexpected billing period: %v to %v",
			start,
			end,
		)
	}

	if status != "active" {
		t.Fatalf(
			"unexpected subscription status: %s",
			status,
		)
	}
}

func TestLivePricedRenewalValidPlanChange(t *testing.T) {
	repo, start, end := newLivePricedRenewalFixture(t)

	assertLivePricedRenewalState(
		t, repo, 2, start, end,
	)

	nextStart := end
	nextEnd := end.AddDate(1, 0, 0)

	err := repo.RenewUserSubscriptionWithPlan(
		context.Background(),
		"cus_renewal",
		"sub_renewal",
		nextStart,
		nextEnd,
		3,
		"price_annual",
	)

	if err != nil {
		t.Fatal(err)
	}

	assertLivePricedRenewalState(
		t,
		repo,
		3,
		nextStart,
		nextEnd,
	)
}

func TestLivePricedRenewalRejectsPriceMismatch(t *testing.T) {
	repo, start, end := newLivePricedRenewalFixture(t)

	err := repo.RenewUserSubscriptionWithPlan(
		context.Background(),
		"cus_renewal",
		"sub_renewal",
		end,
		end.AddDate(1, 0, 0),
		3,
		"price_monthly",
	)

	if !errors.Is(err, ErrSubscriptionPriceMismatch) {
		t.Fatalf("expected price mismatch, got %v", err)
	}

	assertLivePricedRenewalState(
		t, repo, 2, start, end,
	)
}

func TestLivePricedRenewalRejectsInactivePlan(t *testing.T) {
	repo, start, end := newLivePricedRenewalFixture(t)

	err := repo.RenewUserSubscriptionWithPlan(
		context.Background(),
		"cus_renewal",
		"sub_renewal",
		end,
		end.AddDate(0, 1, 0),
		4,
		"price_inactive",
	)

	if !errors.Is(err, ErrSubscriptionPriceMismatch) {
		t.Fatalf("expected inactive plan rejection, got %v", err)
	}

	assertLivePricedRenewalState(
		t, repo, 2, start, end,
	)
}

func TestLivePricedRenewalMissingSubscription(t *testing.T) {
	repo, start, end := newLivePricedRenewalFixture(t)

	ctx := context.Background()

	err := repo.RenewUserSubscriptionWithPlan(
		ctx,
		"cus_renewal",
		"sub_nonexistent",
		end,
		end.AddDate(1, 0, 0),
		3,
		"price_annual",
	)

	if !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf(
			"expected subscription not found, got %v",
			err,
		)
	}

	assertLivePricedRenewalState(
		t, repo, 2, start, end,
	)

	err = repo.RenewUserSubscriptionWithPlan(
		ctx,
		"cus_renewal",
		"sub_nonexistent",
		end,
		end.AddDate(1, 0, 0),
		3,
		"price_monthly",
	)

	if !errors.Is(err, ErrSubscriptionPriceMismatch) {
		t.Fatalf(
			"invalid price must not trigger fallback: %v",
			err,
		)
	}

	assertLivePricedRenewalState(
		t, repo, 2, start, end,
	)

	var count int

	err = repo.db.QueryRow(`
        SELECT COUNT(*)
        FROM user_subscriptions
    `).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	if count != 1 {
		t.Fatalf(
			"unexpected subscription count: %d",
			count,
		)
	}
}
