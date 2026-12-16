package billing

import (
	"context"
	"time"
)

// Ordinary checkout fixtures have no commercial referral
// eligibility and no outstanding commercial checkout.
func (m *MockRepository) CommercialCheckoutEligible(
	ctx context.Context,
	userID uint,
	planID uint,
	customerID string,
	priceID string,
	baseAmountPence int64,
) (bool, error) {
	return false, nil
}

func (m *MockRepository) FindCommercialCheckoutRetry(
	ctx context.Context,
	userID uint,
) (string, error) {
	return "", nil
}

// Ordinary checkout expiry has no commercial recovery record.
func (m *MockRepository) FindCommercialReferralCheckoutRecovery(
	ctx context.Context,
	sessionID string,
) (uint, string, error) {
	return 0, "", nil
}

// Ordinary fixtures have no expired revoked reservations.
func (m *MockRepository) ListExpiredRevokedCommercialReservations(
	ctx context.Context,
) ([]commercialRevokedReservation, error) {
	return nil, nil
}

// Ordinary subscription fixtures have no launch renewal discount.
func (m *MockRepository) GetLaunchRenewalAuthorization(
	ctx context.Context,
	customerID string,
	subscriptionID string,
	invoiceAt time.Time,
) (launchRenewalAuthorization, error) {
	return launchRenewalAuthorization{}, nil
}
