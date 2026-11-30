package billing

import (
	"testing"
	"time"

	"github.com/stripe/stripe-go/v86"
)

func TestRenewalPeriodSecurityMissingData(t *testing.T) {
	start := time.Now().UTC()
	end := start.AddDate(0, 1, 0)

	missingStart := activationPriceFixture(start, end)
	missingStart.Items.Data[0].CurrentPeriodStart = 0

	missingEnd := activationPriceFixture(start, end)
	missingEnd.Items.Data[0].CurrentPeriodEnd = 0

	negativeStart := activationPriceFixture(start, end)
	negativeStart.Items.Data[0].CurrentPeriodStart = -1

	tests := []struct {
		name         string
		subscription *stripe.Subscription
	}{
		{
			name:         "missing subscription items",
			subscription: &stripe.Subscription{},
		},
		{
			name: "empty subscription items",
			subscription: &stripe.Subscription{
				Items: &stripe.SubscriptionItemList{},
			},
		},
		{
			name:         "missing period start",
			subscription: missingStart,
		},
		{
			name:         "missing period end",
			subscription: missingEnd,
		},
		{
			name:         "negative period start",
			subscription: negativeStart,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, _, err := subscriptionPeriod(
				test.subscription,
			)

			if err == nil {
				t.Fatal("invalid billing period accepted")
			}
		})
	}
}

func TestRenewalPeriodSecurityInvalidChronology(t *testing.T) {
	start := time.Now().UTC().Truncate(time.Second)
	end := start.AddDate(0, 1, 0)

	reversed := activationPriceFixture(start, end)
	reversed.Items.Data[0].CurrentPeriodEnd =
		start.Add(-time.Hour).Unix()

	identical := activationPriceFixture(start, end)
	identical.Items.Data[0].CurrentPeriodEnd =
		start.Unix()

	negativeEnd := activationPriceFixture(start, end)
	negativeEnd.Items.Data[0].CurrentPeriodEnd = -1

	tests := []struct {
		name         string
		subscription *stripe.Subscription
	}{
		{
			name:         "expiry before start",
			subscription: reversed,
		},
		{
			name:         "identical start and expiry",
			subscription: identical,
		},
		{
			name:         "negative expiry timestamp",
			subscription: negativeEnd,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, _, err := subscriptionPeriod(
				test.subscription,
			)

			if err == nil {
				t.Fatal("invalid billing chronology accepted")
			}
		})
	}
}

func TestRenewalPeriodSecurityValidPeriods(t *testing.T) {
	start := time.Date(
		2026, time.November, 25,
		12, 0, 0, 0, time.UTC,
	)

	tests := []struct {
		name string
		end  time.Time
	}{
		{
			name: "monthly subscription",
			end:  start.AddDate(0, 1, 0),
		},
		{
			name: "annual subscription",
			end:  start.AddDate(1, 0, 0),
		},
		{
			name: "shortened billing period",
			end:  start.Add(72 * time.Hour),
		},
		{
			name: "leap year billing period",
			end: time.Date(
				2028, time.February, 29,
				12, 0, 0, 0, time.UTC,
			),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			subscription := activationPriceFixture(
				start,
				test.end,
			)

			actualStart, actualEnd, err :=
				subscriptionPeriod(subscription)

			if err != nil {
				t.Fatalf("valid billing period rejected: %v", err)
			}

			if !actualStart.Equal(start) {
				t.Fatalf(
					"incorrect start: expected %v, got %v",
					start, actualStart,
				)
			}

			if !actualEnd.Equal(test.end) {
				t.Fatalf(
					"incorrect expiry: expected %v, got %v",
					test.end, actualEnd,
				)
			}

			if actualStart.Location() != time.UTC ||
				actualEnd.Location() != time.UTC {
				t.Fatal("billing timestamps must use UTC")
			}
		})
	}
}
