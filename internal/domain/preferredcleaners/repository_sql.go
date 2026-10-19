package preferredcleaners

import (
	"context"
	"database/sql"
)

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) Create(ctx context.Context, preferred *PreferredCleaners) error {
	query := `
		INSERT INTO preferred_cleaners (
			client_id,
			cleaner_id
		)
			VALUES ($1, $2)
			RETURNING id, created_at
	`

	return r.db.QueryRowContext(
		ctx,
		query,
		preferred.ClientID,
		preferred.CleanerID,
	).Scan(
		&preferred.ID,
		&preferred.CreatedAt,
	)
}

func (r *SQLRepository) Exists(ctx context.Context, clientID uint, cleanerID uint) (bool, error) {
	query := `
		SELECT EXISTS (
			SELECT 1
			FROM preferred_cleaners
			WHERE client_id = $1
			AND cleaner_id = $2
		)
	`

	var exists bool

	err := r.db.QueryRowContext(
		ctx,
		query,
		clientID,
		cleanerID,
	).Scan(&exists)

	return exists, err
}

func (r *SQLRepository) Delete(ctx context.Context, clientID uint, cleanerID uint) error {
	query := `
		DELETE FROM preferred_cleaners
		WHERE client_id = $1
		AND cleaner_id = $2
	`

	result, err := r.db.ExecContext(
		ctx,
		query,
		clientID,
		cleanerID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrPreferredCleanerNotFound
	}

	return err
}

func (r *SQLRepository) ListByClientID(ctx context.Context, clientID uint) ([]PreferredCleanerSummary, error) {
	query := `
		SELECT
			pc.id,
			pc.cleaner_id,
			u.full_name,
			COALESCE(cp.city, ''),
			COALESCE(cp.region, ''),
			COALESCE(cp.availability_status, ''),
			COALESCE(cp.years_experience, 0),
			COALESCE(cp.services_offered, ''),
			COALESCE(cp.jobs_completed, 0),
			COALESCE(cp.reliability_score, 0),
			COALESCE(cp.badge, ''),
			COALESCE(cp.is_verified, false),
			pc.created_at
		FROM preferred_cleaners pc
		INNER JOIN users u
			ON u.id = pc.cleaner_id
		LEFT JOIN cleaner_profiles cp
			ON cp.user_id = pc.cleaner_id
		WHERE pc.client_id = $1
		ORDER BY pc.created_at DESC
	`

	rows, err := r.db.QueryContext(
		ctx,
		query,
		clientID,
	)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var cleaners []PreferredCleanerSummary

	for rows.Next() {
		var cleaner PreferredCleanerSummary

		err := rows.Scan(
			&cleaner.ID,
			&cleaner.CleanerID,
			&cleaner.FullName,
			&cleaner.City,
			&cleaner.Region,
			&cleaner.AvailabilityStatus,
			&cleaner.YearsExperience,
			&cleaner.ServicesOffered,
			&cleaner.JobsCompleted,
			&cleaner.ReliabilityScore,
			&cleaner.Badge,
			&cleaner.IsVerified,
			&cleaner.PreferredSince,
		)

		if err != nil {
			return nil, err
		}

		cleaners = append(cleaners, cleaner)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return cleaners, nil

}
