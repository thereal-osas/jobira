package billing

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

func TestLivePricedRenewalLifecycleFinal(t *testing.T) {
	ctx := context.Background()

	scenarios := []struct {
		name     string
		offset   time.Duration
		repeats  int
		stale    bool
		mismatch bool
	}{
		{
			name:    "future_cancellation_preserved",
			offset:  24 * time.Hour,
			repeats: 1,
		},
		{
			name:    "elapsed_cancellation_preserved",
			offset:  -24 * time.Hour,
			repeats: 1,
		},
		{
			name:    "repeated_renewal_preserves_deadline",
			offset:  24 * time.Hour,
			repeats: 5,
		},
		{
			name:    "stale_renewal_preserves_state",
			offset:  24 * time.Hour,
			repeats: 1,
			stale:   true,
		},
		{
			name:     "price_mismatch_preserves_state",
			offset:   24 * time.Hour,
			repeats:  1,
			mismatch: true,
		},
	}

	for _, scenario := range scenarios {
		t.Run(scenario.name, func(t *testing.T) {
			repo, start, end := newLivePricedRenewalFixture(t)

			deadline := time.Now().
				UTC().
				Truncate(time.Second).
				Add(scenario.offset)

			result, err := repo.db.ExecContext(ctx, `
                UPDATE user_subscriptions
                SET cancel_at = $1
                WHERE stripe_subscription_id = $2
            `, deadline, "sub_renewal")

			if err != nil {
				t.Fatal(err)
			}

			affected, err := result.RowsAffected()

			if err != nil || affected != 1 {
				t.Fatalf(
					"cancellation fixture update: rows=%d err=%v",
					affected, err,
				)
			}

			snapshot := func() string {
				t.Helper()

				var state string

				err := repo.db.QueryRowContext(ctx, `
                    SELECT to_jsonb(us)::text
                    FROM user_subscriptions us
                    WHERE stripe_subscription_id = $1
                `, "sub_renewal").Scan(&state)

				if err != nil {
					t.Fatal(err)
				}

				return state
			}

			before := snapshot()

			nextStart := end
			nextEnd := end.AddDate(1, 0, 0)

			price := "price_annual"

			if scenario.stale {
				nextStart = start.AddDate(0, -1, 0)
				nextEnd = start
			}

			if scenario.mismatch {
				price = "price_monthly"
			}

			for i := 0; i < scenario.repeats; i++ {
				err := repo.RenewUserSubscriptionWithPlan(
					ctx,
					"cus_renewal",
					"sub_renewal",
					nextStart,
					nextEnd,
					3,
					price,
				)

				switch {
				case scenario.stale:
					if !errors.Is(err, ErrStaleSubscriptionPeriod) {
						t.Fatalf("expected stale renewal rejection, got %v", err)
					}

				case scenario.mismatch:
					if !errors.Is(err, ErrSubscriptionPriceMismatch) {
						t.Fatalf("expected price mismatch, got %v", err)
					}

				default:
					if err != nil {
						t.Fatalf("renewal failed: %v", err)
					}
				}

				var storedDeadline sql.NullTime
				var count int

				err = repo.db.QueryRowContext(ctx, `
                    SELECT cancel_at
                    FROM user_subscriptions
                    WHERE stripe_subscription_id = $1
                `, "sub_renewal").Scan(&storedDeadline)

				if err != nil {
					t.Fatal(err)
				}

				if !storedDeadline.Valid ||
					!storedDeadline.Time.Equal(deadline) {
					t.Fatalf(
						"cancellation deadline changed: got=%v expected=%v",
						storedDeadline, deadline,
					)
				}

				err = repo.db.QueryRowContext(ctx, `
                    SELECT COUNT(*)
                    FROM user_subscriptions
                `).Scan(&count)

				if err != nil || count != 1 {
					t.Fatalf(
						"unexpected subscription count=%d err=%v",
						count, err,
					)
				}

				if scenario.stale || scenario.mismatch {
					if after := snapshot(); after != before {
						t.Fatal("rejected renewal modified subscription")
					}

					assertLivePricedRenewalState(
						t, repo, 2, start, end,
					)
				} else {
					assertLivePricedRenewalState(
						t, repo, 3, nextStart, nextEnd,
					)
				}
			}
		})
	}
}
