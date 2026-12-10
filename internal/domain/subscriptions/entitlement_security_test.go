package subscriptions

import (
	"context"
	"testing"
)

func TestEntitlementSecurityValidFamilies(t *testing.T) {
	cases := []struct {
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

	for _, tc := range cases {
		t.Run(tc.family, func(t *testing.T) {
			plan := &SubscriptionPlan{
				ID:       1,
				PlanType: tc.family,
				RoleType: tc.role,
				IsActive: true,
			}

			if !eligibleEntitlementPlan(plan) {
				t.Fatal("valid family rejected")
			}
		})
	}
}

func TestEntitlementSecurityInvalidFamilies(t *testing.T) {
	cases := []struct {
		name   string
		family string
		role   string
	}{
		{"household_as_cleaner", "household", "cleaner"},
		{"solo_as_client", "solo", "client"},
		{"company_as_recruiter", "company", "recruiter"},
		{"recruiter_as_company", "recruiter", "company"},
		{"duo_as_company", "duo", "company"},
		{"team_as_client", "small_team", "client"},
		{"unknown_family", "premium", "cleaner"},
		{"unknown_role", "solo", "admin"},
		{"empty_family", "", "cleaner"},
		{"empty_role", "solo", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := &SubscriptionPlan{
				ID:       1,
				PlanType: tc.family,
				RoleType: tc.role,
				IsActive: true,
			}

			if eligibleEntitlementPlan(plan) {
				t.Fatal("invalid family accepted")
			}
		})
	}
}

func TestEntitlementSecurityInactivePlans(t *testing.T) {
	cases := []struct {
		name string
		plan *SubscriptionPlan
	}{
		{"nil_plan", nil},
		{"zero_plan_id", &SubscriptionPlan{
			RoleType: "cleaner",
			PlanType: "solo",
			IsActive: true,
		}},
		{"inactive_solo", &SubscriptionPlan{
			ID:       11,
			RoleType: "cleaner",
			PlanType: "solo",
		}},
		{"inactive_company", &SubscriptionPlan{
			ID:       3,
			RoleType: "company",
			PlanType: "company",
		}},
		{"inactive_recruiter", &SubscriptionPlan{
			ID:       18,
			RoleType: "recruiter",
			PlanType: "recruiter",
		}},
		{"inactive_household", &SubscriptionPlan{
			ID:       9,
			RoleType: "client",
			PlanType: "household",
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if eligibleEntitlementPlan(tc.plan) {
				t.Fatal("ineligible plan accepted")
			}
		})
	}
}

func TestEntitlementSecurityDeniedBenefits(t *testing.T) {
	cases := []struct {
		name   string
		status string
		active bool
		family string
		role   string
	}{
		{"inactive_paid", "active", false, "solo", "cleaner"},
		{"inactive_trial", "trial", false, "solo", "cleaner"},
		{"wrong_paid_family", "active", true, "company", "client"},
		{"wrong_trial_family", "trial", true, "recruiter", "cleaner"},
		{"expired", "expired", true, "company", "company"},
		{"cancelled", "cancelled", true, "company", "company"},
		{"past_due", "past_due", true, "company", "company"},
		{"unknown_status", "unknown", true, "solo", "cleaner"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			planID := uint(3)

			repo := &MockRepository{
				subscription: &UserSubscription{
					ID:     1,
					UserID: 10,
					PlanID: &planID,
					Status: tc.status,
				},
				plan: &SubscriptionPlan{
					ID:                           planID,
					PlanType:                     tc.family,
					RoleType:                     tc.role,
					IsActive:                     tc.active,
					ApplicationLimit:             999999,
					JobPostLimit:                 999999,
					PostingIncluded:              true,
					AnalyticsEnabled:             true,
					TeamManagement:               true,
					RecruitmentTools:             true,
					JobPulseEnabled:              true,
					RebookingEnabled:             true,
					MyCleanersEnabled:            true,
					CompanyProfile:               true,
					SharedTeamProfile:            true,
					ApplicantManagement:          true,
					IncludePermanentSeats:        3,
					ExtraPermanentSeatPricePence: 299,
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
				t.Fatal("expected entitlement response")
			}

			if result.IsActive ||
				result.IsTrial ||
				result.CanApply ||
				result.CanPostJob ||
				result.PostingIncluded ||
				result.AnalyticsEnabled ||
				result.TeamManagement ||
				result.RecruitmentTools ||
				result.JobPulseEnabled ||
				result.RebookingEnabled ||
				result.MyCleanersEnabled ||
				result.CompanyProfile ||
				result.SharedTeamProfile ||
				result.ApplicantManagement {
				t.Fatal("ineligible subscription granted benefits")
			}

			if result.ApplicationLimit != 0 ||
				result.JobPostLimit != 0 ||
				result.IncludePermanentSeats != 0 ||
				result.ExtraPermanentSeatPricePence != 0 {
				t.Fatal("ineligible subscription granted allowances")
			}
		})
	}
}
