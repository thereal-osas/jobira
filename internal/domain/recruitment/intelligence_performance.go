package recruitment

import (
	"context"
	"database/sql"
	"errors"
)

type RecruitmentVacancyProgress struct {
	JobID              uint   `json:"job_id"`
	Title              string `json:"title"`
	Status             string `json:"status"`
	TotalVacancies     int64  `json:"total_vacancies"`
	FilledVacancies    int64  `json:"filled_vacancies"`
	RemainingVacancies int64  `json:"remaining_vacancies"`
	TotalApplications  int64  `json:"total_applications"`
	ConfirmedHires     int64  `json:"confirmed_hires"`
}

type RecruitmentPerformance struct {
	CompanyID                uint                         `json:"company_id"`
	TotalVacancies           int64                        `json:"total_vacancies"`
	FilledVacancies          int64                        `json:"filled_vacancies"`
	RemainingVacancies       int64                        `json:"remaining_vacancies"`
	OpenRemainingVacancies   int64                        `json:"open_remaining_vacancies"`
	TotalApplications        int64                        `json:"total_applications"`
	ConfirmedHires           int64                        `json:"confirmed_hires"`
	FullyAllocatedListings   int64                        `json:"fully_allocated_listings"`
	ApplicationsLast30Days   int64                        `json:"applications_last_30_days"`
	ConfirmedHiresLast30Days int64                        `json:"confirmed_hires_last_30_days"`
	VacancyFillPercent       float64                      `json:"vacancy_fill_percent"`
	ApplicationToHirePercent float64                      `json:"application_to_hire_percent"`
	Listings                 []RecruitmentVacancyProgress `json:"listings"`
}

func recruitmentPercentage(numerator, denominator int64) float64 {
	if numerator <= 0 || denominator <= 0 {
		return 0
	}

	if numerator >= denominator {
		return 100
	}

	return float64(numerator) * 100 / float64(denominator)
}

func (p *RecruitmentPerformance) addListing(
	listing RecruitmentVacancyProgress,
) {
	listing.RemainingVacancies =
		listing.TotalVacancies - listing.FilledVacancies

	if listing.RemainingVacancies < 0 {
		listing.RemainingVacancies = 0
	}

	p.TotalVacancies += listing.TotalVacancies
	p.FilledVacancies += listing.FilledVacancies
	p.RemainingVacancies += listing.RemainingVacancies
	p.TotalApplications += listing.TotalApplications
	p.ConfirmedHires += listing.ConfirmedHires

	if listing.Status == "open" {
		p.OpenRemainingVacancies += listing.RemainingVacancies
	}

	if listing.TotalVacancies > 0 &&
		listing.FilledVacancies >= listing.TotalVacancies {
		p.FullyAllocatedListings++
	}

	p.Listings = append(p.Listings, listing)
}

func (p *RecruitmentPerformance) calculateRates() {
	p.VacancyFillPercent = recruitmentPercentage(
		p.FilledVacancies,
		p.TotalVacancies,
	)

	p.ApplicationToHirePercent = recruitmentPercentage(
		p.ConfirmedHires,
		p.TotalApplications,
	)
}

func (r *SQLRepository) GetRecruitmentPerformance(
	ctx context.Context,
	companyID, requesterID uint,
) (RecruitmentPerformance, error) {
	result := RecruitmentPerformance{
		CompanyID: companyID,
		Listings:  make([]RecruitmentVacancyProgress, 0),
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

	var ownerID uint

	err = tx.QueryRowContext(ctx, `
        SELECT c.owner_id
        FROM companies c
        JOIN users owner ON owner.id = c.owner_id
        WHERE c.id = $1
          AND c.owner_id = $2
          AND c.account_type = 'recruiter'
          AND owner.role = 'recruiter'
          AND owner.account_family = 'recruiter'
          AND owner.account_status = 'active'
    `, companyID, requesterID).Scan(&ownerID)

	if errors.Is(err, sql.ErrNoRows) {
		return result, ErrHiringForbidden
	}

	if err != nil {
		return result, err
	}

	rows, err := tx.QueryContext(ctx, `
        WITH recruitment_jobs AS (
            SELECT id, title, status, vacancy_count
            FROM jobs
            WHERE company_id = $1
              AND job_purpose = 'recruitment'
              AND listing_type = 'job'
        ),
        application_outcomes AS (
            SELECT
                a.id,
                a.job_id,
                a.status,
                EXISTS (
                    SELECT 1
                    FROM recruitment_hiring_outcomes h
                    WHERE h.application_id = a.id
                      AND h.job_id = a.job_id
                      AND h.candidate_id = a.cleaner_id
                      AND h.hiring_company_id = $1
                      AND h.status = 'confirmed'
                ) AS confirmed
            FROM applications a
            JOIN recruitment_jobs j ON j.id = a.job_id
        )
        SELECT
            j.id,
            j.title,
            j.status,
            j.vacancy_count,
            COUNT(a.id) FILTER (
                WHERE a.status IN ('accepted','completed')
                   OR a.confirmed
            ),
            COUNT(a.id),
            COUNT(a.id) FILTER (WHERE a.confirmed)
        FROM recruitment_jobs j
        LEFT JOIN application_outcomes a ON a.job_id = j.id
        GROUP BY j.id, j.title, j.status, j.vacancy_count
        ORDER BY j.id DESC
    `, companyID)

	if err != nil {
		return result, err
	}
	defer rows.Close()

	for rows.Next() {
		var listing RecruitmentVacancyProgress

		if err := rows.Scan(
			&listing.JobID,
			&listing.Title,
			&listing.Status,
			&listing.TotalVacancies,
			&listing.FilledVacancies,
			&listing.TotalApplications,
			&listing.ConfirmedHires,
		); err != nil {
			return result, err
		}

		result.addListing(listing)
	}

	if err := rows.Err(); err != nil {
		return result, err
	}

	if err := rows.Close(); err != nil {
		return result, err
	}

	err = tx.QueryRowContext(ctx, `
        SELECT
            COUNT(a.id) FILTER (
                WHERE a.created_at >=
                    (NOW() AT TIME ZONE 'UTC') - INTERVAL '30 days'
            ),
            COUNT(DISTINCT h.application_id) FILTER (
                WHERE h.status = 'confirmed'
                  AND h.confirmed_at >= NOW() - INTERVAL '30 days'
            )
        FROM applications a
        JOIN jobs j ON j.id = a.job_id
        LEFT JOIN recruitment_hiring_outcomes h
          ON h.application_id = a.id
         AND h.job_id = a.job_id
         AND h.candidate_id = a.cleaner_id
         AND h.hiring_company_id = $1
        WHERE j.company_id = $1
          AND j.job_purpose = 'recruitment'
          AND j.listing_type = 'job'
    `, companyID).Scan(
		&result.ApplicationsLast30Days,
		&result.ConfirmedHiresLast30Days,
	)

	if err != nil {
		return result, err
	}

	result.calculateRates()

	if err := tx.Commit(); err != nil {
		return result, err
	}

	return result, nil
}
