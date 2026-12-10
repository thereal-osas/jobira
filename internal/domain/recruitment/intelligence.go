package recruitment

import (
	"context"
	"database/sql"
	"errors"
)

type RecruitmentIntelligence struct {
	CompanyID            uint             `json:"company_id"`
	OwnerID              uint             `json:"owner_id"`
	CompanyName          string           `json:"company_name"`
	TotalListings        int64            `json:"total_listings"`
	OpenListings         int64            `json:"open_listings"`
	PausedListings       int64            `json:"paused_listings"`
	ClosedListings       int64            `json:"closed_listings"`
	TotalApplications    int64            `json:"total_applications"`
	UniqueApplicants     int64            `json:"unique_applicants"`
	ViewedApplications   int64            `json:"viewed_applications"`
	AcceptedApplications int64            `json:"accepted_applications"`
	ConfirmedHires       int64            `json:"confirmed_hires"`
	ApplicationPipeline  map[string]int64 `json:"application_pipeline"`
}

func (r *SQLRepository) GetRecruitmentIntelligence(
	ctx context.Context,
	companyID, requesterID uint,
) (RecruitmentIntelligence, error) {
	result := RecruitmentIntelligence{
		CompanyID:           companyID,
		ApplicationPipeline: make(map[string]int64),
	}

	if companyID == 0 || requesterID == 0 {
		return result, ErrInvalidOutcome
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	})

	if err != nil {
		return result, err
	}
	defer tx.Rollback()

	err = tx.QueryRowContext(ctx, `
        SELECT c.owner_id, c.name
        FROM companies c
        JOIN users owner ON owner.id = c.owner_id
        WHERE c.id = $1
          AND c.owner_id = $2
          AND c.account_type = 'recruiter'
          AND owner.role = 'recruiter'
          AND owner.account_family = 'recruiter'
          AND owner.account_status = 'active'
    `, companyID, requesterID).Scan(
		&result.OwnerID,
		&result.CompanyName,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return result, ErrHiringForbidden
	}

	if err != nil {
		return result, err
	}

	err = tx.QueryRowContext(ctx, `
        SELECT
            COUNT(*),
            COUNT(*) FILTER (WHERE status = 'open'),
            COUNT(*) FILTER (WHERE status = 'paused'),
            COUNT(*) FILTER (WHERE status = 'closed')
        FROM jobs
        WHERE company_id = $1
          AND job_purpose = 'recruitment'
          AND listing_type = 'job'
    `, companyID).Scan(
		&result.TotalListings,
		&result.OpenListings,
		&result.PausedListings,
		&result.ClosedListings,
	)

	if err != nil {
		return result, err
	}

	err = tx.QueryRowContext(ctx, `
        SELECT
            COUNT(*),
            COUNT(DISTINCT a.cleaner_id),
            COUNT(*) FILTER (WHERE a.viewed_at IS NOT NULL),
            COUNT(*) FILTER (WHERE a.status = 'accepted')
        FROM applications a
        JOIN jobs j ON j.id = a.job_id
        WHERE j.company_id = $1
          AND j.job_purpose = 'recruitment'
          AND j.listing_type = 'job'
    `, companyID).Scan(
		&result.TotalApplications,
		&result.UniqueApplicants,
		&result.ViewedApplications,
		&result.AcceptedApplications,
	)

	if err != nil {
		return result, err
	}

	rows, err := tx.QueryContext(ctx, `
        SELECT a.status, COUNT(*)
        FROM applications a
        JOIN jobs j ON j.id = a.job_id
        WHERE j.company_id = $1
          AND j.job_purpose = 'recruitment'
          AND j.listing_type = 'job'
        GROUP BY a.status
        ORDER BY a.status
    `, companyID)

	if err != nil {
		return result, err
	}
	defer rows.Close()

	for rows.Next() {
		var status string
		var count int64

		if err := rows.Scan(&status, &count); err != nil {
			return result, err
		}

		result.ApplicationPipeline[status] = count
	}

	if err := rows.Err(); err != nil {
		return result, err
	}

	if err := rows.Close(); err != nil {
		return result, err
	}

	err = tx.QueryRowContext(ctx, `
        SELECT COUNT(DISTINCT h.application_id)
        FROM recruitment_hiring_outcomes h
        JOIN applications a
          ON a.id = h.application_id
         AND a.job_id = h.job_id
         AND a.cleaner_id = h.candidate_id
        JOIN jobs j ON j.id = h.job_id
        WHERE h.hiring_company_id = $1
          AND j.company_id = $1
          AND j.job_purpose = 'recruitment'
          AND j.listing_type = 'job'
          AND h.status = 'confirmed'
    `, companyID).Scan(&result.ConfirmedHires)

	if err != nil {
		return result, err
	}

	if err := tx.Commit(); err != nil {
		return result, err
	}

	return result, nil
}
