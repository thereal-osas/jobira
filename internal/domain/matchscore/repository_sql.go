package matchscore

import (
	"context"
	"database/sql"
	"errors"
)

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(
	db *sql.DB,
) *SQLRepository {
	return &SQLRepository{
		db: db,
	}
}

func (r *SQLRepository) JobBelongsToClient(ctx context.Context, jobID uint, clientID uint) (bool, error) {
	query := `
		SELECT EXISTS (
			SELECT 1
			FROM jobs
			WHERE id = $1
			AND client_id = $2
		)
	`

	var exists bool

	err := r.db.QueryRowContext(
		ctx,
		query,
		jobID,
		clientID,
	).Scan(
		&exists,
	)

	if err != nil {
		return false, err
	}

	return exists, nil
}

func (r *SQLRepository) ListCandidates(ctx context.Context, jobID uint, clientID uint) ([]CandidateData, error) {
	query := `
		SELECT
			a.id,
			a.job_id,
			j.client_id,
			a.cleaner_id,

			COALESCE(u.full_name, ''),

			COALESCE(j.job_type, ''),
			COALESCE(j.location, ''),

			COALESCE(cp.location, ''),
			COALESCE(cp.postcode_area, ''),
			COALESCE(cp.services_offered, ''),
			COALESCE(cp.availability_status, ''),

			COALESCE(cp.is_verified, false),

			COALESCE(cp.reliability_score, 0),
			COALESCE(cp.response_rate, 0),
			COALESCE(cr.average_response_minutes, 0),

			COALESCE(cr.average_rating, 0),
			COALESCE(cr.total_reviews, 0),


			COALESCE(cr.badge, '') AS badge,

			j.latitude,
			j.longitude,
			cp.latitude,
			cp.longitude,
			COALESCE(cp.travel_radius_miles, 0)

		FROM applications a

		INNER JOIN jobs j
			ON j.id = a.job_id

		INNER JOIN users u
			ON u.id = a.cleaner_id

		LEFT JOIN cleaner_profiles cp
			ON cp.user_id = a.cleaner_id

		LEFT JOIN cleaner_reputation cr
			ON cr.cleaner_id = a.cleaner_id

		WHERE a.job_id = $1
		AND j.client_id = $2
		AND a.status IN (
			'pending',
			'shortlisted'
		)

		ORDER BY a.created_at ASC
	`

	rows, err := r.db.QueryContext(
		ctx,
		query,
		jobID,
		clientID,
	)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var candidates []CandidateData

	for rows.Next() {
		var candidate CandidateData

		err := rows.Scan(
			&candidate.ApplicationID,
			&candidate.JobID,
			&candidate.ClientID,
			&candidate.CleanerID,

			&candidate.CleanerName,

			&candidate.JobType,
			&candidate.JobLocation,

			&candidate.CleanerLocation,
			&candidate.CleanerPostcodeArea,
			&candidate.ServicesOffered,
			&candidate.AvailabilityStatus,

			&candidate.IsVerified,

			&candidate.ReliabilityScore,
			&candidate.ResponseRate,
			&candidate.AverageResponseMinutes,

			&candidate.AverageRating,
			&candidate.TotalReviews,

			&candidate.Badge,

			&candidate.JobLatitude,
			&candidate.JobLongitude,
			&candidate.CleanerLatitude,
			&candidate.CleanerLongitude,
			&candidate.TravelRadiusMiles,
		)
		if err != nil {
			return nil, err
		}

		candidates = append(candidates, candidate)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return candidates, nil
}

func (r *SQLRepository) ListOpenJobsForCleaner(ctx context.Context, cleanerID uint) ([]JobCandidateData, error) {
	query := `
		SELECT
			j.id,
			j.client_id,
			$1,

			COALESCE(j.title, ''),
			COALESCE(j.description, ''),
			COALESCE(j.location, ''),
			COALESCE(j.job_type, ''),
			COALESCE(j.listing_type, ''),
			COALESCE(j.budget, 0),

			COALESCE(cp.location, ''),
			COALESCE(cp.postcode_area, ''),
			COALESCE(cp.services_offered, ''),
			COALESCE(cp.availability_status, ''),

			j.latitude,
			j.longitude,
			cp.latitude,
			cp.longitude,
			COALESCE(cp.travel_radius_miles, 0)

		FROM jobs j

		INNER JOIN cleaner_profiles cp
			ON cp.user_id = $1

		WHERE j.status = 'open'

		AND j.client_id <> $1

		AND NOT EXISTS (
			SELECT 1
			FROM applications a
			WHERE a.job_id = j.id
			AND a.cleaner_id = $1
		)

		AND NOT EXISTS (
			SELECT 1
			FROM blocked_cleaners bc
			WHERE bc.client_id = j.client_id
			AND bc.cleaner_id = $1
		)

		ORDER BY j.created_at DESC, j.id DESC
	`

	rows, err := r.db.QueryContext(
		ctx,
		query,
		cleanerID,
	)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	matches := make(
		[]JobCandidateData,
		0,
	)

	for rows.Next() {
		var candidate JobCandidateData

		if err := rows.Scan(
			&candidate.JobID,
			&candidate.ClientID,
			&candidate.CleanerID,

			&candidate.Title,
			&candidate.Description,
			&candidate.JobLocation,
			&candidate.JobType,
			&candidate.ListingType,
			&candidate.Budget,

			&candidate.CleanerLocation,
			&candidate.CleanerPostcodeArea,
			&candidate.ServicesOffered,
			&candidate.AvailabilityStatus,

			&candidate.JobLatitude,
			&candidate.JobLongitude,
			&candidate.CleanerLatitude,
			&candidate.CleanerLongitude,
			&candidate.TravelRadiusMiles,
		); err != nil {
			return nil, err
		}

		matches = append(
			matches,
			candidate,
		)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return matches, nil
}

func scanBoolResult(
	row *sql.Row,
) (bool, error) {
	var value bool

	err := row.Scan(
		&value,
	)

	if errors.Is(
		err, sql.ErrNoRows,
	) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return value, nil
}
