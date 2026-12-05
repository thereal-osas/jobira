package referrals

import (
	"context"
	"database/sql"
	"time"
)

func (r *SQLRepository) CommercialCheckoutEligible(
	ctx context.Context,
	userID uint,
	planID uint,
	customerID string,
	priceID string,
	baseAmountPence int64,
) (bool, error) {
	if r == nil || r.db == nil ||
		userID == 0 || planID == 0 ||
		customerID == "" || priceID == "" ||
		baseAmountPence <= 0 {
		return false, errCommercialAuthorizationInvalid
	}

	var eligible bool
	var launchStart sql.NullTime

	err := r.db.QueryRowContext(
		ctx,
		commercialAuthorizationEligibility,
		userID,
		planID,
		customerID,
		priceID,
		baseAmountPence,
	).Scan(
		&eligible,
		&launchStart,
	)

	if err != nil {
		return false, err
	}

	return eligible &&
		launchStart.Valid &&
		permanentReferralProgrammeActive(
			true,
			launchStart.Time.UTC(),
			time.Now().UTC(),
		), nil
}
