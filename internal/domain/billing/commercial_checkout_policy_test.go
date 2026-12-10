package billing

import (
	"context"
	"errors"
	"testing"
)

func TestCommercialCheckoutPromotionProtection(t *testing.T) {
	cases := []struct {
		name     string
		code     string
		rejected bool
	}{
		{"empty_code_allowed", "", false},
		{"whitespace_only_allowed", "   ", false},
		{"launch_code_rejected", "LAUNCH20", true},
		{"free_subscription_code_rejected", "FREE100", true},
		{"stripe_coupon_id_rejected", "coupon_example", true},
		{"stripe_promotion_id_rejected", "promo_example", true},
		{"referral_code_rejected", "REFERRAL123", true},
		{"mixed_case_code_rejected", "Launch20", true},
		{"multiple_codes_rejected", "LAUNCH20,FREE100", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateCommercialCheckoutPromoCode(tc.code)

			if tc.rejected {
				if !errors.Is(err, ErrInvalidInput) {
					t.Fatalf("expected invalid input, got %v", err)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}

	t.Run("checkout_rejects_before_external_operations", func(t *testing.T) {
		service := &Service{}

		response, err := service.CreateCheckoutSession(
			context.Background(),
			1,
			CreateCheckoutSessionRequest{
				PlanID:    1,
				PromoCode: "UNAUTHORIZED100",
			},
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected invalid input, got %v", err)
		}

		if response != nil {
			t.Fatal("unauthorized checkout returned a session")
		}
	})
}
