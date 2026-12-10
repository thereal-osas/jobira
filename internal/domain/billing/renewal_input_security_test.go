package billing

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRenewalInputSecurityRejectsInvalidCustomer(t *testing.T) {
	repo := &SQLRepository{}

	start := time.Now().UTC()
	end := start.AddDate(0, 1, 0)

	for _, customerID := range []string{
		"",
		" ",
		"\t",
		"\n",
	} {
		err := repo.UpdateUserSubscriptionRenewalByStripeIDs(
			context.Background(),
			customerID,
			"sub_valid",
			start,
			end,
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf(
				"invalid customer %q accepted: %v",
				customerID,
				err,
			)
		}
	}
}

func TestRenewalInputSecurityRejectsInvalidSubscription(t *testing.T) {
	repo := &SQLRepository{}

	start := time.Now().UTC()
	end := start.AddDate(0, 1, 0)

	for _, subscriptionID := range []string{
		"",
		" ",
		"\t",
		"\n",
	} {
		err := repo.UpdateUserSubscriptionRenewalByStripeIDs(
			context.Background(),
			"cus_valid",
			subscriptionID,
			start,
			end,
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf(
				"invalid subscription %q accepted: %v",
				subscriptionID,
				err,
			)
		}
	}
}

func TestRenewalInputSecurityRejectsInvalidPeriods(t *testing.T) {
	repo := &SQLRepository{}

	start := time.Now().UTC()
	end := start.AddDate(0, 1, 0)

	tests := []struct {
		name  string
		start time.Time
		end   time.Time
	}{
		{
			name:  "missing start",
			start: time.Time{},
			end:   end,
		},
		{
			name:  "missing expiry",
			start: start,
			end:   time.Time{},
		},
		{
			name:  "both timestamps missing",
			start: time.Time{},
			end:   time.Time{},
		},
		{
			name:  "expiry before start",
			start: start,
			end:   start.Add(-time.Hour),
		},
		{
			name:  "identical timestamps",
			start: start,
			end:   start,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := repo.UpdateUserSubscriptionRenewalByStripeIDs(
				context.Background(),
				"cus_valid",
				"sub_valid",
				test.start,
				test.end,
			)

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf(
					"invalid renewal period accepted: %v",
					err,
				)
			}
		})
	}
}
