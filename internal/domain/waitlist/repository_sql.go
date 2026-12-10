package waitlist

import (
	"context"
	"database/sql"
	"errors"
)

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

const signupColumns = `
	s.id,
	s.email,
	s.full_name,
	s.role,
	s.service,
	s.postcode,
	s.referral_code,
	s.referred_by_id,
	s.source,
	s.marketing_consent,
	(
		SELECT COUNT(*)
		FROM waitlist_signups referred
		WHERE referred.referred_by_id = s.id
	) AS referral_count,
	EXISTS (
		SELECT 1
		FROM users u
		WHERE LOWER(u.email) = LOWER(s.email)
	) AS registered,
	s.created_at
`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanSignup(row rowScanner, extra ...any) (*Signup, error) {
	var (
		signup       Signup
		referredByID sql.NullInt64
	)

	dest := []any{
		&signup.ID,
		&signup.Email,
		&signup.FullName,
		&signup.Role,
		&signup.Service,
		&signup.Postcode,
		&signup.ReferralCode,
		&referredByID,
		&signup.Source,
		&signup.MarketingConsent,
		&signup.ReferralCount,
		&signup.Registered,
		&signup.CreatedAt,
	}

	if err := row.Scan(append(dest, extra...)...); err != nil {
		return nil, err
	}

	if referredByID.Valid {
		id := uint(referredByID.Int64)
		signup.ReferredByID = &id
	}

	return &signup, nil
}

func (r *SQLRepository) Create(ctx context.Context, signup *Signup) error {
	query := `
		INSERT INTO waitlist_signups (
			email,
			full_name,
			role,
			service,
			postcode,
			referral_code,
			referred_by_id,
			source,
			marketing_consent
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT ((LOWER(email))) DO NOTHING
		RETURNING id, created_at
	`

	err := r.db.QueryRowContext(
		ctx,
		query,
		signup.Email,
		signup.FullName,
		signup.Role,
		signup.Service,
		signup.Postcode,
		signup.ReferralCode,
		signup.ReferredByID,
		signup.Source,
		signup.MarketingConsent,
	).Scan(&signup.ID, &signup.CreatedAt)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrAlreadyJoined
	}

	return err
}

func (r *SQLRepository) getOne(ctx context.Context, where string, arg any) (*Signup, error) {
	query := `SELECT ` + signupColumns + ` FROM waitlist_signups s WHERE ` + where

	signup, err := scanSignup(r.db.QueryRowContext(ctx, query, arg))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}

	return signup, err
}

func (r *SQLRepository) GetByEmail(ctx context.Context, email string) (*Signup, error) {
	return r.getOne(ctx, `LOWER(s.email) = LOWER($1)`, email)
}

func (r *SQLRepository) GetByReferralCode(ctx context.Context, code string) (*Signup, error) {
	return r.getOne(ctx, `s.referral_code = $1`, code)
}

func (r *SQLRepository) GetStatus(ctx context.Context, signupID uint) (*Status, error) {
	query := `
		WITH counts AS (
			SELECT
				s.id,
				s.role,
				s.service,
				s.referral_code,
				s.created_at,
				(
					SELECT COUNT(*)
					FROM waitlist_signups referred
					WHERE referred.referred_by_id = s.id
				) AS referral_count
			FROM waitlist_signups s
		),
		ranked AS (
			SELECT
				id,
				role,
				service,
				referral_code,
				referral_count,
				ROW_NUMBER() OVER (
					ORDER BY referral_count DESC, created_at ASC, id ASC
				) AS position,
				COUNT(*) OVER () AS total
			FROM counts
		)
		SELECT referral_code, role, service, position, total, referral_count
		FROM ranked
		WHERE id = $1
	`

	var status Status

	err := r.db.QueryRowContext(ctx, query, signupID).Scan(
		&status.ReferralCode,
		&status.Role,
		&status.Service,
		&status.Position,
		&status.Total,
		&status.ReferralCount,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}

	if err != nil {
		return nil, err
	}

	return &status, nil
}

func (r *SQLRepository) List(ctx context.Context, filters ListFilters) ([]Signup, int, error) {
	query := `
		SELECT ` + signupColumns + `, COUNT(*) OVER () AS total
		FROM waitlist_signups s
		WHERE ($1 = '' OR s.role = $1)
		AND ($5 = '' OR s.service = $5)
		AND (
			$2 = ''
			OR s.email ILIKE '%' || $2 || '%'
			OR s.full_name ILIKE '%' || $2 || '%'
			OR s.postcode ILIKE $2 || '%'
			OR s.source ILIKE '%' || $2 || '%'
			OR s.service ILIKE '%' || $2 || '%'
		)
		ORDER BY s.created_at DESC, s.id DESC
		LIMIT $3 OFFSET $4
	`

	rows, err := r.db.QueryContext(
		ctx,
		query,
		filters.Role,
		filters.Search,
		filters.Limit,
		filters.Offset,
		filters.Service,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	signups := []Signup{}
	total := 0

	for rows.Next() {
		signup, err := scanSignup(rows, &total)
		if err != nil {
			return nil, 0, err
		}

		signups = append(signups, *signup)
	}

	return signups, total, rows.Err()
}

func (r *SQLRepository) ListAll(ctx context.Context) ([]Signup, error) {
	query := `
		SELECT ` + signupColumns + `
		FROM waitlist_signups s
		ORDER BY s.created_at ASC, s.id ASC
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	signups := []Signup{}

	for rows.Next() {
		signup, err := scanSignup(rows)
		if err != nil {
			return nil, err
		}

		signups = append(signups, *signup)
	}

	return signups, rows.Err()
}

func (r *SQLRepository) GetStats(ctx context.Context) (*Stats, error) {
	query := `
		SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE s.role = 'client'),
			COUNT(*) FILTER (WHERE s.role = 'cleaner'),
			COUNT(*) FILTER (WHERE s.role = 'company'),
			COUNT(*) FILTER (
				WHERE EXISTS (
					SELECT 1
					FROM users u
					WHERE LOWER(u.email) = LOWER(s.email)
				)
			),
			COUNT(*) FILTER (WHERE s.marketing_consent),
			COUNT(*) FILTER (WHERE s.referred_by_id IS NOT NULL),
			COUNT(*) FILTER (WHERE s.created_at >= NOW() - INTERVAL '7 days')
		FROM waitlist_signups s
	`

	var stats Stats

	if err := r.db.QueryRowContext(ctx, query).Scan(
		&stats.Total,
		&stats.Clients,
		&stats.Cleaners,
		&stats.Companies,
		&stats.Registered,
		&stats.MarketingConsent,
		&stats.Referred,
		&stats.JoinedLast7Days,
	); err != nil {
		return nil, err
	}

	// The outward code (e.g. "M1" from "M1 1AE") is the postcode area.
	areaQuery := `
		SELECT SPLIT_PART(postcode, ' ', 1) AS area, COUNT(*)
		FROM waitlist_signups
		WHERE postcode <> ''
		GROUP BY area
		ORDER BY COUNT(*) DESC, area ASC
		LIMIT 10
	`

	rows, err := r.db.QueryContext(ctx, areaQuery)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	stats.TopAreas = []AreaCount{}

	for rows.Next() {
		var area AreaCount
		if err := rows.Scan(&area.Postcode, &area.Count); err != nil {
			return nil, err
		}

		stats.TopAreas = append(stats.TopAreas, area)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	serviceQuery := `
		SELECT service, COUNT(*)
		FROM waitlist_signups
		WHERE service <> ''
		GROUP BY service
		ORDER BY COUNT(*) DESC, service ASC
		LIMIT 10
	`

	serviceRows, err := r.db.QueryContext(ctx, serviceQuery)
	if err != nil {
		return nil, err
	}
	defer serviceRows.Close()

	stats.TopServices = []ServiceCount{}

	for serviceRows.Next() {
		var service ServiceCount
		if err := serviceRows.Scan(&service.Service, &service.Count); err != nil {
			return nil, err
		}

		stats.TopServices = append(stats.TopServices, service)
	}

	return &stats, serviceRows.Err()
}
