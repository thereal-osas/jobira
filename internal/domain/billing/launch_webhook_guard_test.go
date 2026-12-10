package billing

import (
	"context"
	"errors"
	"testing"

	"github.com/stripe/stripe-go/v86"
)

type launchWebhookGuardTestRepository struct {
	Repository
	checkoutExists bool
	invoiceExists  bool
	lookupError    error
}

func (r *launchWebhookGuardTestRepository) HasLaunchCheckoutAuthorization(
	context.Context,
	string,
) (bool, error) {
	return r.checkoutExists, r.lookupError
}

func (r *launchWebhookGuardTestRepository) HasPendingLaunchInvoiceAuthorization(
	context.Context,
	string,
	string,
	string,
) (bool, error) {
	return r.invoiceExists, r.lookupError
}

func TestLaunchCheckoutWebhookGuard(t *testing.T) {
	databaseError := errors.New("database unavailable")

	cases := []struct {
		name        string
		exists      bool
		metadata    bool
		nilSession  bool
		lookupError error
		expected    error
	}{
		{
			name: "normal_checkout",
		},
		{
			name:     "promotional_metadata_blocked",
			metadata: true,
			expected: ErrLaunchDiscountNotReady,
		},
		{
			name:     "stored_authorization_blocked",
			exists:   true,
			expected: ErrLaunchDiscountNotReady,
		},
		{
			name:        "database_failure_propagated",
			lookupError: databaseError,
			expected:    databaseError,
		},
		{
			name:       "nil_checkout_rejected",
			nilSession: true,
			expected:   ErrWebhookInvalid,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &launchWebhookGuardTestRepository{
				checkoutExists: tc.exists,
				lookupError:    tc.lookupError,
			}

			service := &Service{repo: repo}

			session := &stripe.CheckoutSession{
				ID:       "cs_test",
				Metadata: map[string]string{},
			}

			if tc.metadata {
				session.Metadata["launch_request_id"] =
					"launch_test"
			}

			if tc.nilSession {
				session = nil
			}

			err := service.guardLaunchCheckoutWebhook(
				context.Background(),
				session,
			)

			if !errors.Is(err, tc.expected) {
				t.Fatalf(
					"expected %v, got %v",
					tc.expected,
					err,
				)
			}
		})
	}
}

func TestLaunchInvoiceWebhookGuard(t *testing.T) {
	databaseError := errors.New("database unavailable")

	cases := []struct {
		name        string
		exists      bool
		nilInvoice  bool
		nilCustomer bool
		lookupError error
		expected    error
	}{
		{
			name: "normal_invoice",
		},
		{
			name:     "pending_authorization_blocked",
			exists:   true,
			expected: ErrLaunchDiscountNotReady,
		},
		{
			name:        "database_failure_propagated",
			lookupError: databaseError,
			expected:    databaseError,
		},
		{
			name:       "nil_invoice_rejected",
			nilInvoice: true,
			expected:   ErrWebhookInvalid,
		},
		{
			name:        "missing_customer_rejected",
			nilCustomer: true,
			expected:    ErrWebhookInvalid,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &launchWebhookGuardTestRepository{
				invoiceExists: tc.exists,
				lookupError:   tc.lookupError,
			}

			service := &Service{repo: repo}

			invoice := &stripe.Invoice{
				ID: "in_test",
				Customer: &stripe.Customer{
					ID: "cus_test",
				},
			}

			if tc.nilCustomer {
				invoice.Customer = nil
			}

			if tc.nilInvoice {
				invoice = nil
			}

			err := service.guardLaunchInvoiceWebhook(
				context.Background(),
				invoice,
				"sub_test",
			)

			if !errors.Is(err, tc.expected) {
				t.Fatalf(
					"expected %v, got %v",
					tc.expected,
					err,
				)
			}
		})
	}
}
