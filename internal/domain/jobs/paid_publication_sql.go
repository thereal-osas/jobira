package jobs

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var ErrPaidPublicationRequired = errors.New(
	"verified posting payment required",
)

func (r *SQLRepository) PublishPaidJobAtomic(
	ctx context.Context,
	jobID uint,
	countDaily bool,
	countUsage bool,
) (*Job, error) {
	if ctx == nil || jobID == 0 {
		return nil, ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var job Job

	err = tx.QueryRowContext(ctx, `
        SELECT
            id, client_id, company_id, property_id,
            title, description, location,
            latitude, longitude, job_type,
            listing_type, budget, status,
            created_at, updated_at
        FROM jobs
        WHERE id = $1
        FOR UPDATE
    `, jobID).Scan(
		&job.ID,
		&job.ClientID,
		&job.CompanyID,
		&job.PropertyID,
		&job.Title,
		&job.Description,
		&job.Location,
		&job.Latitude,
		&job.Longitude,
		&job.JobType,
		&job.ListingType,
		&job.Budget,
		&job.Status,
		&job.CreatedAt,
		&job.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrJobNotFound
	}

	if err != nil {
		return nil, err
	}

	if job.Status != StatusPendingPayment &&
		job.Status != StatusOpen {
		return nil, ErrInvalidStatusTransition
	}

	var paymentID uint

	err = tx.QueryRowContext(ctx, `
        SELECT id
        FROM job_posting_payments
        WHERE job_id = $1
          AND user_id = $2
          AND LOWER(BTRIM(job_type)) =
              LOWER(BTRIM($3::text))
          AND status = 'paid'
          AND amount_pence > 0
          AND currency = 'gbp'
          AND NULLIF(
              BTRIM(stripe_checkout_session_id), ''
          ) IS NOT NULL
          AND NULLIF(
              BTRIM(stripe_payment_intent_id), ''
          ) IS NOT NULL
        FOR SHARE
    `, job.ID, job.ClientID, job.JobType).Scan(
		&paymentID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPaidPublicationRequired
	}

	if err != nil {
		return nil, err
	}

	// A verified replay must not increment counters again.
	if job.Status == StatusOpen {
		if err := tx.Commit(); err != nil {
			return nil, err
		}

		return &job, nil
	}

	if err := authorizePaidPublicationPurpose(
		ctx, tx, &job,
	); err != nil {
		return nil, err
	}

	now := time.Now().UTC()

	result, err := tx.ExecContext(ctx, `
        UPDATE jobs
        SET status = 'open',
            updated_at = $2
        WHERE id = $1
          AND status = 'pending_payment'
    `, job.ID, now)

	if err != nil {
		return nil, err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}

	if affected != 1 {
		return nil, ErrInvalidStatusTransition
	}

	if countUsage {
		_, err = tx.ExecContext(ctx, `
            INSERT INTO user_usage (
                user_id,
                application_count,
                job_post_count,
                free_application_limit,
                free_job_post_limit,
                monetisation_enabled,
                trial_started_at,
                created_at,
                updated_at
            )
            VALUES ($1, 0, 1, 5, 2, false, $2, $2, $2)
            ON CONFLICT (user_id)
            DO UPDATE SET
                job_post_count =
                    user_usage.job_post_count + 1,
                updated_at = EXCLUDED.updated_at
        `, job.ClientID, now)

		if err != nil {
			return nil, err
		}
	}

	if countDaily {
		_, err = tx.ExecContext(ctx, `
            INSERT INTO user_daily_access (
                user_id,
                access_date,
                applications_today,
                jobs_posted_today,
                created_at,
                updated_at
            )
            VALUES ($1, CURRENT_DATE, 0, 1, $2, $2)
            ON CONFLICT (user_id, access_date)
            DO UPDATE SET
                jobs_posted_today =
                    user_daily_access.jobs_posted_today + 1,
                updated_at = EXCLUDED.updated_at
        `, job.ClientID, now)

		if err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	job.Status = StatusOpen
	job.UpdatedAt = now

	return &job, nil
}

var ErrPaidPublicationUnavailable = errors.New(
	"atomic paid publication unavailable",
)
