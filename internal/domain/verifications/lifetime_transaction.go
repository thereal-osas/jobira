package verifications

import (
	"context"
	"database/sql"
	"errors"

	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
)

func awardLifetimeCredentialTx(
	ctx context.Context,
	tx *sql.Tx,
	requestID uint,
) error {
	if !lifetimeCredentialRewardsReleased {
		return nil
	}

	var userID uint
	var companyID sql.NullInt64
	var credential string
	var role string

	err := tx.QueryRowContext(ctx, `
        SELECT
            v.user_id,
            v.company_id,
            v.verification_type,
            u.role
        FROM verification_requests v
        JOIN users u ON u.id = v.user_id
        WHERE v.id = $1
          AND v.status = 'approved'
          AND v.reviewed_by IS NOT NULL
          AND v.reviewed_at IS NOT NULL
          AND (
              v.expires_at IS NULL
              OR v.expires_at > NOW()
          )
    `, requestID).Scan(
		&userID,
		&companyID,
		&credential,
		&role,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}

	if err != nil {
		return err
	}

	var sourceID uint

	switch credential {
	case VerificationTypeID:
		sourceID = 1
	case VerificationTypeRightToWork:
		sourceID = 2
	case VerificationTypeDBS:
		sourceID = 3
	case VerificationTypeUTR:
		sourceID = 4
	case VerificationTypeInsurance:
		sourceID = 5
	default:
		return nil
	}

	actorType := reputationdomain.XPActorCleaner
	actorID := userID

	if companyID.Valid {
		if credential != VerificationTypeInsurance {
			return nil
		}

		actorType = reputationdomain.XPActorCompany
		actorID = uint(companyID.Int64)
	} else if role != "cleaner" {
		return nil
	}

	// An approved ID check is what makes a professional verified. Other
	// documents (DBS, right to work, insurance) only add points.
	if credential == VerificationTypeID {
		if err := markIdentityVerifiedTx(ctx, tx, userID); err != nil {
			return err
		}
	}

	_, err = reputationdomain.AwardLifetimeEventTx(
		ctx,
		tx,
		actorType,
		actorID,
		reputationdomain.XPVerifiedCredential,
		sourceID,
	)

	return err
}

// markIdentityVerifiedTx turns on the Verified badge. Someone without a
// profile yet gets it when they create one (profiles.SQLRepository.Create).
func markIdentityVerifiedTx(
	ctx context.Context,
	tx *sql.Tx,
	userID uint,
) error {
	_, err := tx.ExecContext(ctx, `
        UPDATE cleaner_profiles
        SET is_verified = TRUE,
            verification_status = 'verified',
            updated_at = NOW()
        WHERE user_id = $1
    `, userID)

	return err
}
