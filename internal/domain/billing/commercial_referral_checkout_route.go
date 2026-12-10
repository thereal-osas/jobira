package billing

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
	"github.com/stripe/stripe-go/v86"
)

type commercialCheckoutEligibilityReader interface {
	CommercialCheckoutEligible(
		context.Context,
		uint,
		uint,
		string,
		string,
		int64,
	) (bool, error)
}

func (r *SQLRepository) CommercialCheckoutEligible(
	ctx context.Context,
	userID uint,
	planID uint,
	customerID string,
	priceID string,
	baseAmountPence int64,
) (bool, error) {
	if !commercialReferralBillingReleased ||
		r == nil || r.db == nil {
		return false, errCommercialReferralBillingNotReady
	}

	return referrals.NewSQLRepository(r.db).
		CommercialCheckoutEligible(
			ctx,
			userID,
			planID,
			customerID,
			priceID,
			baseAmountPence,
		)
}

func (s *Service) tryCommercialReferralCheckout(
	ctx context.Context,
	userID uint,
	planID uint,
	customerID string,
	priceID string,
	baseAmountPence int64,
) (*stripe.CheckoutSession, bool, error) {
	if !commercialReferralBillingReleased {
		return nil, false, nil
	}

	reader, ok := s.repo.(commercialCheckoutEligibilityReader)
	if !ok {
		return nil, false, errCommercialReferralBillingNotReady
	}

	eligible, err := reader.CommercialCheckoutEligible(
		ctx,
		userID,
		planID,
		customerID,
		priceID,
		baseAmountPence,
	)

	if err != nil || !eligible {
		return nil, false, err
	}

	repository, ok := s.repo.(commercialReferralExecutionRepository)
	if !ok {
		return nil, false, errCommercialReferralBillingNotReady
	}

	productID, err := retrieveCommercialStripePrice(
		priceID,
		baseAmountPence,
		"monthly",
	)

	if err != nil {
		return nil, false, err
	}

	existing, resumed, err := s.resumeCommercialCheckout(
		ctx, userID, planID, customerID,
		priceID, baseAmountPence,
	)

	if err != nil {
		return nil, false, err
	}

	if resumed {
		return existing, true, nil
	}

	var randomID [16]byte
	if _, err := rand.Read(randomID[:]); err != nil {
		return nil, false, err
	}

	requestID := "ref-checkout-" +
		hex.EncodeToString(randomID[:])

	authorization, err :=
		repository.ReserveCommercialPaymentAuthorization(
			ctx,
			referrals.CommercialAuthorizationRequest{
				UserID:          userID,
				PlanID:          planID,
				RequestID:       requestID,
				Kind:            "checkout",
				CustomerID:      customerID,
				PriceID:         priceID,
				ProductID:       productID,
				BaseAmountPence: baseAmountPence,
				ExpiresAt:       time.Now().UTC().Add(2 * time.Hour),
			},
		)

	selection, err := resolveCommercialReservationSelection(
		authorization, err,
	)

	if err != nil {
		return nil, false, err
	}

	if selection == commercialPaymentOrdinary {
		return nil, false, nil
	}

	session, err := s.executeCommercialReferralCheckout(
		ctx,
		authorization,
		s.cfg.SuccessURL,
		s.cfg.CancelURL,
	)

	if err != nil {
		return nil, false, err
	}

	if session == nil || session.ID == "" || session.URL == "" {
		return nil, false, ErrCheckoutSessionError
	}

	return session, true, nil
}
