package billing

import (
	"context"
	"strings"

	"github.com/stripe/stripe-go/v86"
)

type launchWebhookAuthorizationReader interface {
	HasLaunchCheckoutAuthorization(
		context.Context,
		string,
	) (bool, error)

	HasPendingLaunchInvoiceAuthorization(
		context.Context,
		string,
		string,
		string,
	) (bool, error)
}

var _ launchWebhookAuthorizationReader = (*SQLRepository)(nil)

func (r *SQLRepository) HasLaunchCheckoutAuthorization(
	ctx context.Context,
	sessionID string,
) (bool, error) {
	if strings.TrimSpace(sessionID) == "" {
		return false, ErrInvalidInput
	}

	var exists bool

	err := r.db.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM launch_payment_authorizations
            WHERE stripe_session_id = $1
        )
    `, sessionID).Scan(&exists)

	return exists, err
}

func (r *SQLRepository) HasPendingLaunchInvoiceAuthorization(
	ctx context.Context,
	customerID string,
	subscriptionID string,
	invoiceID string,
) (bool, error) {
	if customerID == "" ||
		subscriptionID == "" ||
		invoiceID == "" {
		return false, ErrInvalidInput
	}

	var exists bool

	err := r.db.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM launch_payment_authorizations
            WHERE stripe_customer_id = $1
              AND (
                  stripe_invoice_id = $3
                  OR (
                      stripe_subscription_id = $2
                      AND status IN (
                          'reserved',
                          'coupon_created',
                          'submitted'
                      )
                  )
                  OR (
                      stripe_subscription_id IS NULL
                      AND status IN (
                          'reserved',
                          'coupon_created',
                          'submitted'
                      )
                  )
              )
        )
    `,
		customerID,
		subscriptionID,
		invoiceID,
	).Scan(&exists)

	return exists, err
}

func (s *Service) guardLaunchCheckoutWebhook(
	ctx context.Context,
	session *stripe.CheckoutSession,
) error {
	if session == nil {
		return ErrWebhookInvalid
	}

	if session.Metadata["launch_request_id"] != "" {
		return ErrLaunchDiscountNotReady
	}

	reader, ok := s.repo.(launchWebhookAuthorizationReader)
	if !ok {
		return nil
	}

	exists, err := reader.HasLaunchCheckoutAuthorization(
		ctx,
		session.ID,
	)

	if err != nil {
		return err
	}

	if exists {
		return ErrLaunchDiscountNotReady
	}

	return nil
}

func (s *Service) guardLaunchInvoiceWebhook(
	ctx context.Context,
	invoice *stripe.Invoice,
	subscriptionID string,
) error {
	if invoice == nil ||
		invoice.Customer == nil ||
		subscriptionID == "" {
		return ErrWebhookInvalid
	}

	reader, ok := s.repo.(launchWebhookAuthorizationReader)
	if !ok {
		return nil
	}

	exists, err := reader.HasPendingLaunchInvoiceAuthorization(
		ctx,
		invoice.Customer.ID,
		subscriptionID,
		invoice.ID,
	)

	if err != nil {
		return err
	}

	if exists {
		return ErrLaunchDiscountNotReady
	}

	return nil
}
