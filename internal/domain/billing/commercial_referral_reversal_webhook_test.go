package billing

import (
	"testing"

	"github.com/stripe/stripe-go/v86"
)

func TestCommercialStripeRefundClassification(t *testing.T) {
	tests := []struct {
		name   string
		charge *stripe.Charge
		want   bool
	}{
		{
			"full_refund",
			&stripe.Charge{
				Paid: true, Captured: true,
				Refunded:       true,
				AmountCaptured: 899,
				AmountRefunded: 899,
			},
			true,
		},
		{
			"partial_refund",
			&stripe.Charge{
				Paid: true, Captured: true,
				AmountCaptured: 899,
				AmountRefunded: 100,
			},
			false,
		},
		{
			"inconsistent_refund",
			&stripe.Charge{
				Paid: true, Captured: true,
				Refunded:       true,
				AmountCaptured: 899,
				AmountRefunded: 100,
			},
			false,
		},
		{
			"zero_value",
			&stripe.Charge{
				Paid: true, Captured: true,
				Refunded: true,
			},
			false,
		},
		{
			"unpaid_charge",
			&stripe.Charge{
				Captured: true, Refunded: true,
				AmountCaptured: 899,
				AmountRefunded: 899,
			},
			false,
		},
		{"missing_charge", nil, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := commercialChargeFullyRefunded(tc.charge); got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

func TestCommercialStripeDisputeClassification(t *testing.T) {
	tests := []struct {
		name    string
		dispute *stripe.Dispute
		want    bool
	}{
		{
			"lost_dispute",
			&stripe.Dispute{Status: "lost", Amount: 899},
			true,
		},
		{
			"won_dispute",
			&stripe.Dispute{Status: "won", Amount: 899},
			false,
		},
		{
			"pending_dispute",
			&stripe.Dispute{Status: "under_review", Amount: 899},
			false,
		},
		{"missing_dispute", nil, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := commercialDisputeLost(tc.dispute); got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}
