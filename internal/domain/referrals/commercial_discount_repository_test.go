package referrals

import (
	"testing"
	"time"
)

func TestCommercialDiscountRepositoryEvidence(t *testing.T) {
	now := time.Date(
		2027, 8, 1, 12, 0, 0, 0, time.UTC,
	)

	valid := commercialDiscountConsumption{
		RewardID:            1,
		BeneficiaryUserID:   2,
		ReservationKey:      "referral-renewal-in_Test",
		InvoiceID:           "in_Test",
		BasePricePence:      899,
		DiscountAmountPence: 180,
		AmountPaidPence:     719,
		PaidAt:              now.Add(-time.Minute),
	}

	t.Run("01_reservation_identity", func(t *testing.T) {
		if err := validateCommercialDiscountReservation(
			2, "referral_checkout_123",
		); err != nil {
			t.Fatal(err)
		}

		for _, key := range []string{
			"", " ", "invalid/key", "invalid.key",
		} {
			if validateCommercialDiscountReservation(
				2, key,
			) == nil {
				t.Fatalf("invalid reservation accepted: %q", key)
			}
		}

		if validateCommercialDiscountReservation(
			0, "valid_key",
		) == nil {
			t.Fatal("missing beneficiary accepted")
		}
	})

	t.Run("02_reward_kind", func(t *testing.T) {
		for _, kind := range []string{
			"welcome", "earned",
		} {
			if !validCommercialDiscountRewardKind(kind) {
				t.Fatalf("valid reward rejected: %s", kind)
			}
		}

		for _, kind := range []string{
			"", "cash", "credit", "free_month",
		} {
			if validCommercialDiscountRewardKind(kind) {
				t.Fatalf("invalid reward accepted: %s", kind)
			}
		}
	})

	t.Run("03_exact_discount_catalogue", func(t *testing.T) {
		cases := []struct {
			base     int64
			discount int64
			payable  int64
		}{
			{899, 180, 719},
			{1199, 240, 959},
			{1499, 300, 1199},
			{2000, 400, 1600},
			{2500, 500, 2000},
			{2499, 500, 1999},
			{2999, 600, 2399},
		}

		for _, tc := range cases {
			evidence := valid
			evidence.BasePricePence = tc.base
			evidence.DiscountAmountPence = tc.discount
			evidence.AmountPaidPence = tc.payable

			if err := validateCommercialDiscountConsumption(
				evidence, now,
			); err != nil {
				t.Fatalf("valid catalogue rejected: %+v %v",
					tc, err)
			}
		}
	})

	t.Run("04_invalid_discount_arithmetic", func(t *testing.T) {
		cases := []commercialDiscountConsumption{
			valid, valid, valid, valid, valid, valid,
		}

		cases[0].DiscountAmountPence = 179
		cases[1].DiscountAmountPence = 181
		cases[2].AmountPaidPence = 718
		cases[3].AmountPaidPence = 720
		cases[4].BasePricePence = 0
		cases[5].BasePricePence = 2147483648

		for _, evidence := range cases {
			if validateCommercialDiscountConsumption(
				evidence, now,
			) == nil {
				t.Fatalf("invalid arithmetic accepted: %+v",
					evidence)
			}
		}
	})

	t.Run("05_payment_binding_boundaries", func(t *testing.T) {
		cases := []commercialDiscountConsumption{
			valid, valid, valid, valid, valid, valid,
		}

		cases[0].RewardID = 0
		cases[1].BeneficiaryUserID = 0
		cases[2].ReservationKey = ""
		cases[3].InvoiceID = "cus_Test"
		cases[4].PaidAt = time.Time{}
		cases[5].PaidAt = now.Add(time.Second)

		for _, evidence := range cases {
			if validateCommercialDiscountConsumption(
				evidence, now,
			) == nil {
				t.Fatalf("invalid evidence accepted: %+v",
					evidence)
			}
		}
	})
}
