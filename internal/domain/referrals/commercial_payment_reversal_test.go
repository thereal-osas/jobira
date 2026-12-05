package referrals

import "testing"

func TestCommercialPaymentReversalEvidence(t *testing.T) {
	valid := CommercialPaymentReversalEvidence{
		InvoiceID:      "in_verified",
		CustomerID:     "cus_verified",
		SubscriptionID: "sub_verified",
		FullyRefunded:  true,
		StripeVerified: true,
	}

	tests := []struct {
		name    string
		mutate  func(*CommercialPaymentReversalEvidence)
		wantErr bool
	}{
		{
			"verified_full_refund",
			func(e *CommercialPaymentReversalEvidence) {},
			false,
		},
		{
			"verified_lost_dispute",
			func(e *CommercialPaymentReversalEvidence) {
				e.FullyRefunded = false
				e.DisputeLost = true
			},
			false,
		},
		{
			"unverified_event",
			func(e *CommercialPaymentReversalEvidence) {
				e.StripeVerified = false
			},
			true,
		},
		{
			"missing_invoice",
			func(e *CommercialPaymentReversalEvidence) {
				e.InvoiceID = ""
			},
			true,
		},
		{
			"invalid_invoice",
			func(e *CommercialPaymentReversalEvidence) {
				e.InvoiceID = "cus_wrong"
			},
			true,
		},
		{
			"missing_customer",
			func(e *CommercialPaymentReversalEvidence) {
				e.CustomerID = ""
			},
			true,
		},
		{
			"missing_subscription",
			func(e *CommercialPaymentReversalEvidence) {
				e.SubscriptionID = ""
			},
			true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			evidence := valid
			tc.mutate(&evidence)

			err := validateCommercialPaymentReversal(evidence)

			if (err != nil) != tc.wantErr {
				t.Fatalf("unexpected validation result: %v", err)
			}
		})
	}
}

func TestCommercialPaymentReversalReason(t *testing.T) {
	tests := []struct {
		name    string
		refund  bool
		dispute bool
		want    string
	}{
		{"partial_refund_no_reversal", false, false, ""},
		{"full_refund", true, false, "full_refund"},
		{"lost_dispute", false, true, "lost_dispute"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := commercialPaymentReversalReason(
				tc.refund, tc.dispute,
			)

			if got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}
