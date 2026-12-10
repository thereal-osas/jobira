package profiles

import (
	"context"
	"database/sql"
	"errors"
)

func (r *SQLRepository) GetPublicByUserID(ctx context.Context, userID uint) (*CleanerProfile, error) {
	query := `
		SELECT
			cp.id,
			cp.user_id,
			cp.bio,
			cp.location,
			cp.country,
			cp.city,
			cp.region,
			cp.postcode_area,
			cp.latitude,
			cp.longitude,
			cp.availability_status,
			cp.travel_radius_miles,
			cp.jobs_completed,
			cp.jobs_cancelled,
			cp.response_rate,
			cp.reliability_score,
			cp.badge,
			cp.years_experience,
			cp.hourly_rate,
			cp.services_offered,
			cp.is_verified,
			cp.verification_status,
			cp.created_at,
			cp.updated_at,
			u.full_name,
			u.public_code
		FROM cleaner_profiles cp
		INNER JOIN users u
			ON u.id = cp.user_id
		WHERE cp.user_id = $1
		AND u.account_status <> 'suspended'
		LIMIT 1
	`

	var profile CleanerProfile

	err := r.db.QueryRowContext(ctx, query, userID).Scan(
		&profile.ID,
		&profile.UserID,
		&profile.Bio,
		&profile.Location,
		&profile.Country,
		&profile.City,
		&profile.Region,
		&profile.PostcodeArea,
		&profile.Latitude,
		&profile.Longitude,
		&profile.AvailabilityStatus,
		&profile.TravelRadiusMiles,
		&profile.JobsCompleted,
		&profile.JobsCancelled,
		&profile.ResponseRate,
		&profile.ReliabilityScore,
		&profile.Badge,
		&profile.YearsExperience,
		&profile.HourlyRate,
		&profile.ServicesOffered,
		&profile.IsVerified,
		&profile.VerificationStatus,
		&profile.CreatedAt,
		&profile.UpdatedAt,
		&profile.FullName,
		&profile.PublicCode,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrProfileNotFound
	}

	if err != nil {
		return nil, err
	}

	return &profile, nil
}
