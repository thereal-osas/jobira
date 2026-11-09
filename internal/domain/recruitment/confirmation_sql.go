package recruitment

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var ErrHireNotConfirmable = errors.New(
	"hire cannot be confirmed: check application, vacany, company authorisation or duplicate outcome",
)

// ConfirmAcceptedHire atomically records an eligible recruitment hire.
// It does not award XP. XP intergration follows separately.
func (r *SQLRepository) ConfirmAcceptedHire(
	ctx context.Context,
	applicationID uint,
	companyID uint,
	actorUserID uint,
	employmentType EmploymentType,
) (*HiringOutcome, error) {
	if r == nil || r.db == nil ||
		applicationID == 0 ||
		companyID == 0 ||
		actorUserID == 0 ||
		!IsEligibleEmploymentType(string(employmentType)) {
		return nil, ErrInvalidOutcome
	}

	const query = `
			INSERT INTO recruitment_hiring_outcomes (
				application_id,
				job_id,
				hiring_company_id,
				candidate_id,
				employment_type,
				status,
				confirmed_by,
				confirmed_At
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
			WHERE a.id = $1
				AND j.company_id = $2
				AND LOWER(TRIM(a.status)) = 'accepted'
				AND LOWER(TRIM(J.listing_type)) = 'job'
				AND (
					c.owner_id = $3
					OR EXISTS (
						SELECT 1
						FROM company_members cm
						WHERE cm.company_id = c.id
						AND cm.user_id = $3
						AND LOWER(TRIM(cm.role)) IN ('owner', 'admin')
						AND LOWER(TRIM(cm.status)) = 'active'
					)
				)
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

	err := r.db.QueryRowContext(
		ctx,
		query,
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
		return nil, err
	}

	if confirmedBy.Valid {
		id := uint(confirmedBy.Int64)
		outcome.ConfirmedBy = &id
	}

	if confirmedAt.Valid {
		confirmedTime := confirmedAt.Time
		outcome.ConfirmedAt = &confirmedTime
	}

	if err := outcome.Validate(); err != nil {
		return nil, err
	}

	// Prevent accidental unused-import errors if time-based
	//confirmation fields are extended in this file.
	_ = time.Time{}

	return &outcome, nil
}
