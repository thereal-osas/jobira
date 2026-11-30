package billing

import (
	"context"
	"errors"
	"strings"

	"github.com/stripe/stripe-go/v86"
)

var (
	ErrRetirementCheckoutConfirmation = errors.New(
		"checkout retirement confirmation failed",
	)

	ErrRetirementCheckoutCompleted = errors.New(
		"completed checkout requires retirement reconciliation",
	)
)

type retirementCheckoutClient interface {
	Get(
		string,
		*stripe.CheckoutSessionParams,
	) (*stripe.CheckoutSession, error)

	Expire(
		string,
		*stripe.CheckoutSessionExpireParams,
	) (*stripe.CheckoutSession, error)
}

func expireRetirementCheckout(
	ctx context.Context,
	client retirementCheckoutClient,
	sessionID string,
	customerID string,
) error {
	if client == nil ||
		strings.TrimSpace(sessionID) != sessionID ||
		!strings.HasPrefix(sessionID, "cs_") ||
		len(sessionID) <= 3 ||
		strings.TrimSpace(customerID) != customerID ||
		!strings.HasPrefix(customerID, "cus_") ||
		len(customerID) <= 4 {
		return ErrRetirementCheckoutConfirmation
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	getParams := &stripe.CheckoutSessionParams{}
	getParams.Context = ctx

	session, err := client.Get(
		sessionID,
		getParams,
	)

	if err != nil {
		return err
	}

	if !validRetirementCheckout(
		session, sessionID, customerID,
	) {
		return ErrRetirementCheckoutConfirmation
	}

	switch string(session.Status) {
	case "expired":
		return nil

	case "complete":
		return ErrRetirementCheckoutCompleted

	case "open":
	default:
		return ErrRetirementCheckoutConfirmation
	}

	params := &stripe.CheckoutSessionExpireParams{}
	params.Context = ctx

	params.SetIdempotencyKey(
		"jobira-retirement-expire-" + sessionID,
	)

	result, err := client.Expire(
		sessionID,
		params,
	)

	if err != nil {
		return err
	}

	if !validRetirementCheckout(
		result, sessionID, customerID,
	) {
		return ErrRetirementCheckoutConfirmation
	}

	switch string(result.Status) {
	case "expired":
		return nil

	case "complete":
		return ErrRetirementCheckoutCompleted

	default:
		return ErrRetirementCheckoutConfirmation
	}
}

func validRetirementCheckout(
	session *stripe.CheckoutSession,
	sessionID string,
	customerID string,
) bool {
	return session != nil &&
		session.ID == sessionID &&
		session.Customer != nil &&
		session.Customer.ID == customerID &&
		string(session.Mode) == "subscription"
}
