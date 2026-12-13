package jobs

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

func lockMutationJob(
	ctx context.Context,
	tx *sql.Tx,
	id uint,
) (*Job, error) {
	var job Job

	err := tx.QueryRowContext(ctx, `
        SELECT id, client_id, company_id,
               property_id,
               COALESCE(job_purpose, ''),
               job_type, listing_type,
               status, updated_at
        FROM jobs
        WHERE id = $1
        FOR UPDATE
    `, id).Scan(
		&job.ID,
		&job.ClientID,
		&job.CompanyID,
		&job.PropertyID,
		&job.JobPurpose,
		&job.JobType,
		&job.ListingType,
		&job.Status,
		&job.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrJobNotFound
	}

	if err != nil {
		return nil, err
	}

	return &job, nil
}

func (r *SQLRepository) UpdateProtectedAs(
	ctx context.Context,
	actorID uint,
	job *Job,
	expectedStatus string,
	expectedUpdatedAt time.Time,
	requirePublishingEligibility bool,
) error {
	if ctx == nil || actorID == 0 ||
		job == nil || job.ID == 0 ||
		expectedUpdatedAt.IsZero() {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	persisted, err := lockMutationJob(ctx, tx, job.ID)
	if err != nil {
		return err
	}

	var verifiedRole string

	if err := authorizeTransactionalMutationActor(
		ctx, tx,
		mutationActor{
			ID:           actorID,
			verifiedRole: &verifiedRole,
		},
		persisted.ClientID,
		persisted.CompanyID,
	); err != nil {
		return err
	}

	if persisted.Status != expectedStatus ||
		!persisted.UpdatedAt.Equal(expectedUpdatedAt) {
		return ErrConcurrentJobUpdate
	}

	if job.ClientID != persisted.ClientID ||
		!sameOptionalUint(
			job.CompanyID, persisted.CompanyID,
		) {
		return ErrForbidden
	}

	if job.JobPurpose != persisted.JobPurpose {
		return ErrForbidden
	}

	candidate := *job

	if !candidate.propertyIDChanged {
		candidate.PropertyID = persisted.PropertyID
	}

	requiresEligibility :=
		requirePublishingEligibility ||
			candidate.Status == StatusOpen ||
			candidate.JobType != persisted.JobType ||
			candidate.ListingType != persisted.ListingType ||
			candidate.propertyIDChanged

	if requiresEligibility {
		publishingJob := candidate
		publishingJob.ClientID = actorID

		if verifiedRole == "admin" {
			publishingJob.ClientID = persisted.ClientID

			if persisted.CompanyID != nil {
				var workspaceOwnerID uint

				err := tx.QueryRowContext(ctx, `
SELECT owner_id
FROM companies
WHERE id = $1
FOR SHARE
`, *persisted.CompanyID).Scan(&workspaceOwnerID)

				if errors.Is(err, sql.ErrNoRows) {
					return ErrForbidden
				}
				if err != nil {
					return err
				}
				if workspaceOwnerID == 0 {
					return ErrForbidden
				}

				publishingJob.ClientID = workspaceOwnerID
			}
		}

		if err := authorizeTransactionalJobPurpose(
			ctx, tx,
			&publishingJob,
			persisted.JobPurpose,
		); err != nil {
			return err
		}
	}

	if requiresEligibility {
		if err := executeProtectedUpdate(
			ctx, tx, &candidate,
			expectedStatus,
			expectedUpdatedAt,
		); err != nil {
			return err
		}
	} else {
		if err := executeModerationOnlyUpdate(
			ctx, tx, &candidate,
			expectedStatus,
			expectedUpdatedAt,
		); err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	*job = candidate

	return nil
}

func (r *SQLRepository) DeleteAs(
	ctx context.Context,
	actorID uint,
	jobID uint,
) error {
	if ctx == nil || actorID == 0 || jobID == 0 {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	persisted, err := lockMutationJob(ctx, tx, jobID)
	if err != nil {
		return err
	}

	if err := authorizeTransactionalMutationActor(
		ctx, tx,
		mutationActor{ID: actorID},
		persisted.ClientID,
		persisted.CompanyID,
	); err != nil {
		return err
	}

	result, err := tx.ExecContext(ctx, `
        DELETE FROM jobs
        WHERE id = $1
    `, jobID)

	if err != nil {
		return classifyJobDeletionError(err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected != 1 {
		return ErrJobNotFound
	}

	return classifyJobDeletionError(tx.Commit())
}

func executeModerationOnlyUpdate(
	ctx context.Context,
	tx *sql.Tx,
	job *Job,
	expectedStatus string,
	expectedUpdatedAt time.Time,
) error {
	if ctx == nil || tx == nil ||
		job == nil || job.ID == 0 ||
		expectedUpdatedAt.IsZero() {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if job.Status != "paused" &&
		job.Status != "closed" {
		return ErrInvalidStatusTransition
	}

	if !isAllowedStatusTransition(
		expectedStatus, job.Status,
	) {
		return ErrInvalidStatusTransition
	}

	if job.propertyIDChanged {
		return ErrForbidden
	}

	now := time.Now().UTC().Truncate(time.Microsecond)

	minimumVersion := expectedUpdatedAt.UTC().
		Add(time.Microsecond)

	if now.Before(minimumVersion) {
		now = minimumVersion
	}

	result, err := tx.ExecContext(ctx, `
        UPDATE jobs
        SET status = $1,
            updated_at = GREATEST(
                $2::timestamp,
                updated_at + INTERVAL '1 microsecond'
            )
        WHERE id = $3
          AND status = $4
          AND updated_at = $5
          AND title IS NOT DISTINCT FROM $6
          AND description IS NOT DISTINCT FROM $7
          AND location IS NOT DISTINCT FROM $8
          AND latitude IS NOT DISTINCT FROM $9
          AND longitude IS NOT DISTINCT FROM $10
          AND budget IS NOT DISTINCT FROM $11
          AND job_type IS NOT DISTINCT FROM $12
          AND listing_type IS NOT DISTINCT FROM $13
          AND property_id IS NOT DISTINCT FROM $14
          AND COALESCE(job_purpose, '') = $15
          AND client_id = $16
          AND company_id IS NOT DISTINCT FROM $17
          AND requires_right_to_work IS NOT DISTINCT FROM $18
    `,
		job.Status,
		now,
		job.ID,
		expectedStatus,
		expectedUpdatedAt,
		job.Title,
		job.Description,
		job.Location,
		job.Latitude,
		job.Longitude,
		job.Budget,
		job.JobType,
		job.ListingType,
		job.PropertyID,
		job.JobPurpose,
		job.ClientID,
		job.CompanyID,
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
		return ErrForbidden
	}

	job.UpdatedAt = now
	job.propertyIDChanged = false

	return nil
}
