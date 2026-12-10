package subscriptions

import (
	"context"
	"testing"
	"time"
)

func TestFailedPaymentSecurityAllFamilies(t *testing.T) {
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

	statuses := []string{
		"past_due",
		"unpaid",
		"incomplete_expired",
	}

	for _, family := range families {
		for _, status := range statuses {
			t.Run(family.family+"/"+status, func(t *testing.T) {
				planID := uint(100)
				future := time.Now().UTC().Add(30 * 24 * time.Hour)

				repo := &MockRepository{
					subscription: &UserSubscription{
						ID:               1,
						UserID:           10,
						PlanID:           &planID,
						Status:           "active",
						CurrentPeriodEnd: &future,
						TrialEndsAt:      &future,
					},
					plan: &SubscriptionPlan{
						ID:                           planID,
						PlanType:                     family.family,
						RoleType:                     family.role,
						IsActive:                     true,
						ApplicationLimit:             999999,
						JobPostLimit:                 999999,
						PostingIncluded:              true,
						AnalyticsEnabled:             true,
						TeamManagement:               true,
						RecruitmentTools:             true,
						DomesticOnly:                 true,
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

				service := NewService(repo)
				ctx := context.Background()

				active, err := service.GetEntitlements(ctx, 10)
				if err != nil {
					t.Fatal(err)
				}

				if active == nil ||
					!active.IsActive ||
					!active.AnalyticsEnabled ||
					!active.PostingIncluded ||
					active.IncludePermanentSeats != 3 {
					t.Fatal("active positive control failed")
				}

				repo.subscription.Status = status

				result, err := service.GetEntitlements(ctx, 10)
				if err != nil {
					t.Fatal(err)
				}

				if result == nil {
					t.Fatal("missing entitlement response")
				}

				if result.Status != status {
					t.Fatalf("unexpected status: %q", result.Status)
				}

				if result.IsActive ||
					result.IsTrial ||
					result.CanApply ||
					result.CanPostJob ||
					result.PostingIncluded ||
					result.AnalyticsEnabled ||
					result.TeamManagement ||
					result.RecruitmentTools ||
					result.DomesticOnly ||
					result.JobPulseEnabled ||
					result.RebookingEnabled ||
					result.MyCleanersEnabled ||
					result.CompanyProfile ||
					result.SharedTeamProfile ||
					result.ApplicantManagement {
					t.Fatalf("failed payment retained benefits: %+v", result)
				}

				if result.ApplicationLimit != 0 ||
					result.JobPostLimit != 0 ||
					result.IncludePermanentSeats != 0 ||
					result.ExtraPermanentSeatPricePence != 0 {
					t.Fatalf("failed payment retained allowances: %+v", result)
				}

				if result.PlanID != planID ||
					result.PlanType != family.family {
					t.Fatal("subscription identity was not preserved")
				}

				repo.subscription.Status = "active"

				restored, err := service.GetEntitlements(ctx, 10)
				if err != nil {
					t.Fatal(err)
				}

				if restored == nil ||
					!restored.IsActive ||
					!restored.AnalyticsEnabled ||
					!restored.PostingIncluded ||
					restored.IncludePermanentSeats != 3 {
					t.Fatal("restored active entitlement unavailable")
				}
			})
		}
	}
}
