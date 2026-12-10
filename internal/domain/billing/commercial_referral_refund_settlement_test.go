package billing

import "testing"

func TestCommercialSettledRefundTotal(t *testing.T) {
	cases := []struct {
		name     string
		captured int64
		amounts  []int64
		expected bool
	}{
		{"full_refund", 719, []int64{719}, true},
		{"multiple_settled_refunds", 719, []int64{300, 419}, true},
		{"partial_refund", 719, []int64{300}, false},
		{"no_settled_refunds", 719, nil, false},
		{"over_refunded", 719, []int64{720}, false},
		{"combined_over_refund", 719, []int64{400, 400}, false},
		{"negative_refund", 719, []int64{-1, 720}, false},
		{"zero_refund", 719, []int64{0, 719}, false},
		{"zero_capture", 0, nil, false},
		{"negative_capture", -719, nil, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			actual := commercialSettledRefundTotal(
				tc.captured,
				tc.amounts,
			)

			if actual != tc.expected {
				t.Fatalf(
					"expected %v, got %v",
					tc.expected,
					actual,
				)
			}
		})
	}
}
