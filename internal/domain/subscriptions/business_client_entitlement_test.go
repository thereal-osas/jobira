package subscriptions

import (
	"testing"
	"time"
)

func TestBusinessClientEntitlementSecurity(t *testing.T) {
	now := time.Now().UTC()
	future := now.Add(time.Hour)
	past := now.Add(-time.Hour)
	id := uint(100)
	otherID := uint(101)

	cases := []struct {
		name    string
		role    string
		status  string
		active  bool
		end     *time.Time
		cancel  *time.Time
		planID  *uint
		allowed bool
	}{
		{"valid_paid", "client", "active", true, &future, nil, &id, true},
		{"disabled_paid", "client", "active", false, &future, nil, &id, true},
		{"expired", "client", "active", true, &past, nil, &id, false},
		{"missing_period", "client", "active", true, nil, nil, &id, false},
		{"scheduled_cancel", "client", "active", true, &future, &future, &id, true},
		{"elapsed_cancel", "client", "active", true, &future, &past, &id, false},
		{"failed_payment", "client", "past_due", true, &future, nil, &id, false},
		{"cancelled", "client", "cancelled", true, &future, nil, &id, false},
		{"wrong_role", "recruiter", "active", true, &future, nil, &id, false},
		{"wrong_plan", "client", "active", true, &future, nil, &otherID, false},
		{"missing_plan", "client", "active", true, &future, nil, nil, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := &SubscriptionPlan{
				ID:       id,
				RoleType: tc.role,
				PlanType: PlanTypeBusinessClient,
				IsActive: tc.active,
			}

			sub := &UserSubscription{
				PlanID:           tc.planID,
				Status:           tc.status,
				CurrentPeriodEnd: tc.end,
				CancelAt:         tc.cancel,
			}

			if got := eligibleSubscriptionEntitlement(sub, plan, now); got != tc.allowed {
				t.Fatalf("got %v, want %v", got, tc.allowed)
			}
		})
	}
}
