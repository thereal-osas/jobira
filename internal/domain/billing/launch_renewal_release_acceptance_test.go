package billing

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v86"
)

type renewalReleaseRepository struct {
	Repository
	authorization launchRenewalAuthorization
	failure       error
	calls         int
}

func (r *renewalReleaseRepository) GetLaunchRenewalAuthorization(
	ctx context.Context,
	customerID string,
	subscriptionID string,
	invoiceAt time.Time,
) (launchRenewalAuthorization, error) {
	r.calls++
	return r.authorization, r.failure
}

func TestLaunchRenewalReleaseAcceptance(t *testing.T) {
	temporaryFailure := errors.New("repository unavailable")

	cases := []struct {
		name     string
		failure  error
		mismatch bool
		reason   string
		expected error
		calls    int
	}{
		{
			name:   "01_ordinary_renewal",
			reason: "subscription_cycle",
			calls:  1,
		},
		{
			name:    "02_unknown_subscription",
			reason:  "subscription_cycle",
			failure: ErrSubscriptionNotFound,
			calls:   1,
		},
		{
			name:     "03_repository_failure",
			reason:   "subscription_cycle",
			failure:  temporaryFailure,
			expected: temporaryFailure,
			calls:    1,
		},
		{
			name:     "04_identity_mismatch",
			reason:   "subscription_cycle",
			mismatch: true,
			expected: ErrWebhookInvalid,
			calls:    1,
		},
		{
			name:   "05_initial_checkout",
			reason: "subscription_create",
		},
		{
			name:   "06_manual_invoice",
			reason: "manual",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			invoice := launchRenewalWebhookFixture(t)
			invoice.BillingReason =
				stripe.InvoiceBillingReason(tc.reason)

			repo := &renewalReleaseRepository{
				authorization: launchRenewalAuthorization{
					CustomerID:     "cus_launch",
					SubscriptionID: "sub_launch",
				},
				failure: tc.failure,
			}

			if tc.mismatch {
				repo.authorization.CustomerID = "cus_foreign"
			}

			service := &Service{repo: repo}

			err := service.handleLaunchRenewalInvoiceCreated(
				context.Background(), invoice,
			)

			expected := tc.expected
			calls := tc.calls

			if !launchDiscountCheckoutReleased {
				expected = nil
				calls = 0
			}

			if !errors.Is(err, expected) {
				t.Fatalf("expected %v, got %v", expected, err)
			}

			if repo.calls != calls {
				t.Fatalf(
					"expected %d authorization calls, got %d",
					calls, repo.calls,
				)
			}
		})
	}
}
