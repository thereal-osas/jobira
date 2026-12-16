package subscriptions

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestCancellationSecurityBoundary(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	future := entitlementTestTimePointer(now.Add(24 * time.Hour))

	cases := []struct {
		name     string
		cancelAt *time.Time
		expected bool
	}{
		{"not_scheduled", nil, true},
		{"future", entitlementTestTimePointer(now.Add(time.Hour)), true},
		{"past", entitlementTestTimePointer(now.Add(-time.Hour)), false},
		{"exact_boundary", entitlementTestTimePointer(now), false},
		{"zero_timestamp", entitlementTestTimePointer(time.Time{}), false},
		{"one_nanosecond_remaining", entitlementTestTimePointer(now.Add(time.Nanosecond)), true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			subscription := &UserSubscription{
				Status:           "active",
				CurrentPeriodEnd: future,
				CancelAt:         tc.cancelAt,
			}

			if got := effectiveEntitlementAccess(subscription, now); got != tc.expected {
				t.Fatalf("expected %v got %v", tc.expected, got)
			}
		})
	}
}

func TestCancellationSecurityLifecycle(t *testing.T) {
	now := time.Now().UTC()
	future := entitlementTestTimePointer(now.Add(time.Hour))
	past := entitlementTestTimePointer(now.Add(-time.Hour))

	cases := []struct {
		name     string
		status   string
		expiry   *time.Time
		cancelAt *time.Time
		expected bool
	}{
		{"paid_period_preserved", "active", future, future, true},
		{"paid_cancellation_reached", "active", future, past, false},
		{"paid_expiry_reached", "active", past, future, false},
		{"paid_missing_expiry", "active", nil, future, false},
		{"trial_preserved", "trial", future, future, true},
		{"trial_cancellation_reached", "trial", future, past, false},
		{"trial_expired", "trial", past, future, false},
		{"cancelled_status", "cancelled", future, nil, false},
		{"past_due_status", "past_due", future, nil, false},
		{"cancellation_reversed", "active", future, nil, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			subscription := &UserSubscription{
				Status:           tc.status,
				CurrentPeriodEnd: tc.expiry,
				TrialStartedAt:   now.Add(-24 * time.Hour),
				TrialEndsAt:      tc.expiry,
				CancelAt:         tc.cancelAt,
			}

			if got := effectiveEntitlementAccess(subscription, now); got != tc.expected {
				t.Fatalf("expected %v got %v", tc.expected, got)
			}
		})
	}
}

func TestCancellationSecurityRepository(t *testing.T) {
	now := time.Now().UTC()

	cases := []struct {
		name     string
		cancelAt *time.Time
	}{
		{"null", nil},
		{"future", entitlementTestTimePointer(now.Add(time.Hour))},
		{"past", entitlementTestTimePointer(now.Add(-time.Hour))},
		{"exact_timestamp", entitlementTestTimePointer(now)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repository, mock := newSubscriptionRepositoryTest(t)
			defer repository.db.Close()

			mock.ExpectQuery(
				`(?s)SELECT.*current_period_end,\s*cancel_at,\s*created_at.*FROM user_subscriptions.*WHERE user_id = \$1`,
			).
				WithArgs(uint(10)).
				WillReturnRows(
					sqlmock.NewRows(subscriptionColumns()).AddRow(
						5,
						10,
						11,
						"active",
						now,
						nil,
						now,
						now.Add(24*time.Hour),
						tc.cancelAt,
						now,
						now,
					),
				)

			result, err := repository.GetByUserID(
				context.Background(), 10,
			)

			if err != nil {
				t.Fatal(err)
			}

			if result == nil || result.UserID != 10 {
				t.Fatal("subscription ownership mismatch")
			}

			if tc.cancelAt == nil {
				if result.CancelAt != nil {
					t.Fatal("unexpected cancellation date")
				}
			} else if result.CancelAt == nil ||
				!result.CancelAt.Equal(*tc.cancelAt) {
				t.Fatal("cancellation timestamp mismatch")
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCancellationSecurityEntitlements(t *testing.T) {
	now := time.Now().UTC()
	future := entitlementTestTimePointer(now.Add(24 * time.Hour))
	past := entitlementTestTimePointer(now.Add(-24 * time.Hour))

	families := []struct {
		name string
		role string
	}{
		{"solo", "cleaner"},
		{"duo", "cleaner"},
		{"small_team", "cleaner"},
		{"company", "company"},
		{"recruiter", "recruiter"},
		{"household", "client"},
	}

	for _, family := range families {
		for _, cancelled := range []bool{false, true} {
			name := family.name + "_retained"
			cancelAt := future

			if cancelled {
				name = family.name + "_revoked"
				cancelAt = past
			}

			t.Run(name, func(t *testing.T) {
				planID := uint(11)

				repo := &MockRepository{
					subscription: &UserSubscription{
						ID:               1,
						UserID:           10,
						PlanID:           &planID,
						Status:           "active",
						CurrentPeriodEnd: future,
						CancelAt:         cancelAt,
					},
					plan: &SubscriptionPlan{
						ID:               planID,
						RoleType:         family.role,
						PlanType:         family.name,
						IsActive:         true,
						PostingIncluded:  true,
						AnalyticsEnabled: true,
						JobPostLimit:     999999,
					},
				}

				result, err := NewService(repo).GetEntitlements(
					context.Background(), 10,
				)

				if err != nil {
					t.Fatal(err)
				}

				if result == nil {
					t.Fatal("missing entitlement response")
				}

				expected := !cancelled

				if result.IsActive != expected ||
					result.CanPostJob != expected ||
					result.PostingIncluded != expected ||
					result.AnalyticsEnabled != expected {
					t.Fatal("incorrect cancellation access")
				}

				if cancelled && result.JobPostLimit != 0 {
					t.Fatal("cancelled subscription retained allowances")
				}

				if !cancelled && result.JobPostLimit != 999999 {
					t.Fatal("valid subscription lost allowances")
				}
			})
		}
	}
}
