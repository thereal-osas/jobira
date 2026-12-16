package subscriptions

import (
	"context"
	"testing"
	"time"
)

func entitlementTestTimePointer(value time.Time) *time.Time {
	return &value
}

func TestEntitlementLifecyclePaidExpiry(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

	cases := []struct {
		name     string
		expiry   *time.Time
		expected bool
	}{
		{"future", entitlementTestTimePointer(now.Add(time.Hour)), true},
		{"past", entitlementTestTimePointer(now.Add(-time.Hour)), false},
		{"exact_boundary", entitlementTestTimePointer(now), false},
		{"missing", nil, false},
		{"zero_time", entitlementTestTimePointer(time.Time{}), false},
		{"one_nanosecond_remaining", entitlementTestTimePointer(now.Add(time.Nanosecond)), true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			subscription := &UserSubscription{
				Status:           "active",
				CurrentPeriodEnd: tc.expiry,
			}

			if got := effectiveEntitlementAccess(subscription, now); got != tc.expected {
				t.Fatalf("expected %v got %v", tc.expected, got)
			}
		})
	}
}

func TestEntitlementLifecycleTrialExpiry(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

	cases := []struct {
		name     string
		expiry   *time.Time
		expected bool
	}{
		{"valid_trial", entitlementTestTimePointer(now.Add(time.Hour)), true},
		{"expired_trial", entitlementTestTimePointer(now.Add(-time.Hour)), false},
		{"exact_boundary", entitlementTestTimePointer(now), false},
		{"missing_expiry", nil, false},
		{"zero_expiry", entitlementTestTimePointer(time.Time{}), false},
		{"one_nanosecond_remaining", entitlementTestTimePointer(now.Add(time.Nanosecond)), true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			subscription := &UserSubscription{
				Status:         "trial",
				TrialStartedAt: now.Add(-24 * time.Hour),
				TrialEndsAt:    tc.expiry,
			}

			if got := effectiveEntitlementAccess(subscription, now); got != tc.expected {
				t.Fatalf("expected %v got %v", tc.expected, got)
			}
		})
	}
}

func TestEntitlementLifecycleBlockedStatuses(t *testing.T) {
	now := time.Now().UTC()
	future := entitlementTestTimePointer(now.Add(24 * time.Hour))

	statuses := []string{
		"cancelled",
		"expired",
		"past_due",
		"none",
		"unknown",
		"",
	}

	for _, status := range statuses {
		t.Run(status, func(t *testing.T) {
			subscription := &UserSubscription{
				Status:           status,
				CurrentPeriodEnd: future,
				TrialEndsAt:      future,
			}

			if effectiveEntitlementAccess(subscription, now) {
				t.Fatal("blocked status granted access")
			}
		})
	}

	t.Run("nil_subscription", func(t *testing.T) {
		if effectiveEntitlementAccess(nil, now) {
			t.Fatal("nil subscription granted access")
		}
	})
}

func TestEntitlementLifecycleServiceIntegration(t *testing.T) {
	now := time.Now().UTC()
	future := entitlementTestTimePointer(now.Add(24 * time.Hour))
	past := entitlementTestTimePointer(now.Add(-24 * time.Hour))

	cases := []struct {
		name      string
		status    string
		periodEnd *time.Time
		trialEnd  *time.Time
		expected  bool
	}{
		{"valid_paid", "active", future, nil, true},
		{"expired_paid", "active", past, nil, false},
		{"missing_paid_expiry", "active", nil, nil, false},
		{"valid_trial", "trial", nil, future, true},
		{"expired_trial", "trial", nil, past, false},
		{"missing_trial_expiry", "trial", nil, nil, false},
		{"paid_cannot_use_trial_expiry", "active", nil, future, false},
		{"trial_cannot_use_paid_expiry", "trial", future, nil, false},
		{"cancelled_with_future_expiry", "cancelled", future, nil, false},
		{"past_due_with_future_expiry", "past_due", future, nil, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			planID := uint(11)

			repo := &MockRepository{
				subscription: &UserSubscription{
					ID:               1,
					UserID:           10,
					PlanID:           &planID,
					Status:           tc.status,
					CurrentPeriodEnd: tc.periodEnd,
					TrialStartedAt:   now.Add(-24 * time.Hour),
					TrialEndsAt:      tc.trialEnd,
				},
				plan: &SubscriptionPlan{
					ID:                    planID,
					RoleType:              "cleaner",
					PlanType:              "solo",
					IsActive:              true,
					ApplicationLimit:      999999,
					JobPostLimit:          999999,
					PostingIncluded:       true,
					AnalyticsEnabled:      true,
					JobPulseEnabled:       true,
					RebookingEnabled:      true,
					IncludePermanentSeats: 1,
				},
			}

			result, err := NewService(repo).GetEntitlements(
				context.Background(),
				10,
			)

			if err != nil {
				t.Fatal(err)
			}

			if result == nil {
				t.Fatal("missing entitlement response")
			}

			if result.CanApply != tc.expected ||
				result.CanPostJob != tc.expected ||
				result.PostingIncluded != tc.expected ||
				result.AnalyticsEnabled != tc.expected ||
				result.JobPulseEnabled != tc.expected ||
				result.RebookingEnabled != tc.expected {
				t.Fatal("incorrect lifecycle entitlement access")
			}

			if result.IsActive != (tc.expected && tc.status == "active") ||
				result.IsTrial != (tc.expected && tc.status == "trial") {
				t.Fatal("incorrect effective access flags")
			}

			if !tc.expected &&
				(result.ApplicationLimit != 0 ||
					result.JobPostLimit != 0 ||
					result.IncludePermanentSeats != 0) {
				t.Fatal("expired subscription retained allowances")
			}
		})
	}
}
