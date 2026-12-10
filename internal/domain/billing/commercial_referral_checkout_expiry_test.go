package billing

import (
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
)

func TestCommercialCheckoutRecoveryRequired(t *testing.T) {
	now := time.Now().UTC()

	cases := []struct {
		name   string
		status string
		expiry time.Time
		want   bool
	}{
		{
			"01_expired_submitted",
			"submitted",
			now.Add(-time.Minute),
			true,
		},
		{
			"02_active_submitted",
			"submitted",
			now.Add(time.Hour),
			false,
		},
		{
			"03_exact_expiry_boundary",
			"submitted",
			now,
			true,
		},
		{
			"04_expired_reserved",
			"reserved",
			now.Add(-time.Hour),
			false,
		},
		{
			"05_expired_coupon_created",
			"coupon_created",
			now.Add(-time.Hour),
			false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			authorization :=
				&referrals.CommercialPaymentAuthorization{
					Kind:      "checkout",
					Status:    tc.status,
					ExpiresAt: tc.expiry,
				}

			got := commercialCheckoutRecoveryRequired(
				authorization, now,
			)

			if got != tc.want {
				t.Fatalf(
					"recovery decision: got %v want %v",
					got, tc.want,
				)
			}
		})
	}
}
