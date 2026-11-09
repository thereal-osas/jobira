package recruitment

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

func (r *SQLRepository) ClaimNext(ctx context.Context, lease time.Duration) (*XPOutboxItem, error) {
	if lease <= 0 {
		return nil, ErrInvalidXPOutboxItem
	}

	leaseSeconds := int64(
		(lease + time.Second - 1) / time.Second,
	)

	const query = `
    WITH candidate AS (
        SELECT id
        FROM recruitment_xp_outbox
        WHERE (
            status = 'pending'
            AND next_attempt_at <= NOW()
        )
        OR (
            status = 'processing'
            AND locked_until < NOW()
        )
        ORDER BY id
        FOR UPDATE SKIP LOCKED
        LIMIT 1
    )
    UPDATE recruitment_xp_outbox AS o
    SET
        status = 'processing',
        attempts = o.attempts + 1,
        locked_until = NOW() + ($1 * INTERVAL '1 second'),
        updated_at = NOW()
    FROM candidate
    WHERE o.id = candidate.id
    RETURNING
        o.id,
        o.hiring_outcome_id,
        o.hiring_company_id,
        o.candidate_id,
        o.attempts,
        o.locked_until
`

	var item XPOutboxItem

	err := r.db.QueryRowContext(
		ctx,
		query,
		leaseSeconds,
	).Scan(
		&item.ID,
		&item.HiringOutcomeID,
		&item.HiringCompanyID,
		&item.CandidateID,
		&item.Attempts,
		&item.LockedUntil,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf(
			"claim recruitment XP event: %w",
			err,
		)
	}

	return &item, nil
}

func (r *SQLRepository) MarkCompleted(ctx context.Context, item XPOutboxItem) error {
	if item.ID == 0 || item.Attempts < 1 {
		return ErrInvalidXPOutboxItem
	}

	const query = `
		UPDATE recruitment_xp_outbox
		SET
			status = 'completed',
			locked_until = NULL,
			completed_at = NOW(),
			last_error = NULL,
			updated_at = NOW()
		where id = $1
		  AND attempts = $2
		  AND status = 'processing'
		  AND locked_until >= NOW()		
	`

	result, err := r.db.ExecContext(
		ctx,
		query,
		item.ID,
		item.Attempts,
	)
	if err != nil {
		return fmt.Errorf(
			"complete recruitment XP event: %w",
			err,
		)
	}

	return checkOutboxClaim(result)

}

func (r *SQLRepository) MarkFailed(ctx context.Context, item XPOutboxItem, reason string) error {
	if item.ID == 0 || item.Attempts < 1 {
		return ErrInvalidXPOutboxItem
	}

	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "XP reconciliation failed"
	}

	if len(reason) > 1000 {
		reason = reason[:1000]
	}

	const query = `
    UPDATE recruitment_xp_outbox
    SET
        status = 'pending',
        locked_until = NULL,
        last_error = $3,
        next_attempt_at = NOW() + (
            LEAST(
                3600,
                30 * POWER(
                    2,
                    LEAST(attempts - 1, 7)
                )
            ) * INTERVAL '1 second'
        ),
        updated_at = NOW()
    WHERE id = $1
      AND attempts = $2
      AND status = 'processing'
      AND locked_until >= NOW()
`

	result, err := r.db.ExecContext(
		ctx,
		query,
		item.ID,
		item.Attempts,
		reason,
	)
	if err != nil {
		return fmt.Errorf(
			"retry recruitment XP event: %w",
			err,
		)
	}

	return checkOutboxClaim(result)
}

func checkOutboxClaim(result sql.Result) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected != 1 {
		return ErrXPOutboxClaimLost
	}

	return nil
}
