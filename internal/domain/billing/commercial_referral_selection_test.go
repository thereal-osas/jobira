package billing

import (
	"errors"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
)

func TestCommercialPaymentSelection(t *testing.T) {
	cases := []struct {
		name           string
		released       bool
		permanent      bool
		launchDiscount int64
		family         string
		interval       string
		expected       commercialPaymentSelection
	}{
		{
			"01_release_gate_closed",
			false, true, 0, "solo", "monthly",
			commercialPaymentOrdinary,
		},
		{
			"02_launch_discount_precedence",
			true, true, 180, "solo", "monthly",
			commercialPaymentLaunch,
		},
		{
			"03_permanent_programme_inactive",
			true, false, 0, "solo", "monthly",
			commercialPaymentOrdinary,
		},
		{
			"04_annual_subscription",
			true, true, 0, "solo", "annual",
			commercialPaymentOrdinary,
		},
		{
			"05_eligible_cleaner_families",
			true, true, 0, "solo", "monthly",
			commercialPaymentReferral,
		},
		{
			"06_ineligible_account_families",
			true, true, 0, "household", "monthly",
			commercialPaymentOrdinary,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			actual := selectCommercialPayment(
				tc.released,
				tc.permanent,
				tc.launchDiscount,
				tc.family,
				tc.interval,
			)

			if actual != tc.expected {
				t.Fatalf("expected %s, got %s", tc.expected, actual)
			}

			if tc.name == "05_eligible_cleaner_families" {
				for _, family := range []string{
					"solo", "duo", "small_team", "company",
				} {
					if selectCommercialPayment(
						true, true, 0, family, "monthly",
					) != commercialPaymentReferral {
						t.Fatalf("eligible family denied: %s", family)
					}
				}
			}

			if tc.name == "06_ineligible_account_families" {
				for _, family := range []string{
					"household", "business_client",
					"recruiter", "agency", "",
				} {
					if selectCommercialPayment(
						true, true, 0, family, "monthly",
					) != commercialPaymentOrdinary {
						t.Fatalf("ineligible family accepted: %s", family)
					}
				}
			}
		})
	}
}

func TestCommercialReservationSelection(t *testing.T) {
	t.Run("07_no_available_reward", func(t *testing.T) {
		selection, err := resolveCommercialReservationSelection(
			nil,
			referrals.ErrCommercialDiscountNotAvailable,
		)

		if err != nil || selection != commercialPaymentOrdinary {
			t.Fatalf("unexpected result: %s %v", selection, err)
		}
	})

	t.Run("08_reservation_conflict_or_repository_failure", func(t *testing.T) {
		for _, failure := range []error{
			errors.New("reservation conflict"),
			errors.New("database unavailable"),
			errors.New("serialization failure"),
		} {
			selection, err := resolveCommercialReservationSelection(
				nil, failure,
			)

			if selection != "" || !errors.Is(err, failure) {
				t.Fatalf("failure incorrectly suppressed: %s %v", selection, err)
			}
		}
	})

	t.Run("09_valid_reserved_reward", func(t *testing.T) {
		authorization := &referrals.CommercialPaymentAuthorization{
			RewardID:  10,
			RequestID: "request_10",
		}

		selection, err := resolveCommercialReservationSelection(
			authorization, nil,
		)

		if err != nil || selection != commercialPaymentReferral {
			t.Fatalf("unexpected result: %s %v", selection, err)
		}
	})

	t.Run("10_invalid_reservation_response", func(t *testing.T) {
		for _, authorization := range []*referrals.CommercialPaymentAuthorization{
			nil,
			{},
			{RewardID: 10},
			{RequestID: "request_10"},
		} {
			selection, err := resolveCommercialReservationSelection(
				authorization, nil,
			)

			if selection != "" || !errors.Is(err, ErrWebhookInvalid) {
				t.Fatalf("invalid authorization accepted: %s %v", selection, err)
			}
		}
	})
}
