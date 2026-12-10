package billing

import (
	"context"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
)

type commercialReferralRecoveryRepository interface {
	RecoverCommercialPaymentAuthorization(
		context.Context,
		referrals.CommercialAuthorizationRecoveryEvidence,
	) error
}

var _ commercialReferralRecoveryRepository = (*SQLRepository)(nil)

func (r *SQLRepository) RecoverCommercialPaymentAuthorization(
	ctx context.Context,
	evidence referrals.CommercialAuthorizationRecoveryEvidence,
) error {
	if !commercialReferralBillingReleased {
		return errCommercialReferralBillingNotReady
	}

	if r == nil || r.db == nil {
		return errCommercialReferralBillingNotReady
	}

	return referrals.NewSQLRepository(r.db).
		RecoverCommercialPaymentAuthorization(ctx, evidence)
}
