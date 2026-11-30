package billing

import (
	"context"
	"errors"
	"testing"
)

func TestCheckoutReleaseSecurity(t *testing.T) {
	const planID uint = 42
	const priceID = "price_release_test"

	failure := errors.New("database unavailable")

	valid := &BillingPlan{
		ID:            planID,
		StripePriceID: priceID,
	}

	cases := []struct {
		name      string
		id        uint
		price     string
		plan      *BillingPlan
		lookupErr error
		wantErr   error
		wantCalls int
	}{
		{
			name:      "active_plan_unchanged",
			id:        planID,
			price:     priceID,
			plan:      valid,
			wantCalls: 1,
		},
		{
			name:      "disabled_plan_during_checkout",
			id:        planID,
			price:     priceID,
			lookupErr: ErrPlanNotFound,
			wantErr:   ErrPlanNotFound,
			wantCalls: 1,
		},
		{
			name:      "plan_removed_during_checkout",
			id:        planID,
			price:     priceID,
			lookupErr: ErrPlanNotFound,
			wantErr:   ErrPlanNotFound,
			wantCalls: 1,
		},
		{
			name:  "price_changed_during_checkout",
			id:    planID,
			price: priceID,
			plan: &BillingPlan{
				ID:            planID,
				StripePriceID: "price_changed",
			},
			wantErr:   ErrCheckoutSessionError,
			wantCalls: 1,
		},
		{
			name:      "price_removed_during_checkout",
			id:        planID,
			price:     priceID,
			plan:      &BillingPlan{ID: planID},
			wantErr:   ErrCheckoutSessionError,
			wantCalls: 1,
		},
		{
			name:      "database_failure_fails_closed",
			id:        planID,
			price:     priceID,
			lookupErr: failure,
			wantErr:   failure,
			wantCalls: 1,
		},
		{
			name:  "incorrect_plan_identity",
			id:    planID,
			price: priceID,
			plan: &BillingPlan{
				ID:            99,
				StripePriceID: priceID,
			},
			wantErr:   ErrPlanNotFound,
			wantCalls: 1,
		},
		{
			name:      "nil_plan_rejected",
			id:        planID,
			price:     priceID,
			wantErr:   ErrPlanNotFound,
			wantCalls: 1,
		},
		{
			name:    "invalid_plan_id",
			price:   priceID,
			wantErr: ErrInvalidInput,
		},
		{
			name:    "missing_expected_price",
			id:      planID,
			wantErr: ErrInvalidInput,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0

			lookup := func(
				ctx context.Context,
				id uint,
			) (*BillingPlan, error) {
				calls++

				if id != tc.id {
					t.Fatal("incorrect plan lookup")
				}

				return tc.plan, tc.lookupErr
			}

			err := validateCheckoutRelease(
				context.Background(),
				lookup,
				tc.id,
				tc.price,
			)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("got %v, want %v",
					err, tc.wantErr)
			}

			if calls != tc.wantCalls {
				t.Fatalf("lookups: %d, want %d",
					calls, tc.wantCalls)
			}
		})
	}

	t.Run("cancelled_before_lookup", func(t *testing.T) {
		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		cancel()

		lookup := func(
			context.Context, uint,
		) (*BillingPlan, error) {
			t.Fatal("cancelled request reached repository")
			return nil, nil
		}

		err := validateCheckoutRelease(
			ctx, lookup, planID, priceID,
		)

		if !errors.Is(err, context.Canceled) {
			t.Fatal("cancelled checkout released")
		}
	})

	t.Run("cancelled_during_lookup", func(t *testing.T) {
		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		defer cancel()

		lookup := func(
			context.Context, uint,
		) (*BillingPlan, error) {
			cancel()
			return valid, nil
		}

		err := validateCheckoutRelease(
			ctx, lookup, planID, priceID,
		)

		if !errors.Is(err, context.Canceled) {
			t.Fatal("cancelled checkout released")
		}
	})
}
