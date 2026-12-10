package billing

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/stripe/stripe-go/v86"
	"github.com/stripe/stripe-go/v86/customer"
)

func (s *Service) ReconcileStripeCustomer(ctx context.Context, userID uint, stripeCustomerID string) error {
	if userID == 0 || strings.TrimSpace(stripeCustomerID) == "" {
		return ErrInvalidInput
	}

	stripeCustomerID = strings.TrimSpace(stripeCustomerID)

	expectedUserID := strconv.FormatUint(uint64(userID), 10)
	idempotencyKey := "jobira-customer-create-user-" +
		expectedUserID + "-v1"

	attempt, err := s.repo.GetOrCreateCustomerCreationAttempt(
		ctx,
		userID,
		idempotencyKey,
	)
	if err != nil {
		return err
	}

	if attempt == nil {
		return ErrCustomerConflict
	}

	switch attempt.Status {
	case "reconciliation_required", "created":
		// An unresolved or previously recovered customer.
	case "creating":
		// Another request may still be creating the customer.
		return ErrCustomerCreationInProgress
	default:
		return ErrCustomerConflict
	}

	if attempt.StripeCustomerID != nil &&
		*attempt.StripeCustomerID != stripeCustomerID {
		return ErrCustomerConflict
	}

	existingCustomerID, err := s.repo.GetStripeCustomerID(ctx, userID)
	if err == nil {
		if existingCustomerID != stripeCustomerID {
			return ErrCustomerConflict
		}
	} else if !errors.Is(err, ErrCustomerNotFound) {
		return err
	}

	if strings.TrimSpace(s.cfg.SecretKey) == "" {
		return ErrCheckoutSessionError
	}

	stripe.Key = s.cfg.SecretKey

	stripeCustomer, err := customer.Get(stripeCustomerID, nil)
	if err != nil {
		return err
	}

	if stripeCustomer == nil ||
		stripeCustomer.ID != stripeCustomerID ||
		stripeCustomer.Deleted ||
		stripeCustomer.Metadata["user_id"] != expectedUserID {
		return ErrCustomerConflict
	}

	email, err := s.repo.GetUserEmail(ctx, userID)
	if err != nil {
		return err
	}

	return s.repo.ReconcileVerifiedStripeCustomer(
		ctx,
		userID,
		email,
		stripeCustomerID,
	)
}
