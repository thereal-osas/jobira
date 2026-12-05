package billing

import (
	"github.com/stripe/stripe-go/v86"
	"testing"
)

func TestCompanySeatPeriodIntegration(t *testing.T) {
	cases := []struct {
		name    string
		items   []*stripe.SubscriptionItem
		hasMore bool
		valid   bool
	}{
		{"base_only", []*stripe.SubscriptionItem{
			{CurrentPeriodStart: 100, CurrentPeriodEnd: 200},
		}, false, true},
		{"aligned_seats", []*stripe.SubscriptionItem{
			{CurrentPeriodStart: 100, CurrentPeriodEnd: 200},
			{CurrentPeriodStart: 100, CurrentPeriodEnd: 200},
		}, false, true},
		{"different_start", []*stripe.SubscriptionItem{
			{CurrentPeriodStart: 100, CurrentPeriodEnd: 200},
			{CurrentPeriodStart: 110, CurrentPeriodEnd: 200},
		}, false, false},
		{"different_end", []*stripe.SubscriptionItem{
			{CurrentPeriodStart: 100, CurrentPeriodEnd: 200},
			{CurrentPeriodStart: 100, CurrentPeriodEnd: 210},
		}, false, false},
		{"nil_seat", []*stripe.SubscriptionItem{
			{CurrentPeriodStart: 100, CurrentPeriodEnd: 200},
			nil,
		}, false, false},
		{"incomplete_items", []*stripe.SubscriptionItem{
			{CurrentPeriodStart: 100, CurrentPeriodEnd: 200},
		}, true, false},
		{"invalid_chronology", []*stripe.SubscriptionItem{
			{CurrentPeriodStart: 200, CurrentPeriodEnd: 100},
		}, false, false},
		{"zero_start", []*stripe.SubscriptionItem{
			{CurrentPeriodStart: 0, CurrentPeriodEnd: 200},
		}, false, false},
		{"missing_items", nil, false, false},
		{"nil_first_item", []*stripe.SubscriptionItem{
			nil,
		}, false, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			subscription := &stripe.Subscription{
				Items: &stripe.SubscriptionItemList{
					ListMeta: stripe.ListMeta{
						HasMore: tc.hasMore,
					},
					Data: tc.items,
				},
			}

			start, end, err := subscriptionPeriod(subscription)

			if tc.valid {
				if err != nil ||
					start.Unix() != 100 ||
					end.Unix() != 200 {
					t.Fatalf("unexpected period: %v %v %v", start, end, err)
				}
				return
			}

			if err == nil {
				t.Fatal("invalid subscription period accepted")
			}
		})
	}
}
