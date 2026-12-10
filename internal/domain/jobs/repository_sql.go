package jobs

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"
)

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) Create(ctx context.Context, job *Job) error {
	query := `
	INSERT INTO jobs (
		client_id,
		company_id,
		title,
		description,
		location,
		latitude,
		longitude,
		job_type,
		listing_type,
		budget,
		status,
		created_at,
		updated_at
	)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
	RETURNING id
	`

	now := time.Now()

	if job.Status == "" {
		job.Status = "open"
	}

	job.CreatedAt = now
	job.UpdatedAt = now

	return r.db.QueryRowContext(
		ctx,
		query,
		job.ClientID,
		job.CompanyID,
		job.Title,
		job.Description,
		job.Location,
		job.Latitude,
		job.Longitude,
		job.JobType,
		job.ListingType,
		job.Budget,
		job.Status,
		job.CreatedAt,
		job.UpdatedAt,
	).Scan(&job.ID)
}

func (r *SQLRepository) GetByID(ctx context.Context, id uint) (*Job, error) {
	query := `
	SELECT
		id,
		client_id,
		company_id,
		title,
		description,
		location,
		latitude,
		longitude,
		job_type,
		listing_type,
		budget,
		status,
		created_at,
		updated_at
	FROM jobs
	WHERE id = $1
	LIMIT 1
`

	var job Job

	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&job.ID,
		&job.ClientID,
		&job.CompanyID,
		&job.Title,
		&job.Description,
		&job.Location,
		&job.Latitude,
		&job.Longitude,
		&job.JobType,
		&job.ListingType,
		&job.Budget,
		&job.Status,
		&job.CreatedAt,
		&job.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrJobNotFound
	}

	if err != nil {
		return nil, err
	}

	return &job, nil
}

func (r *SQLRepository) List(ctx context.Context, page Page) ([]Job, error) {
	query := `
		SELECT
			id,
			client_id,
			company_id,
			title,
			description,
			location,
			latitude,
			longitude,
			job_type,
			listing_type,
			budget,
			status,
			created_at,
			updated_at
		FROM jobs
		WHERE status = 'open'
		ORDER BY created_at DESC, id DESC
		LIMIT $1 OFFSET $2
	`

	rows, err := r.db.QueryContext(ctx, query, page.Limit, page.Offset)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var jobs []Job

	for rows.Next() {
		var job Job

		err := rows.Scan(
			&job.ID,
			&job.ClientID,
			&job.CompanyID,
			&job.Title,
			&job.Description,
			&job.Location,
			&job.Latitude,
			&job.Longitude,
			&job.JobType,
			&job.ListingType,
			&job.Budget,
			&job.Status,
			&job.CreatedAt,
			&job.UpdatedAt,
		)

		if err != nil {
			return nil, err
		}

		jobs = append(jobs, job)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return jobs, nil
}

func (r *SQLRepository) ListByClientID(ctx context.Context, clientID uint) ([]Job, error) {
	query := `
		SELECT
			id,
			client_id,
			company_id,
			title,
			description,
			location,
			latitude,
			longitude,
			job_type,
			listing_type,
			budget,
			status,
			created_at,
			updated_at
		FROM jobs
		WHERE client_id = $1
		ORDER BY created_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query, clientID)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var jobs []Job

	for rows.Next() {
		var job Job

		err := rows.Scan(
			&job.ID,
			&job.ClientID,
			&job.CompanyID,
			&job.Title,
			&job.Description,
			&job.Location,
			&job.Latitude,
			&job.Longitude,
			&job.JobType,
			&job.ListingType,
			&job.Budget,
			&job.Status,
			&job.CreatedAt,
			&job.UpdatedAt,
		)

		if err != nil {
			return nil, err
		}

		jobs = append(jobs, job)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return jobs, nil
}

func (r *SQLRepository) Update(ctx context.Context, job *Job) error {
	query := `
		UPDATE jobs
		SET
			title = $1,
			description = $2,
			location = $3,
			latitude = $4,
			longitude = $5,
			job_type = $6,
			listing_type = $7,
			budget = $8,
			status = $9,
			updated_at = $10
		WHERE id = $11
	`

	job.UpdatedAt = time.Now()

	result, err := r.db.ExecContext(
		ctx,
		query,
		job.Title,
		job.Description,
		job.Location,
		job.Latitude,
		job.Longitude,
		job.JobType,
		job.ListingType,
		job.Budget,
		job.Status,
		job.UpdatedAt,
		job.ID,
	)

	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrJobNotFound
	}

	return nil
}

func (r *SQLRepository) Delete(ctx context.Context, id uint) error {
	query := `
		DELETE FROM jobs
		WHERE id = $1
	`

	results, err := r.db.ExecContext(ctx, query, id)
	if err != nil {
		return err
	}

	rowsAffected, err := results.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrJobNotFound
	}

	return nil
}

func (r *SQLRepository) Search(ctx context.Context, req SearchJobRequest) ([]Job, error) {
	query := `
		SELECT
			id,
			client_id,
			company_id,
			title,
			description,
			location,
			latitude,
			longitude,
			job_type,
			listing_type,
			budget,
			status,
			created_at,
			updated_at
		FROM jobs
		WHERE status = 'open'
	`

	args := []interface{}{}
	argPosition := 1

	if req.Location != "" {
		query += " AND LOWER(location) LIKE LOWER($" + strconv.Itoa(argPosition) + ")"
		args = append(args, "%"+req.Location+"%")
		argPosition++
	}

	if req.JobType != "" {
		query += " AND LOWER(job_type) LIKE LOWER($" + strconv.Itoa(argPosition) + ")"
		args = append(args, req.JobType)
		argPosition++
	}

	if req.ListingType != "" {
		query += " AND LOWER(listing_type) = LOWER($" + strconv.Itoa(argPosition) + ")"
		args = append(args, req.ListingType)
		argPosition++
	}

	if req.MinBudget > 0 {
		query += " AND budget >= $" + strconv.Itoa(argPosition)
		args = append(args, req.MinBudget)
		argPosition++
	}

	query += " ORDER BY created_at DESC"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var jobs []Job

	for rows.Next() {
		var job Job

		err := rows.Scan(
			&job.ID,
			&job.ClientID,
			&job.CompanyID,
			&job.Title,
			&job.Description,
			&job.Location,
			&job.Latitude,
			&job.Longitude,
			&job.JobType,
			&job.ListingType,
			&job.Budget,
			&job.Status,
			&job.CreatedAt,
			&job.UpdatedAt,
		)

		if err != nil {
			return nil, err
		}

		jobs = append(jobs, job)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return jobs, nil
}

func (r *SQLRepository) ListForAdmin(ctx context.Context, filters AdminJobFilters) ([]Job, int, error) {
	bashWhere := `
		FROM jobs
		WHERE 1 = 1
	`

	args := []interface{}{}
	argsPosition := 1

	if filters.Search != "" {
		bashWhere += `
			AND (
				LOWER(title) LIKE LOWER($` + strconv.Itoa(argsPosition) + `)
				OR LOWER(description) LIKE LOWER($` + strconv.Itoa(argsPosition) + `)
				OR LOWER(location) LIKE LOWER($` + strconv.Itoa(argsPosition) + `)
			)
		`
		args = append(args, "%"+filters.Search+"%")
		argsPosition++
	}

	if filters.Status != "" {
		bashWhere += `
			AND LOWER(status) = LOWER($` + strconv.Itoa(argsPosition) + `)
		`

		args = append(args, filters.Status)
		argsPosition++
	}

	if filters.JobType != "" {
		bashWhere += `
		AND LOWER(job_type) = LOWER($` + strconv.Itoa(argsPosition) + `)
	`

		args = append(args, filters.JobType)
		argsPosition++
	}

	if filters.ListingType != "" {
		bashWhere += `
			AND LOWER(listing_type) = LOWER($` + strconv.Itoa(argsPosition) + `)
		`
		args = append(args, filters.ListingType)
		argsPosition++
	}

	if filters.ClientID > 0 {
		bashWhere += `
			AND client_id = $` + strconv.Itoa(argsPosition)
		args = append(args, filters.ClientID)
		argsPosition++
	}

	countQuery := `
		SELECT COUNT(*)
	` + bashWhere

	var total int

	if err := r.db.QueryRowContext(
		ctx,
		countQuery,
		args...,
	).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := `
		SELECT
			id,
			client_id,
			company_id,
			title,
			description,
			location,
			latitude,
			longitude,
			job_type,
			listing_type,
			budget,
			status,
			created_at,
			updated_at
	` + bashWhere + `
		ORDER BY created_at DESC, id DESC
		LIMIT $` + strconv.Itoa(argsPosition) + `
		OFFSET $` + strconv.Itoa(argsPosition+1)

	queryArgs := append(
		append([]interface{}{}, args...),
		filters.Limit,
		filters.Offset,
	)

	rows, err := r.db.QueryContext(
		ctx,
		query,
		queryArgs...,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	jobs := make([]Job, 0)

	for rows.Next() {
		var job Job

		if err := rows.Scan(
			&job.ID,
			&job.ClientID,
			&job.CompanyID,
			&job.Title,
			&job.Description,
			&job.Location,
			&job.Latitude,
			&job.Longitude,
			&job.JobType,
			&job.ListingType,
			&job.Budget,
			&job.Status,
			&job.CreatedAt,
			&job.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}

		jobs = append(jobs, job)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return jobs, total, nil
}
