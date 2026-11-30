package subscriptions

import (
	"context"
	"testing"
	"time"
)

func TestEntitlementSecurityDisabledPlanPaidLifecycle(t *testing.T) {
	now := time.Date(
		2026, time.November, 30,
		12, 0, 0, 0, time.UTC,
	)

	future := now.Add(24 * time.Hour)
	past := now.Add(-time.Hour)
	planID := uint(100)

	families := []struct {
		family string
		role   string
	}{
		{"solo", "cleaner"},
		{"duo", "cleaner"},
		{"small_team", "cleaner"},
		{"company", "company"},
		{"recruiter", "recruiter"},
		{"household", "client"},
	}

	cases := []struct {
		name   string
		status string
		period *time.Time
		cancel *time.Time
		trial  *time.Time
		wrong  bool
		want   bool
	}{
		{
			name:   "valid_paid_period",
			status: "active",
			period: &future,
			want:   true,
		},
		{
			name:   "future_cancellation",
			status: "active",
			period: &future,
			cancel: &future,
			want:   true,
		},
		{
			name:   "expired_paid_period",
			status: "active",
			period: &past,
		},
		{
			name:   "missing_paid_period",
			status: "active",
		},
		{
			name:   "cancellation_deadline_reached",
			status: "active",
			period: &future,
			cancel: &now,
		},
		{
			name:   "failed_payment",
			status: "past_due",
			period: &future,
		},
		{
			name:   "cancelled_subscription",
			status: "cancelled",
			period: &future,
		},
		{
			name:   "disabled_plan_trial",
			status: "trial",
			trial:  &future,
		},
		{
			name:   "invalid_subscription_family",
			status: "active",
			period: &future,
			wrong:  true,
		},
	}

	for _, family := range families {
		for _, tc := range cases {
			t.Run(family.family+"/"+tc.name, func(t *testing.T) {
				plan := &SubscriptionPlan{
					ID:       planID,
					RoleType: family.role,
					PlanType: family.family,
					IsActive: false,
				}

				if tc.wrong {
					plan.RoleType = "invalid_role"
				}

				subscription := &UserSubscription{
					ID:               1,
					UserID:           10,
					PlanID:           &planID,
					Status:           tc.status,
					CurrentPeriodEnd: tc.period,
					CancelAt:         tc.cancel,
					TrialEndsAt:      tc.trial,
				}

				got := eligibleSubscriptionEntitlement(
					subscription,
					plan,
					now,
				)

				if got != tc.want {
					t.Fatalf(
						"access=%v, expected=%v",
						got,
						tc.want,
					)
				}

				serviceNow := time.Now().UTC()
				serviceFuture := serviceNow.Add(24 * time.Hour)
				servicePast := serviceNow.Add(-time.Hour)

				serviceSubscription := *subscription

				translateDeadline := func(value *time.Time) *time.Time {
					if value == nil {
						return nil
					}

					if value.After(now) {
						return &serviceFuture
					}

					return &servicePast
				}

				serviceSubscription.CurrentPeriodEnd =
					translateDeadline(subscription.CurrentPeriodEnd)

				serviceSubscription.CancelAt =
					translateDeadline(subscription.CancelAt)

				serviceSubscription.TrialEndsAt =
					translateDeadline(subscription.TrialEndsAt)

				servicePlan := *plan

				servicePlan.ApplicationLimit = 20
				servicePlan.JobPostLimit = 10
				servicePlan.PostingIncluded = true
				servicePlan.AnalyticsEnabled = true
				servicePlan.TeamManagement = true
				servicePlan.RecruitmentTools = true
				servicePlan.DomesticOnly = true
				servicePlan.JobPulseEnabled = true
				servicePlan.RebookingEnabled = true
				servicePlan.MyCleanersEnabled = true
				servicePlan.CompanyProfile = true
				servicePlan.SharedTeamProfile = true
				servicePlan.ApplicantManagement = true
				servicePlan.IncludePermanentSeats = 3
				servicePlan.ExtraPermanentSeatPricePence = 299

				repo := &MockRepository{
					subscription: &serviceSubscription,
					plan:         &servicePlan,
				}

				result, err := NewService(repo).GetEntitlements(
					context.Background(),
					10,
				)

				if err != nil {
					t.Fatal(err)
				}

				if result == nil {
					t.Fatal("missing service entitlement response")
				}

				benefits := map[string]bool{
					"active":               result.IsActive,
					"applications":         result.CanApply,
					"posting":              result.CanPostJob,
					"posting_included":     result.PostingIncluded,
					"analytics":            result.AnalyticsEnabled,
					"team_management":      result.TeamManagement,
					"recruitment":          result.RecruitmentTools,
					"domestic_only":        result.DomesticOnly,
					"job_pulse":            result.JobPulseEnabled,
					"rebooking":            result.RebookingEnabled,
					"my_cleaners":          result.MyCleanersEnabled,
					"company_profile":      result.CompanyProfile,
					"shared_team_profile":  result.SharedTeamProfile,
					"applicant_management": result.ApplicantManagement,
				}

				for name, enabled := range benefits {
					if enabled != tc.want {
						t.Errorf(
							"service benefit %s=%v, expected=%v",
							name, enabled, tc.want,
						)
					}
				}

				if result.IsTrial {
					t.Error("disabled plan granted trial access")
				}

				if tc.want {
					if result.ApplicationLimit != 20 ||
						result.JobPostLimit != 10 ||
						result.IncludePermanentSeats != 3 ||
						result.ExtraPermanentSeatPricePence != 299 {
						t.Error("paid allowances were not preserved")
					}
				} else {
					if result.ApplicationLimit != 0 ||
						result.JobPostLimit != 0 ||
						result.IncludePermanentSeats != 0 ||
						result.ExtraPermanentSeatPricePence != 0 {
						t.Error("ineligible subscription retained allowances")
					}
				}

				if servicePlan.IsActive {
					t.Error("service mutated disabled plan availability")
				}

				if plan.IsActive {
					t.Fatal("stored plan availability mutated")
				}

				if eligibleEntitlementPlan(plan) {
					t.Fatal("disabled plan accepted by original eligibility guard")
				}
			})
		}
	}
}
