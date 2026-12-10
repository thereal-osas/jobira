package recruitment

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ConfirmAcceptedHireWithOutbox saves a confirmed hire and
// its XP reconciliation event in the same transaction.
//
// Neither record is committed unless both writes succeed.
func (r *SQLRepository) ConfirmAcceptedHireWithOutbox(
	ctx context.Context,
	applicationID uint,
	companyID uint,
	actorUserID uint,
	employmentType EmploymentType,
) (*HiringOutcome, error) {
	if applicationID == 0 ||
		companyID == 0 ||
		actorUserID == 0 ||
		!IsEligibleEmploymentType(string(employmentType)) {
		return nil, ErrInvalidOutcome
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf(
			"begin recruitment confirmation transaction: %w",
			err,
		)
	}
	defer tx.Rollback()

	const confirmQuery = `
		INSERT INTO recruitment_hiring_outcomes (
			application_id,
			job_id,
			hiring_company_id,
			candidate_id,
			employment_type,
			status,
			confirmed_by,
			confirmed_at
		)
		SELECT
			a.id,
			j.id,
			j.company_id,
			a.cleaner_id,
			$4,
			'confirmed',
			$3,
			NOW()
		FROM applications a
		JOIN jobs j ON j.id = a.job_id
		JOIN companies c ON c.id = j.company_id
            JOIN users workspace_owner ON workspace_owner.id = c.owner_id
            JOIN users confirmation_actor ON confirmation_actor.id = $3
		WHERE a.id = $1
			AND j.company_id = $2
			AND LOWER(TRIM(a.status)) = 'accepted'
			AND LOWER(TRIM(j.listing_type)) = 'job'
			AND j.job_purpose = 'recruitment'
            AND c.account_type IN ('company', 'recruiter')
            AND workspace_owner.account_status = 'active'
            AND workspace_owner.account_family = c.account_type
            AND workspace_owner.role = c.account_type
            AND confirmation_actor.account_status = 'active'
            AND (
                c.account_type = 'company'
                OR c.owner_id = $3
            )
			AND (
			c.owner_id = $3
			OR EXISTS (
				SELECT 1
				FROM company_members cm
				WHERE cm.company_id = c.id
				AND cm.user_id = $3
				AND LOWER(TRIM(cm.role)) IN ('owner', 'admin')
				AND LOWER(TRIM(cm.status)) = 'active'
                                FOR SHARE OF cm
			)
			)
		FOR SHARE OF a, j, c, workspace_owner, confirmation_actor
		ON CONFLICT (application_id) DO NOTHING
		RETURNING
			id,
			application_id,
			job_id,
			hiring_company_id,
			candidate_id,
			employment_type,
			status,
			confirmed_by,
			confirmed_at,
			created_at,
			updated_at
	`

	var outcome HiringOutcome
	var confirmedBy sql.NullInt64
	var confirmedAt sql.NullTime

	err = tx.QueryRowContext(
		ctx,
		confirmQuery,
		applicationID,
		companyID,
		actorUserID,
		employmentType,
	).Scan(
		&outcome.ID,
		&outcome.ApplicationID,
		&outcome.JobID,
		&outcome.HiringCompanyID,
		&outcome.CandidateID,
		&outcome.EmploymentType,
		&outcome.Status,
		&confirmedBy,
		&confirmedAt,
		&outcome.CreatedAt,
		&outcome.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrHireNotConfirmable
	}
	if err != nil {
		return nil, fmt.Errorf(
			"confirm recruitment hire: %w",
			err,
		)
	}

	if confirmedBy.Valid {
		id := uint(confirmedBy.Int64)
		outcome.ConfirmedBy = &id
	}

	if confirmedAt.Valid {
		t := confirmedAt.Time
		outcome.ConfirmedAt = &t
	}

	if !outcome.EligibleForHiringXP() {
		return nil, ErrInvalidOutcome
	}

	const outboxQuery = `
		INSERT INTO recruitment_xp_outbox (
			hiring_outcome_id,
			hiring_company_id,
			candidate_id,
			status
		)
		VALUES ($1, $2, $3, 'pending')
	`

	_, err = tx.ExecContext(
		ctx,
		outboxQuery,
		outcome.ID,
		outcome.HiringCompanyID,
		outcome.CandidateID,
	)
	if err != nil {
		return nil, fmt.Errorf(
			"queue recruitment XP reconciliation: %w",
			err,
		)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf(
			"commit recruitment confirmation: %w",
			err,
		)
	}

	return &outcome, nil
}
