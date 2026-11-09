package recruitment

import (
	"context"
	"database/sql"
	"errors"
)

var ErrOutcomeNotFound = errors.New("recruitment outcome not found")

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) Create(ctx context.Context, outcome *HiringOutcome) error {
	if outcome == nil {
		return ErrInvalidOutcome
	}

	if err := outcome.Validate(); err != nil {
		return err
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
			confirmed_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, created_at, updated_at	
	`

	return r.db.QueryRowContext(
		ctx,
		query,
		outcome.ApplicationID,
		outcome.JobID,
		outcome.HiringCompanyID,
		outcome.CandidateID,
		outcome.EmploymentType,
		outcome.Status,
		outcome.ConfirmedBy,
		outcome.ConfirmedAt,
	).Scan(
		&outcome.ID,
		&outcome.CreatedAt,
		&outcome.UpdatedAt,
	)
}

func (r *SQLRepository) GetByID(ctx context.Context, id uint) (*HiringOutcome, error) {
	if id == 0 {
		return nil, ErrInvalidOutcome
	}

	const query = `
		SELECT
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
		FROM recruitment_hiring_outcomes
		WHERE id = $1	
	`

	var outcome HiringOutcome

	err := r.db.QueryRowContext(
		ctx,
		query,
		id,
	).Scan(
		&outcome.ID,
		&outcome.ApplicationID,
		&outcome.JobID,
		&outcome.HiringCompanyID,
		&outcome.CandidateID,
		&outcome.EmploymentType,
		&outcome.Status,
		&outcome.ConfirmedBy,
		&outcome.ConfirmedAt,
		&outcome.CreatedAt,
		&outcome.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrOutcomeNotFound
	}

	if err != nil {
		return nil, err
	}

	return &outcome, nil
}

func (r *SQLRepository) CountConfirmedHires(
	ctx context.Context,
	companyID uint,
) (int, error) {
	if companyID == 0 {
		return 0, ErrInvalidOutcome
	}

	const query = `
		SELECT COUNT(*)
		FROM recruitment_hiring_outcomes
		WHERE hiring_company_id = $1
		  AND status = 'confirmed'
	`

	var count int

	err := r.db.QueryRowContext(
		ctx,
		query,
		companyID,
	).Scan(&count)

	return count, err
}

func (r *SQLRepository) CountConfirmedHiresForCandidate(
	ctx context.Context,
	companyID uint,
	candidateID uint,
) (int, error) {
	if companyID == 0 || candidateID == 0 {
		return 0, ErrInvalidOutcome
	}

	const query = `
		SELECT COUNT(DISTINCT job_id)
		FROM recruitment_hiring_outcomes
		WHERE hiring_company_id = $1
		  AND candidate_id = $2
		  AND status = 'confirmed'
	`

	var count int

	err := r.db.QueryRowContext(
		ctx,
		query,
		companyID,
		candidateID,
	).Scan(&count)

	return count, err
}
