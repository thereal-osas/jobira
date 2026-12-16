package jobs

import (
	"context"
	"database/sql"
	"errors"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"time"
)

var ErrConcurrentJobUpdate = errors.New(
	"job changed during update; reload and retry",
)

type protectedMutationExecutor interface {
	ExecContext(
		context.Context,
		string,
		...any,
	) (sql.Result, error)
}

func (r *SQLRepository) UpdateProtected(
	ctx context.Context,
	job *Job,
	expectedStatus string,
	expectedUpdatedAt time.Time,
) error {
	if ctx == nil || job == nil || job.ID == 0 {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	actor, err := identity.FromContext(ctx)
	if err != nil || actor.UserID == 0 {
		return ErrForbidden
	}

	return r.UpdateProtectedAs(
		ctx,
		actor.UserID,
		job,
		expectedStatus,
		expectedUpdatedAt,
		true,
	)
}

func executeProtectedUpdate(
	ctx context.Context,
	executor protectedMutationExecutor,
	job *Job,
	expectedStatus string,
	expectedUpdatedAt time.Time,
) error {
	if ctx == nil ||
		job == nil ||
		job.ID == 0 ||
		expectedUpdatedAt.IsZero() {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if job.Status != expectedStatus &&
		!isAllowedStatusTransition(
			expectedStatus,
			job.Status,
		) {
		return ErrInvalidStatusTransition
	}

	now := time.Now().UTC().Truncate(time.Microsecond)

	minimumVersion := expectedUpdatedAt.UTC().
		Add(time.Microsecond)

	if now.Before(minimumVersion) {
		now = minimumVersion
	}

	result, err := executor.ExecContext(ctx, `
        UPDATE jobs
        SET
            title = $1,
            description = $2,
            location = $3,
            latitude = $4,
            longitude = $5,
            job_type = $6,
            listing_type = $7,
            budget = $8,
            status = $9,
            updated_at = GREATEST(
                $10::timestamp,
                updated_at + INTERVAL '1 microsecond'
            ),
            property_id = CASE
                WHEN $12::boolean THEN $13::bigint
                ELSE property_id
            END,
            job_purpose = COALESCE(NULLIF($16, ''), job_purpose),
requires_right_to_work = $17
        WHERE id = $11
          AND status = $14
          AND updated_at = $15
          AND (
              job_type = $6
              OR (
                  status <> 'pending_payment'
                  AND NOT EXISTS (
                      SELECT 1
                      FROM job_posting_payments p
                      WHERE p.job_id = jobs.id
                        AND p.status IN ('pending', 'paid')
                  )
              )
          )
    `,
		job.Title,
		job.Description,
		job.Location,
		job.Latitude,
		job.Longitude,
		job.JobType,
		job.ListingType,
		job.Budget,
		job.Status,
		now,
		job.ID,
		job.propertyIDChanged,
		job.PropertyID,
		expectedStatus,
		expectedUpdatedAt,
		job.JobPurpose,
		job.RequiresRightToWork,
	)

	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected != 1 {
		return ErrConcurrentJobUpdate
	}

	job.UpdatedAt = now
	job.propertyIDChanged = false

	return nil
}

var ErrProtectedJobUpdateUnavailable = errors.New(
	"protected job update unavailable",
)
