package billing

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var ErrInvalidRetirementClaim = errors.New(
	"invalid or expired plan retirement claim",
)

type PlanRetirementClaim struct {
	ID          int64
	PlanID      uint
	Attempts    int
	LockedUntil time.Time
}

type PlanRetirementRepository struct {
	db *sql.DB
}

func NewPlanRetirementRepository(
	db *sql.DB,
) *PlanRetirementRepository {
	return &PlanRetirementRepository{db: db}
}

func EnqueuePlanRetirement(
	ctx context.Context,
	tx *sql.Tx,
	planID uint,
) error {
	if tx == nil || planID == 0 {
		return ErrInvalidRetirementClaim
	}

	const query = `
        INSERT INTO subscription_plan_retirements (
            plan_id
        )
        VALUES ($1)
        ON CONFLICT (plan_id)
        WHERE status <> 'completed'
        DO NOTHING
    `

	_, err := tx.ExecContext(ctx, query, planID)
	return err
}

func (r *PlanRetirementRepository) ClaimNext(
	ctx context.Context,
	lease time.Duration,
) (*PlanRetirementClaim, error) {
	if r == nil || r.db == nil ||
		lease < time.Second ||
		lease > 15*time.Minute {
		return nil, ErrInvalidRetirementClaim
	}

	const query = `
        WITH candidate AS (
            SELECT id
            FROM subscription_plan_retirements
            WHERE (
                status IN ('pending', 'retry')
                AND next_attempt_at <= NOW()
            )
            OR (
                status = 'processing'
                AND locked_until <= NOW()
            )
            ORDER BY next_attempt_at, id
            FOR UPDATE SKIP LOCKED
            LIMIT 1
        )
        UPDATE subscription_plan_retirements AS r
        SET status = 'processing',
            attempts = r.attempts + 1,
            locked_until = NOW() +
                ($1 * INTERVAL '1 second'),
            updated_at = NOW()
        FROM candidate
        WHERE r.id = candidate.id
        RETURNING r.id,
                  r.plan_id,
                  r.attempts,
                  r.locked_until
    `

	var claim PlanRetirementClaim

	err := r.db.QueryRowContext(
		ctx,
		query,
		int64(lease/time.Second),
	).Scan(
		&claim.ID,
		&claim.PlanID,
		&claim.Attempts,
		&claim.LockedUntil,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	return &claim, nil
}

func validPlanRetirementClaim(
	claim PlanRetirementClaim,
) bool {
	return claim.ID > 0 &&
		claim.PlanID > 0 &&
		claim.Attempts > 0 &&
		!claim.LockedUntil.IsZero()
}

func (r *PlanRetirementRepository) MarkCompleted(
	ctx context.Context,
	claim PlanRetirementClaim,
) error {
	if r == nil || r.db == nil ||
		!validPlanRetirementClaim(claim) {
		return ErrInvalidRetirementClaim
	}

	const query = `
        UPDATE subscription_plan_retirements
        SET status = 'completed',
            completed_at = NOW(),
            locked_until = NULL,
            last_error = NULL,
            updated_at = NOW()
        WHERE id = $1
          AND plan_id = $2
          AND attempts = $3
          AND locked_until = $4
          AND status = 'processing'
          AND locked_until > NOW()
    `

	result, err := r.db.ExecContext(
		ctx,
		query,
		claim.ID,
		claim.PlanID,
		claim.Attempts,
		claim.LockedUntil,
	)

	if err != nil {
		return err
	}

	return checkPlanRetirementClaim(result)
}

func (r *PlanRetirementRepository) MarkRetry(
	ctx context.Context,
	claim PlanRetirementClaim,
) error {
	if r == nil || r.db == nil ||
		!validPlanRetirementClaim(claim) {
		return ErrInvalidRetirementClaim
	}

	const query = `
        UPDATE subscription_plan_retirements
        SET status = 'retry',
            locked_until = NULL,
            last_error = 'retirement processing failed',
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
          AND plan_id = $2
          AND attempts = $3
          AND locked_until = $4
          AND status = 'processing'
          AND locked_until > NOW()
    `

	result, err := r.db.ExecContext(
		ctx,
		query,
		claim.ID,
		claim.PlanID,
		claim.Attempts,
		claim.LockedUntil,
	)

	if err != nil {
		return err
	}

	return checkPlanRetirementClaim(result)
}

func checkPlanRetirementClaim(
	result sql.Result,
) error {
	affected, err := result.RowsAffected()

	if err != nil {
		return err
	}

	if affected != 1 {
		return ErrInvalidRetirementClaim
	}

	return nil
}
