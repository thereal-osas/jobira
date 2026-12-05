package profiles

import (
	"context"
	"database/sql"
	"strings"
)

func lockPassportHistoricalXP(
	ctx context.Context,
	tx *sql.Tx,
	ownerID uint,
) error {
	_, err := tx.ExecContext(ctx, `
        SELECT pg_advisory_xact_lock(
            hashtextextended(
                'jobira:passport-historical-xp:' || $1::text,
                0
            )
        )
    `, ownerID)

	return err
}

func reconcilePassportHistoricalXPTx(
	ctx context.Context,
	tx *sql.Tx,
	ownerID uint,
	reason string,
) (PassportHistoricalRewards, error) {
	var empty PassportHistoricalRewards

	reason = strings.TrimSpace(reason)

	if ownerID == 0 ||
		reason == "" || !passportTextValid(reason, 2000) {
		return empty, ErrPassportInvalid
	}

	if err := lockPassportHistoricalXP(
		ctx, tx, ownerID,
	); err != nil {
		return empty, err
	}

	var years, references, positiveReferences int

	err := tx.QueryRowContext(ctx, `
        SELECT
            COALESCE((
                SELECT MAX(verified_years)
                FROM passport_experience_verifications
                WHERE user_id = $1
                  AND status = 'verified'
            ), 0),
            (
                SELECT COUNT(*)
                FROM passport_professional_references
                WHERE user_id = $1
                  AND status = 'verified'
            ),
            (
                SELECT COUNT(*)
                FROM passport_professional_references
                WHERE user_id = $1
                  AND status = 'verified'
                  AND is_positive = TRUE
            )
    `, ownerID).Scan(
		&years,
		&references,
		&positiveReferences,
	)

	if err != nil {
		return empty, err
	}

	portfolioProjects, err :=
		passportVerifiedPortfolioCount(
			ctx, tx, ownerID,
		)

	if err != nil {
		return empty, err
	}

	rewards := ResolvePassportHistoricalRewards(
		years,
		references,
		positiveReferences,
		portfolioProjects,
	)

	var previousXP int

	err = tx.QueryRowContext(ctx, `
        SELECT COALESCE((
            SELECT total_xp
            FROM passport_historical_xp
            WHERE user_id = $1
        ), 0)
    `, ownerID).Scan(&previousXP)

	if err != nil {
		return empty, err
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO passport_historical_xp (
            user_id,
            experience_xp,
            references_xp,
            portfolio_xp,
            updated_at
        )
        VALUES ($1,$2,$3,$4,NOW())
        ON CONFLICT (user_id)
        DO UPDATE SET
            experience_xp = EXCLUDED.experience_xp,
            references_xp = EXCLUDED.references_xp,
            portfolio_xp = EXCLUDED.portfolio_xp,
            updated_at = NOW()
        WHERE
            passport_historical_xp.experience_xp
                IS DISTINCT FROM EXCLUDED.experience_xp
            OR passport_historical_xp.references_xp
                IS DISTINCT FROM EXCLUDED.references_xp
            OR passport_historical_xp.portfolio_xp
                IS DISTINCT FROM EXCLUDED.portfolio_xp
    `,
		ownerID,
		rewards.ExperienceXP,
		rewards.ReferencesXP,
		rewards.PortfolioXP,
	)

	if err != nil {
		return empty, err
	}

	if previousXP != rewards.TotalXP {
		_, err = tx.ExecContext(ctx, `
            INSERT INTO passport_historical_xp_events (
                user_id,
                previous_xp,
                new_xp,
                reason
            )
            VALUES ($1,$2,$3,$4)
        `,
			ownerID,
			previousXP,
			rewards.TotalXP,
			reason,
		)

		if err != nil {
			return empty, err
		}
	}

	return rewards, nil
}

func (r *PassportRepository) ReconcileHistoricalXP(
	ctx context.Context,
	ownerID uint,
	reason string,
) (PassportHistoricalRewards, error) {
	var empty PassportHistoricalRewards

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelReadCommitted,
	})

	if err != nil {
		return empty, err
	}
	defer tx.Rollback()

	if err := r.authorizeOwner(
		ctx, tx, ownerID,
	); err != nil {
		return empty, err
	}

	rewards, err := reconcilePassportHistoricalXPTx(
		ctx, tx, ownerID, reason,
	)

	if err != nil {
		return empty, err
	}

	if err := tx.Commit(); err != nil {
		return empty, err
	}

	return rewards, nil
}

func ReconcilePortfolioMediaXPTx(
	ctx context.Context,
	tx *sql.Tx,
	mediaID uint,
) error {
	var ownerID uint

	err := tx.QueryRowContext(ctx, `
        SELECT p.user_id
        FROM passport_portfolio_media m
        JOIN passport_portfolio_projects p
          ON p.id = m.project_id
        WHERE m.media_id = $1
    `, mediaID).Scan(&ownerID)

	if err == sql.ErrNoRows {
		return nil
	}

	if err != nil {
		return err
	}

	_, err = reconcilePassportHistoricalXPTx(
		ctx,
		tx,
		ownerID,
		"Portfolio media moderation changed",
	)

	return err
}
