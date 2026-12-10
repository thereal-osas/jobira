package billing

import (
	"context"
	"errors"
)

type commercialRevokedReservation struct {
	UserID    uint
	RequestID string
}

type commercialRevokedReservationReader interface {
	ListExpiredRevokedCommercialReservations(
		context.Context,
	) ([]commercialRevokedReservation, error)
}

func (r *SQLRepository) ListExpiredRevokedCommercialReservations(
	ctx context.Context,
) ([]commercialRevokedReservation, error) {
	if !commercialReferralBillingReleased ||
		r == nil || r.db == nil {
		return nil, errCommercialReferralBillingNotReady
	}

	rows, err := r.db.QueryContext(ctx, `
        SELECT a.user_id, a.request_id
        FROM commercial_referral_payment_authorizations a
        JOIN commercial_referral_discount_rewards r
          ON r.id = a.reward_id
         AND r.beneficiary_user_id = a.user_id
         AND r.reservation_key = a.request_id
        JOIN commercial_referral_qualifications q
          ON q.redemption_id = r.redemption_id
         AND q.referrer_id = r.beneficiary_user_id
        WHERE a.status = 'submitted'
          AND r.status = 'reserved'
          AND r.reward_kind = 'earned'
          AND q.revoked_at IS NOT NULL
          AND a.authorization_expires_at <= clock_timestamp()
        ORDER BY a.authorization_expires_at, a.request_id
        LIMIT 100
    `)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	reservations := make([]commercialRevokedReservation, 0)

	for rows.Next() {
		var reservation commercialRevokedReservation

		if err := rows.Scan(
			&reservation.UserID,
			&reservation.RequestID,
		); err != nil {
			return nil, err
		}

		if reservation.UserID == 0 ||
			reservation.RequestID == "" {
			return nil, ErrWebhookInvalid
		}

		reservations = append(reservations, reservation)
	}

	return reservations, rows.Err()
}

func (s *Service) reconcileRevokedCommercialReservations(
	ctx context.Context,
) error {
	if !commercialReferralBillingReleased {
		return nil
	}

	if s == nil {
		return errCommercialReferralBillingNotReady
	}

	reader, ok := s.repo.(commercialRevokedReservationReader)

	if !ok {
		return errCommercialReferralBillingNotReady
	}

	reservations, err :=
		reader.ListExpiredRevokedCommercialReservations(ctx)

	if err != nil {
		return err
	}

	var recoveryErr error

	for _, reservation := range reservations {
		if ctx.Err() != nil {
			return errors.Join(recoveryErr, ctx.Err())
		}

		if err := s.reconcileCommercialReferralRecovery(
			ctx,
			reservation.UserID,
			reservation.RequestID,
		); err != nil {
			recoveryErr = errors.Join(recoveryErr, err)
		}
	}

	return recoveryErr
}
