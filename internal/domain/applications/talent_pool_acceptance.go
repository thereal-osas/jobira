package applications

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/favorites"
)

func (r *SQLRepository) acceptApplicationWithTalentProtection(
	ctx context.Context,
	id uint,
) error {
	if id == 0 {
		return ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var jobID uint

	err = tx.QueryRowContext(ctx, `
        SELECT job_id
        FROM applications
        WHERE id = $1
    `, id).Scan(&jobID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrApplicationNotFound
	}
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `
        SELECT pg_advisory_xact_lock(
            hashtextextended(
                'jobira:dealflow:job:' || $1::text, 0
            )
        )
    `, jobID)

	if err != nil {
		return err
	}

	var lockedJobID uint

	err = tx.QueryRowContext(ctx, `
        SELECT id
        FROM jobs
        WHERE id = $1
        FOR UPDATE
    `, jobID).Scan(&lockedJobID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrApplicationNotFound
	}
	if err != nil {
		return err
	}

	var currentStatus string

	err = tx.QueryRowContext(ctx, `
        SELECT status
        FROM applications
        WHERE id = $1
          AND job_id = $2
        FOR UPDATE
    `, id, jobID).Scan(&currentStatus)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrApplicationNotFound
	}
	if err != nil {
		return err
	}

	if currentStatus == "accepted" {
		return tx.Commit()
	}

	if !canTransitionApplicationStatus(currentStatus, "accepted") {
		return ErrInvalidApplicationTransition
	}

	err = favorites.AuthorizeTalentPoolApplicationInTransaction(
		ctx, tx, id,
	)

	if err != nil {
		switch {
		case errors.Is(err, favorites.ErrTalentForbidden),
			errors.Is(err, favorites.ErrTalentSubscription),
			errors.Is(err, favorites.ErrCleanerTalentSubscription):
			return ErrForbidden
		default:
			return err
		}
	}

	result, err := tx.ExecContext(ctx, `
        UPDATE applications
        SET status = $1,
            updated_at = $2
        WHERE id = $3
    `, "accepted", time.Now(), id)

	if err != nil {
		if isRecruitmentVacancyConflict(err) {
			return ErrInvalidApplicationTransition
		}
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected != 1 {
		return ErrApplicationNotFound
	}

	return tx.Commit()
}
