package jobpulse

import (
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/subscriptions"
)

func TestCommercialPromotionalJobPulse(t *testing.T) {
	promotional := func() subscriptions.Entitlements {
		return subscriptions.Entitlements{
			PlanType:         "solo",
			RoleType:         "cleaner",
			SubscriptionTier: "standard",
			Status:           "promotional",
			IsPromotional:    true,
			JobPulseEnabled:  true,
		}
	}

	t.Run("solo_standard_promotion", func(t *testing.T) {
		access := promotional()

		if !jobPulseAccessAllowed(&access) {
			t.Fatal("eligible Solo promotion denied")
		}
	})

	t.Run("cross_family_and_role_rejected", func(t *testing.T) {
		for _, family := range []string{
			"duo",
			"small_team",
			"company",
			"recruiter",
			"household",
			"business_client",
		} {
			access := promotional()
			access.PlanType = family

			if jobPulseAccessAllowed(&access) {
				t.Fatalf("invalid family accepted: %s", family)
			}
		}

		access := promotional()
		access.RoleType = "client"

		if jobPulseAccessAllowed(&access) {
			t.Fatal("cross-role access accepted")
		}
	})

	t.Run("invalid_promotion_rejected", func(t *testing.T) {
		changes := []func(*subscriptions.Entitlements){
			func(e *subscriptions.Entitlements) {
				e.IsPromotional = false
			},
			func(e *subscriptions.Entitlements) {
				e.IsActive = true
			},
			func(e *subscriptions.Entitlements) {
				e.IsTrial = true
			},
			func(e *subscriptions.Entitlements) {
				e.Status = "expired"
			},
			func(e *subscriptions.Entitlements) {
				e.SubscriptionTier = "premium"
			},
		}

		for i, change := range changes {
			access := promotional()
			change(&access)

			if jobPulseAccessAllowed(&access) {
				t.Fatalf("invalid promotion accepted: %d", i)
			}
		}
	})

	t.Run("disabled_and_free_access_rejected", func(t *testing.T) {
		access := promotional()
		access.JobPulseEnabled = false

		if jobPulseAccessAllowed(&access) {
			t.Fatal("disabled feature accepted")
		}

		access = promotional()
		access.IsPromotional = false
		access.Status = "expired"

		if jobPulseAccessAllowed(&access) {
			t.Fatal("expired free account accepted")
		}

		if jobPulseAccessAllowed(nil) {
			t.Fatal("nil entitlement accepted")
		}
	})

	t.Run("paid_and_trial_access_preserved", func(t *testing.T) {
		for _, trial := range []bool{false, true} {
			access := subscriptions.Entitlements{
				PlanType:         "solo",
				RoleType:         "cleaner",
				SubscriptionTier: "standard",
				IsActive:         !trial,
				IsTrial:          trial,
				JobPulseEnabled:  true,
			}

			if !jobPulseAccessAllowed(&access) {
				t.Fatal("existing paid or trial access rejected")
			}
		}
	})
}
