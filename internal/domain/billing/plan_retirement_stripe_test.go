package billing

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v86"
)

type retirementUpdaterMock struct {
	calls  int
	id     string
	params *stripe.SubscriptionParams
	result *stripe.Subscription
	err    error
}

func (m *retirementUpdaterMock) Update(
	id string,
	params *stripe.SubscriptionParams,
) (*stripe.Subscription, error) {
	m.calls++
	m.id = id
	m.params = params
	return m.result, m.err
}

func TestStripePlanRetirementMutationSecurity(t *testing.T) {
	now := time.Date(
		2026, 11, 30, 12, 0, 0, 0, time.UTC,
	)

	monthly := now.AddDate(0, 1, 0)
	annual := now.AddDate(1, 0, 0)
	earlier := now.AddDate(0, 0, 7)
	expired := now.Add(-time.Second)

	cases := []struct {
		name              string
		id                string
		end               time.Time
		existing          *time.Time
		confirmedID       string
		confirmedDeadline time.Time
		apiError          bool
		nilResult         bool
		nilUpdater        bool
		cancelledContext  bool
		wantCalls         int
		reject            bool
	}{
		{
			name:              "monthly_cancellation",
			id:                "sub_fixture",
			end:               monthly,
			confirmedID:       "sub_fixture",
			confirmedDeadline: monthly,
			wantCalls:         1,
		},
		{
			name:              "annual_cancellation",
			id:                "sub_fixture",
			end:               annual,
			confirmedID:       "sub_fixture",
			confirmedDeadline: annual,
			wantCalls:         1,
		},
		{
			name:              "earlier_deadline_preserved",
			id:                "sub_fixture",
			end:               monthly,
			existing:          &earlier,
			confirmedID:       "sub_fixture",
			confirmedDeadline: earlier,
			wantCalls:         1,
		},
		{
			name:   "invalid_subscription_id",
			id:     "cus_fixture",
			end:    monthly,
			reject: true,
		},
		{
			name:   "expired_period",
			id:     "sub_fixture",
			end:    expired,
			reject: true,
		},
		{
			name:      "stripe_failure",
			id:        "sub_fixture",
			end:       monthly,
			apiError:  true,
			wantCalls: 1,
			reject:    true,
		},
		{
			name:              "wrong_subscription_confirmation",
			id:                "sub_fixture",
			end:               monthly,
			confirmedID:       "sub_other",
			confirmedDeadline: monthly,
			wantCalls:         1,
			reject:            true,
		},
		{
			name:              "wrong_deadline_confirmation",
			id:                "sub_fixture",
			end:               monthly,
			confirmedID:       "sub_fixture",
			confirmedDeadline: annual,
			wantCalls:         1,
			reject:            true,
		},
		{
			name:      "missing_stripe_response",
			id:        "sub_fixture",
			end:       monthly,
			nilResult: true,
			wantCalls: 1,
			reject:    true,
		},
		{
			name:       "missing_mutation_dependency",
			id:         "sub_fixture",
			end:        monthly,
			nilUpdater: true,
			reject:     true,
		},
		{
			name:             "cancelled_request",
			id:               "sub_fixture",
			end:              monthly,
			cancelledContext: true,
			reject:           true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mock := &retirementUpdaterMock{
				result: &stripe.Subscription{
					ID:       tc.confirmedID,
					CancelAt: tc.confirmedDeadline.Unix(),
				},
			}

			if tc.apiError {
				mock.err = errors.New("stripe unavailable")
			}

			if tc.nilResult {
				mock.result = nil
			}

			var updater retirementSubscriptionUpdater = mock

			if tc.nilUpdater {
				updater = nil
			}

			ctx, cancel := context.WithCancel(
				context.Background(),
			)
			defer cancel()

			if tc.cancelledContext {
				cancel()
			}

			err := schedulePlanRetirement(
				ctx,
				updater,
				tc.id,
				tc.end,
				tc.existing,
				now,
			)

			if (err != nil) != tc.reject {
				t.Fatalf("unexpected result: %v", err)
			}

			if mock.calls != tc.wantCalls {
				t.Fatalf(
					"expected %d calls, got %d",
					tc.wantCalls, mock.calls,
				)
			}

			if mock.calls == 0 {
				return
			}

			if mock.id != tc.id {
				t.Fatal("wrong subscription targeted")
			}

			if mock.params == nil ||
				mock.params.CancelAt == nil ||
				mock.params.ProrationBehavior == nil {
				t.Fatal("missing cancellation parameters")
			}

			expected := tc.end

			if tc.existing != nil &&
				tc.existing.Before(expected) {
				expected = *tc.existing
			}

			if *mock.params.CancelAt != expected.Unix() {
				t.Fatal("incorrect cancellation deadline")
			}

			if *mock.params.ProrationBehavior != "none" {
				t.Fatal("unexpected proration requested")
			}
		})
	}
}
