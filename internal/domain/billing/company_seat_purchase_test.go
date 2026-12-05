package billing

import (
	"testing"
	"time"

	"github.com/stripe/stripe-go/v86"
)

func TestCompanySeatPurchasePreparation(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	start := now.AddDate(0, 0, -10)
	end := start.AddDate(0, 1, 0)

	type fixture struct {
		account      *companySeatPurchaseAccount
		plan         *companySeatBillingPlan
		subscription *stripe.Subscription
		resolved     *resolvedCompanySeatItems
		quantity     int64
	}

	cases := []struct {
		name   string
		valid  bool
		mutate func(*fixture)
	}{
		{
			name:  "first_monthly_purchase",
			valid: true,
		},
		{
			name:  "existing_seat_increase",
			valid: true,
			mutate: func(f *fixture) {
				f.resolved.Quantity = 2
				f.resolved.SeatItemID = "si_seat"
				f.resolved.SeatPriceID = "price_seat"
			},
		},
		{
			name:  "annual_company_premium",
			valid: true,
			mutate: func(f *fixture) {
				f.plan.Tier = "premium"
				f.plan.Interval = "annual"
				f.plan.SeatAmountPence = 2990
				f.resolved.Interval = "annual"

				annualEnd := start.AddDate(1, 0, 0)
				f.account.PeriodEnd = annualEnd
				f.subscription.Items.Data[0].CurrentPeriodEnd =
					annualEnd.Unix()
			},
		},
		{
			name: "wrong_customer",
			mutate: func(f *fixture) {
				f.subscription.Customer.ID = "cus_other"
			},
		},
		{
			name: "wrong_subscription",
			mutate: func(f *fixture) {
				f.subscription.ID = "sub_other"
			},
		},
		{
			name: "ineligible_account_family",
			mutate: func(f *fixture) {
				f.plan.Family = "small_team"
			},
		},
		{
			name: "inactive_seat_price",
			mutate: func(f *fixture) {
				f.plan.SeatPriceActive = false
			},
		},
		{
			name: "scheduled_cancellation",
			mutate: func(f *fixture) {
				f.subscription.CancelAtPeriodEnd = true
			},
		},
		{
			name: "unpaid_subscription",
			mutate: func(f *fixture) {
				f.subscription.Status =
					stripe.SubscriptionStatusPastDue
			},
		},
		{
			name: "quantity_reduction_rejected",
			mutate: func(f *fixture) {
				f.resolved.Quantity = 5
				f.resolved.SeatItemID = "si_seat"
				f.resolved.SeatPriceID = "price_seat"
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := fixture{
				account: &companySeatPurchaseAccount{
					UserID:         10,
					PlanID:         20,
					CustomerID:     "cus_company",
					SubscriptionID: "sub_company",
					BasePriceID:    "price_base",
					PeriodEnd:      end,
				},
				plan: &companySeatBillingPlan{
					PlanID:          20,
					Family:          "company",
					Tier:            "standard",
					Interval:        "monthly",
					BasePriceID:     "price_base",
					SeatPriceID:     "price_seat",
					SeatAmountPence: 299,
					SeatCurrency:    "gbp",
					SeatPriceActive: true,
				},
				subscription: &stripe.Subscription{
					ID: "sub_company",
					Customer: &stripe.Customer{
						ID: "cus_company",
					},
					Status: stripe.SubscriptionStatusActive,
					Items: &stripe.SubscriptionItemList{
						Data: []*stripe.SubscriptionItem{
							{
								CurrentPeriodStart: start.Unix(),
								CurrentPeriodEnd:   end.Unix(),
							},
						},
					},
				},
				resolved: &resolvedCompanySeatItems{
					PlanID:      20,
					Interval:    "monthly",
					BasePriceID: "price_base",
				},
				quantity: 3,
			}

			if tc.mutate != nil {
				tc.mutate(&f)
			}

			result, err := prepareCompanySeatPurchase(
				f.account,
				f.plan,
				f.subscription,
				f.resolved,
				f.quantity,
				now,
			)

			if !tc.valid {
				if err == nil || result != nil {
					t.Fatalf(
						"invalid purchase accepted: %+v %v",
						result, err,
					)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if result == nil ||
				result.UserID != f.account.UserID ||
				result.PlanID != f.plan.PlanID ||
				result.CustomerID != f.account.CustomerID ||
				result.SubscriptionID != f.account.SubscriptionID ||
				result.SeatPriceID != f.plan.SeatPriceID ||
				result.SeatItemID != f.resolved.SeatItemID ||
				result.CurrentQuantity != f.resolved.Quantity ||
				result.RequestedQuantity != f.quantity ||
				result.UnitAmountPence != f.plan.SeatAmountPence ||
				result.Interval != f.plan.Interval ||
				!result.PeriodEnd.Equal(f.account.PeriodEnd) {
				t.Fatalf(
					"incorrect purchase preparation: %+v",
					result,
				)
			}
		})
	}
}
