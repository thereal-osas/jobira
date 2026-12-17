package profiles

import (
	"context"
	"database/sql"
	"errors"
	"github.com/rodrigueghenda/jobira/internal/adminaudit"
	"github.com/rodrigueghenda/jobira/internal/domain/geolocation"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"strconv"
	"strings"
	"time"
)

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{
		db: db,
	}
}

// hasApprovedIDCheck is true when user $1 has an ID check approved by an
// admin. That alone makes a professional verified.
const hasApprovedIDCheck = `EXISTS (
			SELECT 1
			FROM verification_requests
			WHERE user_id = $1
			  AND company_id IS NULL
			  AND verification_type = 'id_check'
			  AND status = 'approved'
			  AND (expires_at IS NULL OR expires_at > NOW())
		)`

func (r *SQLRepository) Create(ctx context.Context, profile *CleanerProfile) error {
	query := `
		INSERT INTO cleaner_profiles (
			user_id,
			bio,
			country,
			city,
			region,
			postcode_area,
			latitude,
			longitude,
			availability_status,
			travel_radius_miles,
			location,
			years_experience,
			hourly_rate,
			services_offered,
			is_verified,
			verification_status,
			created_at,
			updated_at
		)
		SELECT $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14,
			$15 OR approved_id.present,
			CASE WHEN approved_id.present THEN 'verified' ELSE $16 END,
			$17, $18
		FROM (SELECT ` + hasApprovedIDCheck + ` AS present) approved_id
		RETURNING id
	`

	now := time.Now()

	profile.IsVerified = false
	profile.VerificationStatus = "pending"
	profile.CreatedAt = now
	profile.UpdatedAt = now

	err := r.db.QueryRowContext(
		ctx,
		query,
		profile.UserID,
		profile.Bio,
		profile.Country,
		profile.City,
		profile.Region,
		profile.PostcodeArea,
		profile.Latitude,
		profile.Longitude,
		profile.AvailabilityStatus,
		profile.TravelRadiusMiles,
		profile.Location,
		profile.YearsExperience,
		profile.HourlyRate,
		profile.ServicesOffered,
		profile.IsVerified,
		profile.VerificationStatus,
		profile.CreatedAt,
		profile.UpdatedAt,
	).Scan(&profile.ID)

	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			return ErrProfileAlreadyExists
		}

		return err
	}

	return nil
}

func (r *SQLRepository) GetByUserID(ctx context.Context, userID uint) (*CleanerProfile, error) {
	query := `
		SELECT
			id,
			user_id,
			bio,
			location,
			country,
			city,
			region,
			postcode_area,
			latitude,
			longitude,
			availability_status,
			travel_radius_miles,
			jobs_completed,
			jobs_cancelled,
			response_rate,
			reliability_score,
			Badge,
			years_experience,
			hourly_rate,
			services_offered,
			is_verified,
			verification_status,
			created_at,
			updated_at
		FROM cleaner_profiles
		WHERE user_id = $1
		LIMIT 1
	`

	var profiles CleanerProfile

	err := r.db.QueryRowContext(ctx, query, userID).Scan(
		&profiles.ID,
		&profiles.UserID,
		&profiles.Bio,
		&profiles.Location,
		&profiles.Country,
		&profiles.City,
		&profiles.Region,
		&profiles.PostcodeArea,
		&profiles.Latitude,
		&profiles.Longitude,
		&profiles.AvailabilityStatus,
		&profiles.TravelRadiusMiles,
		&profiles.JobsCompleted,
		&profiles.JobsCancelled,
		&profiles.ResponseRate,
		&profiles.ReliabilityScore,
		&profiles.Badge,
		&profiles.YearsExperience,
		&profiles.HourlyRate,
		&profiles.ServicesOffered,
		&profiles.IsVerified,
		&profiles.VerificationStatus,
		&profiles.CreatedAt,
		&profiles.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrProfileNotFound
	}

	if err != nil {
		return nil, err
	}

	return &profiles, nil
}

func (r *SQLRepository) Update(ctx context.Context, profile *CleanerProfile) error {

	query := `
    UPDATE cleaner_profiles
    SET
        bio = $1,
        location = $2,
        country = $3,
        city = $4,
        region = $5,
        postcode_area = $6,
        latitude = $7,
        longitude = $8,
        availability_status = $9,
        travel_radius_miles = $10,
        years_experience = $11,
        hourly_rate = $12,
        services_offered = $13,
        reliability_score = $14,
        badge = $15,
        updated_at = $16
    WHERE user_id = $17
`

	result, err := r.db.ExecContext(
		ctx,
		query,
		profile.Bio,
		profile.Location,
		profile.Country,
		profile.City,
		profile.Region,
		profile.PostcodeArea,
		profile.Latitude,
		profile.Longitude,
		profile.AvailabilityStatus,
		profile.TravelRadiusMiles,
		profile.YearsExperience,
		profile.HourlyRate,
		profile.ServicesOffered,
		profile.ReliabilityScore,
		profile.Badge,
		time.Now(),
		profile.UserID,
	)

	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrProfileNotFound
	}

	return nil
}

func (r *SQLRepository) UpdateVerificationStatus(ctx context.Context, userID uint, status string, verified bool) error {
	admin, err := identity.FromContext(ctx)
	if err != nil || admin.UserID == 0 || admin.Role != "admin" {
		return errors.New("authenticated administrator required")
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var previousStatus string
	var previousVerified bool

	err = tx.QueryRowContext(ctx, `
        SELECT verification_status, is_verified
        FROM cleaner_profiles
        WHERE user_id = $1
        FOR UPDATE
    `, userID).Scan(&previousStatus, &previousVerified)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrProfileNotFound
	}
	if err != nil {
		return err
	}

	if verified {
		var identityChecked bool

		if err := tx.QueryRowContext(
			ctx, "SELECT "+hasApprovedIDCheck, userID,
		).Scan(&identityChecked); err != nil {
			return err
		}

		if !identityChecked {
			return ErrIdentityCheckRequired
		}
	}

	result, err := tx.ExecContext(ctx, `
        UPDATE cleaner_profiles
        SET
            verification_status = $1,
            is_verified = $2,
            updated_at = $3
        WHERE user_id = $4
    `, status, verified, time.Now(), userID)

	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrProfileNotFound
	}

	err = adminaudit.Record(ctx, tx, adminaudit.Entry{
		AdminUserID: admin.UserID,
		Action:      "profile.verification.update",
		TargetType:  "user",
		TargetID:    userID,
		PreviousState: map[string]string{
			"verification_status": previousStatus,
			"is_verified":         strconv.FormatBool(previousVerified),
		},
		NewState: map[string]string{
			"verification_status": status,
			"is_verified":         strconv.FormatBool(verified),
		},
	})

	if err != nil {
		return err
	}

	return tx.Commit()
}

func (r *SQLRepository) UpdateAvailabilityStatus(ctx context.Context, userID uint, status string) error {
	query := `
		UPDATE cleaner_profiles
		SET
			availability_status = $1,
			updated_at = $2
		WHERE user_id = $3
	`

	result, err := r.db.ExecContext(
		ctx,
		query,
		status,
		time.Now(),
		userID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrProfileNotFound
	}

	return nil
}

func (r *SQLRepository) Search(ctx context.Context, req SearchProfilesRequest) ([]CleanerProfile, error) {
	query := `
		SELECT
			id,
			user_id,
			bio,
			location,
			country,
			city,
			region,
			postcode_area,
			latitude,
			longitude,
			availability_status,
			travel_radius_miles,
			Jobs_Completed,
			Jobs_Cancelled,
			Response_Rate,
			Reliability_Score,
			Badge,
			years_experience,
			hourly_rate,
			services_offered,
			is_verified,
			verification_status,
			created_at,
			updated_at,
			COALESCE(
				(SELECT u.full_name FROM users u WHERE u.id = cleaner_profiles.user_id),
				''
			) AS full_name,
			COALESCE(
				(SELECT u.public_code FROM users u WHERE u.id = cleaner_profiles.user_id),
				''
			) AS public_code
		FROM cleaner_profiles
		WHERE 1=1
                AND EXISTS (
                    SELECT 1
                    FROM users profile_owner
                    WHERE profile_owner.id = cleaner_profiles.user_id
                      AND profile_owner.account_status = 'active'
                )
	`

	args := []interface{}{}
	argPosition := 1

	if req.ClientID > 0 {
		query += `
		AND  user_id NOT IN (
			SELECT cleaner_id
			FROM blocked_cleaners
			WHERE client_id = $` + strconv.Itoa(argPosition) + `
		)
	`
		args = append(args, req.ClientID)
		argPosition++
	}

	// Clients can look a cleaner up by name or by their short code.
	if req.Query != "" {
		query += ` AND user_id IN (
			SELECT id FROM users
			WHERE LOWER(full_name) LIKE LOWER($` + strconv.Itoa(argPosition) + `)
			OR LOWER(public_code) LIKE LOWER($` + strconv.Itoa(argPosition) + `)
		)`
		args = append(args, "%"+req.Query+"%")
		argPosition++
	}

	if req.Country != "" {
		query += " AND LOWER(country) = LOWER($" + strconv.Itoa(argPosition) + ")"
		args = append(args, req.Country)
		argPosition++
	}

	if req.City != "" {
		query += " AND LOWER(city) = LOWER($" + strconv.Itoa(argPosition) + ")"
		args = append(args, req.City)
		argPosition++
	}

	if req.Region != "" {
		query += " AND LOWER(region) = LOWER($" + strconv.Itoa(argPosition) + ")"
		args = append(args, req.Region)
		argPosition++
	}

	if req.PostcodeArea != "" {
		query += " AND LOWER(postcode_area) = LOWER($" + strconv.Itoa(argPosition) + ")"
		args = append(args, req.PostcodeArea)
		argPosition++
	}

	if req.AvailabilityStatus != "" {
		query += " AND LOWER(availability_status) = LOWER($" + strconv.Itoa(argPosition) + ")"
		args = append(args, req.AvailabilityStatus)
		argPosition++
	}

	if req.ServicesOffered != "" {
		query += " AND LOWER(services_offered) LIKE LOWER($" + strconv.Itoa(argPosition) + ")"
		args = append(args, "%"+req.ServicesOffered+"%")
		argPosition++
	}

	if req.MinExperience > 0 {
		query += " AND years_experience >= $" + strconv.Itoa(argPosition)
		args = append(args, req.MinExperience)
		argPosition++
	}

	if req.MaxHourlyRate > 0 {
		query += " AND hourly_rate <= $" + strconv.Itoa(argPosition)
		args = append(args, req.MaxHourlyRate)
		argPosition++
	}

	if req.MaxTravelRadius > 0 {
		query += " AND travel_radius_miles <= $" + strconv.Itoa(argPosition)
		args = append(args, req.MaxTravelRadius)
		argPosition++
	}

	if req.IsVerified != nil {
		query += " AND is_verified = $" + strconv.Itoa(argPosition)
		args = append(args, *req.IsVerified)
		argPosition++
	}

	query += " ORDER BY is_verified DESC, years_experience DESC, created_at DESC"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var profiles []CleanerProfile

	for rows.Next() {
		var profile CleanerProfile

		err := rows.Scan(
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

		if err != nil {
			return nil, err
		}

		profiles = append(profiles, profile)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return profiles, nil
}

func (r *SQLRepository) IncrementJobsCompleted(ctx context.Context, userID uint) error {
	query := `
		UPDATE cleaner_profiles
		SET
			jobs_completed = jobs_completed + 1,
			updated_at = $1
		WHERE user_id = $2
	`

	_, err := r.db.ExecContext(ctx, query, time.Now(), userID)

	return err
}

func (r *SQLRepository) IncrementJobsCancelled(ctx context.Context, userID uint) error {
	query := `
		UPDATE cleaner_profiles
		SET
			jobs_cancelled = jobs_cancelled + 1,
			updated_at = $1
		WHERE user_id = $2
	`

	_, err := r.db.ExecContext(ctx, query, time.Now(), userID)

	return err
}

func (r *SQLRepository) RecalculateReputation(ctx context.Context, userID uint) error {
	profile, err := r.GetByUserID(ctx, userID)
	if err != nil {
		return err
	}

	profile.ReliabilityScore = calculateReliabilityScore(profile)
	profile.Badge = calculateCleanerBadge(profile)

	query := `
		UPDATE cleaner_profiles
		SET
			reliability_score = $1,
			badge = $2,
			updated_at = $3
		WHERE user_id = $4
	`

	_, err = r.db.ExecContext(
		ctx,
		query,
		profile.ReliabilityScore,
		profile.Badge,
		time.Now(),
		userID,
	)

	return err
}
func (r *SQLRepository) GetCompletedJobs(ctx context.Context, userID uint) ([]JobHistoryItem, error) {
	query := `
		SELECT DISTINCT ON (a.id)
			a.id,
			a.job_id,
			j.title,
			b.status,
			j.location,
			COALESCE(b.completed_at, b.closed_at, b.updated_at)
		FROM applications a
		INNER JOIN jobs j ON j.id = a.job_id
		INNER JOIN bookings b ON b.application_id = a.id
		WHERE a.cleaner_id = $1
		AND b.cleaner_id = $1
		AND b.status IN ('completed', 'closed')
		ORDER BY a.id, COALESCE(b.completed_at, b.closed_at, b.updated_at) DESC
	`

	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var history []JobHistoryItem

	for rows.Next() {
		var item JobHistoryItem

		err := rows.Scan(
			&item.ApplicationID,
			&item.JobID,
			&item.JobTitle,
			&item.Status,
			&item.Location,
			&item.CreatedAt,
		)
		if err != nil {
			return nil, err
		}

		history = append(history, item)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return history, nil
}

func (r *SQLRepository) GetCancelledJobs(ctx context.Context, userID uint) ([]JobHistoryItem, error) {
	query := `
		SELECT DISTINCT ON (a.id)
			a.id,
			a.job_id,
			j.title,
			b.status,
			j.location,
			COALESCE(b.cancelled_at, b.updated_at)
		FROM applications a
		INNER JOIN jobs j ON j.id = a.job_id
		INNER JOIN bookings b ON b.application_id = a.id
		WHERE a.cleaner_id = $1
		AND b.cleaner_id = $1
		AND b.status = 'cancelled'
		ORDER BY a.id, COALESCE(b.cancelled_at, b.updated_at) DESC
	`

	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var history []JobHistoryItem

	for rows.Next() {
		var item JobHistoryItem

		if err := rows.Scan(
			&item.ApplicationID,
			&item.JobID,
			&item.JobTitle,
			&item.Status,
			&item.Location,
			&item.CreatedAt,
		); err != nil {
			return nil, err
		}

		history = append(history, item)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return history, nil
}

func (r *SQLRepository) GetFullHistory(ctx context.Context, userID uint) ([]JobHistoryItem, error) {
	query := `
		SELECT DISTINCT ON (a.id)
			a.id,
			a.job_id,
			j.title,
			COALESCE(b.status, a.status),
			j.location,
			COALESCE(
				b.closed_at,
				b.cancelled_at,
				b.completed_at,
				b.updated_at,
				a.created_at
			),
			b.id IS NOT NULL
		FROM applications a
		INNER JOIN jobs j ON j.id = a.job_id
		LEFT JOIN bookings b
			ON b.application_id = a.id
			AND b.cleaner_id = $1
		WHERE a.cleaner_id = $1
		ORDER BY
			a.id,
			COALESCE(
				b.closed_at,
				b.cancelled_at,
				b.completed_at,
				b.updated_at,
				a.created_at
			) DESC
	`

	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var history []JobHistoryItem

	for rows.Next() {
		var item JobHistoryItem
		var booked bool

		if err := rows.Scan(
			&item.ApplicationID,
			&item.JobID,
			&item.JobTitle,
			&item.Status,
			&item.Location,
			&item.CreatedAt,
			&booked,
		); err != nil {
			return nil, err
		}

		// Applying isn't enough to see where the client lives.
		if !booked {
			item.Location = geolocation.PublicArea(item.Location)
		}

		history = append(history, item)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return history, nil
}

func (r *SQLRepository) GetDiscoverableByUserID(ctx context.Context, userID uint) (*CleanerProfile, error) {
	query := `
		SELECT
			id,
			user_id,
			bio,
			location,
			country,
			city,
			region,
			postcode_area,
			latitude,
			longitude,
			availability_status,
			travel_radius_miles,
			jobs_completed,
			jobs_cancelled,
			response_rate,
			reliability_score,
			Badge,
			years_experience,
			hourly_rate,
			services_offered,
			is_verified,
			verification_status,
			created_at,
			updated_at
		FROM cleaner_profiles
		WHERE user_id = $1
    AND EXISTS (
        SELECT 1
        FROM users profile_owner
        WHERE profile_owner.id = cleaner_profiles.user_id
          AND profile_owner.account_status = 'active'
    )
		LIMIT 1
	`

	var profiles CleanerProfile

	err := r.db.QueryRowContext(ctx, query, userID).Scan(
		&profiles.ID,
		&profiles.UserID,
		&profiles.Bio,
		&profiles.Location,
		&profiles.Country,
		&profiles.City,
		&profiles.Region,
		&profiles.PostcodeArea,
		&profiles.Latitude,
		&profiles.Longitude,
		&profiles.AvailabilityStatus,
		&profiles.TravelRadiusMiles,
		&profiles.JobsCompleted,
		&profiles.JobsCancelled,
		&profiles.ResponseRate,
		&profiles.ReliabilityScore,
		&profiles.Badge,
		&profiles.YearsExperience,
		&profiles.HourlyRate,
		&profiles.ServicesOffered,
		&profiles.IsVerified,
		&profiles.VerificationStatus,
		&profiles.CreatedAt,
		&profiles.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrProfileNotFound
	}

	if err != nil {
		return nil, err
	}

	return &profiles, nil
}
