package billing

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestLiveFamilySecuritySameFamilyRenewal(t *testing.T) {
	repo, start, end := newLivePricedRenewalFixture(t)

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

	if !end.After(start) {
		t.Fatal("invalid original fixture period")
	}
}

func TestLiveFamilySecurityRejectsIncompatibleRenewals(t *testing.T) {
	cases := []struct {
		role string
		plan string
	}{
		{"cleaner", "duo"},
		{"cleaner", "small_team"},
		{"client", "household"},
		{"company", "company"},
		{"recruiter", "recruiter"},
	}

	for _, tc := range cases {
		t.Run(tc.plan, func(t *testing.T) {
			repo, start, end := newLivePricedRenewalFixture(t)

			_, err := repo.db.Exec(`
                UPDATE subscription_plans
                SET role_type = $1,
                    plan_type = $2
                WHERE id = 3
            `, tc.role, tc.plan)
			if err != nil {
				t.Fatal(err)
			}

			err = repo.RenewUserSubscriptionWithPlan(
				context.Background(),
				"cus_renewal",
				"sub_renewal",
				end,
				end.AddDate(1, 0, 0),
				3,
				"price_annual",
			)

			if !errors.Is(
				err,
				ErrIncompatibleSubscriptionFamily,
			) {
				t.Fatalf(
					"expected incompatible family, got %v",
					err,
				)
			}

			assertLivePricedRenewalState(
				t,
				repo,
				2,
				start,
				end,
			)
		})
	}
}

func TestLiveFamilySecuritySameFamilyReconciliation(t *testing.T) {
	repo, start, end := newLivePricedRenewalFixture(t)

	deadline := end.Add(-24 * time.Hour)

	err := repo.ReconcileUserSubscriptionByStripeIDs(
		context.Background(),
		"cus_renewal",
		"sub_renewal",
		"active",
		&deadline,
		3,
	)
	if err != nil {
		t.Fatal(err)
	}

	assertLivePricedRenewalState(
		t,
		repo,
		3,
		start,
		end,
	)

	assertRecoverySecurityState(
		t,
		repo,
		"active",
		&deadline,
	)
}

func TestLiveFamilySecurityRejectsIncompatibleReconciliation(t *testing.T) {
	cases := []struct {
		role string
		plan string
	}{
		{"cleaner", "duo"},
		{"cleaner", "small_team"},
		{"client", "household"},
		{"company", "company"},
		{"recruiter", "recruiter"},
		{"cleaner", "unknown"},
	}

	for _, tc := range cases {
		t.Run(tc.plan, func(t *testing.T) {
			repo, start, end := newLivePricedRenewalFixture(t)

			originalDeadline := end.Add(-24 * time.Hour)

			setRecoverySecurityDeadline(
				t,
				repo,
				originalDeadline,
			)

			_, err := repo.db.Exec(`
                UPDATE subscription_plans
                SET role_type = $1,
                    plan_type = $2
                WHERE id = 3
            `, tc.role, tc.plan)
			if err != nil {
				t.Fatal(err)
			}

			err = repo.ReconcileUserSubscriptionByStripeIDs(
				context.Background(),
				"cus_renewal",
				"sub_renewal",
				"past_due",
				nil,
				3,
			)

			if !errors.Is(
				err,
				ErrIncompatibleSubscriptionFamily,
			) {
				t.Fatalf(
					"expected incompatible family, got %v",
					err,
				)
			}

			assertLivePricedRenewalState(
				t,
				repo,
				2,
				start,
				end,
			)

			assertRecoverySecurityState(
				t,
				repo,
				"active",
				&originalDeadline,
			)
		})
	}
}
