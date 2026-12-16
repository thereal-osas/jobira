package jobs

import (
	"context"
	"database/sql"
	"errors"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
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
	if ctx == nil || job == nil || job.ClientID == 0 {
		return ErrInvalidInput
	}

	return r.CreateWithPostingUsage(ctx, job, false, false)
}

func (r *SQLRepository) GetByID(ctx context.Context, id uint) (*Job, error) {
	query := `
	SELECT
		id,
		client_id,
		company_id,
		property_id,
		title,
		description,
		location,
		latitude,
		longitude,
		job_type,
		listing_type, COALESCE(job_purpose, ''), requires_right_to_work, vacancy_count,
(
    SELECT COUNT(DISTINCT a.id)::integer
    FROM applications a
    WHERE a.job_id = jobs.id
    AND (
        a.status IN ('accepted', 'completed')
        OR EXISTS (
            SELECT 1
            FROM recruitment_hiring_outcomes h
            WHERE h.application_id = a.id
            AND h.status = 'confirmed'
        )
    )
),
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
		&job.PropertyID,
		&job.Title,
		&job.Description,
		&job.Location,
		&job.Latitude,
		&job.Longitude,
		&job.JobType,
		&job.ListingType,
		&job.JobPurpose, &job.RequiresRightToWork, &job.VacancyCount, &job.FilledVacancies,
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

	job.RemainingVacancies = remainingVacancyCount(job.VacancyCount, job.FilledVacancies)
	return &job, nil
}

func (r *SQLRepository) List(ctx context.Context, page Page) ([]Job, error) {
	query := `
		SELECT
			id,
			client_id,
			company_id,
			property_id,
			title,
			description,
			location,
			latitude,
			longitude,
			job_type,
			listing_type, COALESCE(job_purpose, ''), requires_right_to_work, vacancy_count,
(
    SELECT COUNT(DISTINCT a.id)::integer
    FROM applications a
    WHERE a.job_id = jobs.id
    AND (
        a.status IN ('accepted', 'completed')
        OR EXISTS (
            SELECT 1
            FROM recruitment_hiring_outcomes h
            WHERE h.application_id = a.id
            AND h.status = 'confirmed'
        )
    )
),
			budget,
			status,
			created_at,
			updated_at
		FROM jobs
		WHERE status = 'open'
AND (
    (
        jobs.company_id IS NULL
        AND EXISTS (
            SELECT 1 FROM users job_owner
            WHERE job_owner.id = jobs.client_id
              AND job_owner.account_status = 'active'
        )
    )
    OR (
        jobs.company_id IS NOT NULL
        AND EXISTS (
            SELECT 1 FROM companies job_company
            JOIN users company_owner
              ON company_owner.id = job_company.owner_id
            WHERE job_company.id = jobs.company_id
              AND company_owner.account_status = 'active'
        )
    )
)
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
			&job.PropertyID,
			&job.Title,
			&job.Description,
			&job.Location,
			&job.Latitude,
			&job.Longitude,
			&job.JobType,
			&job.ListingType,
			&job.JobPurpose, &job.RequiresRightToWork, &job.VacancyCount, &job.FilledVacancies,
			&job.Budget,
			&job.Status,
			&job.CreatedAt,
			&job.UpdatedAt,
		)

		if err != nil {
			return nil, err
		}

		job.RemainingVacancies = remainingVacancyCount(job.VacancyCount, job.FilledVacancies)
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
			property_id,
			title,
			description,
			location,
			latitude,
			longitude,
			job_type,
			listing_type, COALESCE(job_purpose, ''), requires_right_to_work, vacancy_count,
(
    SELECT COUNT(DISTINCT a.id)::integer
    FROM applications a
    WHERE a.job_id = jobs.id
    AND (
        a.status IN ('accepted', 'completed')
        OR EXISTS (
            SELECT 1
            FROM recruitment_hiring_outcomes h
            WHERE h.application_id = a.id
            AND h.status = 'confirmed'
        )
    )
),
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
			&job.PropertyID,
			&job.Title,
			&job.Description,
			&job.Location,
			&job.Latitude,
			&job.Longitude,
			&job.JobType,
			&job.ListingType,
			&job.JobPurpose, &job.RequiresRightToWork, &job.VacancyCount, &job.FilledVacancies,
			&job.Budget,
			&job.Status,
			&job.CreatedAt,
			&job.UpdatedAt,
		)

		if err != nil {
			return nil, err
		}

		job.RemainingVacancies = remainingVacancyCount(job.VacancyCount, job.FilledVacancies)
		jobs = append(jobs, job)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return jobs, nil
}

func (r *SQLRepository) Update(ctx context.Context, job *Job) error {
	if ctx == nil || job == nil || job.ID == 0 {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	actor, err := identity.FromContext(ctx)
	if err != nil || actor.UserID == 0 {
		return ErrForbidden
	}

	persisted, err := r.GetByID(ctx, job.ID)
	if err != nil {
		return err
	}

	if persisted == nil {
		return ErrJobNotFound
	}

	return r.UpdateProtectedAs(
		ctx,
		actor.UserID,
		job,
		persisted.Status,
		job.UpdatedAt,
		true,
	)
}

func (r *SQLRepository) Delete(ctx context.Context, id uint) error {
	if ctx == nil || id == 0 {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	actor, err := identity.FromContext(ctx)
	if err != nil || actor.UserID == 0 {
		return ErrForbidden
	}

	return r.DeleteAs(ctx, actor.UserID, id)
}

func (r *SQLRepository) Search(ctx context.Context, req SearchJobRequest) ([]Job, error) {
	query := `
		SELECT
			id,
			client_id,
			company_id,
			property_id,
			title,
			description,
			location,
			latitude,
			longitude,
			job_type,
			listing_type, COALESCE(job_purpose, ''), requires_right_to_work, vacancy_count,
(
    SELECT COUNT(DISTINCT a.id)::integer
    FROM applications a
    WHERE a.job_id = jobs.id
    AND (
        a.status IN ('accepted', 'completed')
        OR EXISTS (
            SELECT 1
            FROM recruitment_hiring_outcomes h
            WHERE h.application_id = a.id
            AND h.status = 'confirmed'
        )
    )
),
			budget,
			status,
			created_at,
			updated_at
		FROM jobs
		WHERE status = 'open'
                AND (
                    (
                        jobs.company_id IS NULL
                        AND EXISTS (
                            SELECT 1
                            FROM users job_owner
                            WHERE job_owner.id = jobs.client_id
                              AND job_owner.account_status = 'active'
                        )
                    )
                    OR (
                        jobs.company_id IS NOT NULL
                        AND EXISTS (
                            SELECT 1
                            FROM companies job_company
                            JOIN users company_owner
                              ON company_owner.id = job_company.owner_id
                            WHERE job_company.id = jobs.company_id
                              AND company_owner.account_status = 'active'
                        )
                    )
                )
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
			&job.PropertyID,
			&job.Title,
			&job.Description,
			&job.Location,
			&job.Latitude,
			&job.Longitude,
			&job.JobType,
			&job.ListingType,
			&job.JobPurpose, &job.RequiresRightToWork, &job.VacancyCount, &job.FilledVacancies,
			&job.Budget,
			&job.Status,
			&job.CreatedAt,
			&job.UpdatedAt,
		)

		if err != nil {
			return nil, err
		}

		job.RemainingVacancies = remainingVacancyCount(job.VacancyCount, job.FilledVacancies)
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
			property_id,
			title,
			description,
			location,
			latitude,
			longitude,
			job_type,
			listing_type, COALESCE(job_purpose, ''), requires_right_to_work, vacancy_count,
(
    SELECT COUNT(DISTINCT a.id)::integer
    FROM applications a
    WHERE a.job_id = jobs.id
    AND (
        a.status IN ('accepted', 'completed')
        OR EXISTS (
            SELECT 1
            FROM recruitment_hiring_outcomes h
            WHERE h.application_id = a.id
            AND h.status = 'confirmed'
        )
    )
),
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
			&job.PropertyID,
			&job.Title,
			&job.Description,
			&job.Location,
			&job.Latitude,
			&job.Longitude,
			&job.JobType,
			&job.ListingType,
			&job.JobPurpose, &job.RequiresRightToWork, &job.VacancyCount, &job.FilledVacancies,
			&job.Budget,
			&job.Status,
			&job.CreatedAt,
			&job.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}

		job.RemainingVacancies = remainingVacancyCount(job.VacancyCount, job.FilledVacancies)
		jobs = append(jobs, job)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return jobs, total, nil
}

func (r *SQLRepository) SetRepostedFrom(ctx context.Context, jobID uint, originalJobID uint) error {
	if jobID == 0 || originalJobID == 0 {
		return ErrInvalidInput
	}

	result, err := r.db.ExecContext(
		ctx,
		`
		UPDATE jobs
		SET reposted_from_job_id = $1,
			updated_at = NOW()
		WHERE id = $2
		`,
		originalJobID,
		jobID,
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

func (r *SQLRepository) CreateWithPostingUsage(ctx context.Context, job *Job, countDaily bool, countUsage bool) error {
	if ctx == nil || job == nil || job.ClientID == 0 {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := authorizeTransactionalJobPurpose(
		ctx, tx, job, job.JobPurpose,
	); err != nil {
		return err
	}

	allowanceUserID := job.ClientID
	consumeFree := false

	if countDaily || countUsage {
		var allowed bool

		allowanceUserID, allowed, consumeFree, err =
			transactionalPostingAllowance(ctx, tx, job)

		if err != nil {
			return err
		}

		if allowed {
			job.Status = StatusOpen
			countDaily = true
			countUsage = true
		} else {
			job.Status = StatusPendingPayment
			countDaily = false
			countUsage = false
		}
	}

	query := `
		INSERT INTO jobs (
			client_id, company_id, property_id, title, description,
			location, latitude, longitude, job_type,
			listing_type, budget, status, created_at,
			updated_at, reposted_from_job_id,
			idempotency_key, idempotency_request_hash, job_purpose, vacancy_count, requires_right_to_work
		)
		VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8,
			$9, $10, $11, $12, $13, $14, $15, $16, $17, NULLIF($18, ''), $19, $20
		)
		RETURNING id
	`

	now := time.Now().UTC()
	if job.Status == "" {
		job.Status = StatusOpen
	}
	job.CreatedAt = now
	job.UpdatedAt = now

	err = tx.QueryRowContext(
		ctx, query,
		job.ClientID, job.CompanyID, job.PropertyID, job.Title,
		job.Description, job.Location, job.Latitude,
		job.Longitude, job.JobType, job.ListingType,
		job.Budget, job.Status, job.CreatedAt,
		job.UpdatedAt, job.RepostedFromJobID,
		job.IdempotencyKey, job.IdempotencyRequestHash, job.JobPurpose, normalizedVacancyCount(job.VacancyCount), job.RequiresRightToWork,
	).Scan(&job.ID)
	if err != nil {
		return err
	}

	if countUsage {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO user_usage (
				user_id, application_count, job_post_count,
				free_application_limit, free_job_post_limit,
				monetisation_enabled, trial_started_at,
				created_at, updated_at
			)
			VALUES ($1, 0, 0, 5, 2, false, $2, $2, $2)
			ON CONFLICT (user_id) DO NOTHING
		`, allowanceUserID, now)
		if err != nil {
			return err
		}

		_, err = tx.ExecContext(ctx, `
			UPDATE user_usage
			SET job_post_count = job_post_count + 1,
    free_job_posts_used = free_job_posts_used +
        CASE WHEN $3::boolean THEN 1 ELSE 0 END,
    updated_at = $2
WHERE user_id = $1
		`, allowanceUserID, now, consumeFree)
		if err != nil {
			return err
		}
	}

	if countDaily {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO user_daily_access (
				user_id, access_date, applications_today,
				jobs_posted_today, created_at, updated_at
			)
				VALUES ($1, CURRENT_DATE, 0, 0, $2, $2)
				ON CONFLICT (user_id, access_date) DO NOTHING
		`, allowanceUserID, now)
		if err != nil {
			return err
		}

		_, err = tx.ExecContext(ctx, `
			UPDATE user_daily_access
			SET jobs_posted_today = jobs_posted_today + 1,
				updated_at = $2
			WHERE user_id = $1
				AND access_date = CURRENT_DATE
		`, allowanceUserID, now)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (r *SQLRepository) GetByIdempotencyKey(ctx context.Context, clientID uint, key string) (*Job, error) {
	query := `
		SELECT
			id, client_id, company_id, property_id, title, description,
			location, latitude, longitude, job_type,
			listing_type, COALESCE(job_purpose, ''), requires_right_to_work, vacancy_count,
(
    SELECT COUNT(DISTINCT a.id)::integer
    FROM applications a
    WHERE a.job_id = jobs.id
    AND (
        a.status IN ('accepted', 'completed')
        OR EXISTS (
            SELECT 1
            FROM recruitment_hiring_outcomes h
            WHERE h.application_id = a.id
            AND h.status = 'confirmed'
        )
    )
), budget, status, created_at,
			updated_at, reposted_from_job_id, idempotency_request_hash
		FROM jobs
		WHERE client_id = $1
			AND idempotency_key = $2
		LIMIT 1
	`

	var job Job

	err := r.db.QueryRowContext(
		ctx, query, clientID, key,
	).Scan(
		&job.ID,
		&job.ClientID,
		&job.CompanyID,
		&job.PropertyID,
		&job.Title,
		&job.Description,
		&job.Location,
		&job.Latitude,
		&job.Longitude,
		&job.JobType,
		&job.ListingType,
		&job.JobPurpose, &job.RequiresRightToWork, &job.VacancyCount, &job.FilledVacancies,
		&job.Budget,
		&job.Status,
		&job.CreatedAt,
		&job.UpdatedAt,
		&job.RepostedFromJobID,
		&job.IdempotencyRequestHash,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrJobNotFound
	}
	if err != nil {
		return nil, err
	}
	job.IdempotencyKey = &key
	job.RemainingVacancies = remainingVacancyCount(job.VacancyCount, job.FilledVacancies)
	return &job, nil
}

func (r *SQLRepository) GetPublicByID(ctx context.Context, id uint) (*Job, error) {
	query := `
	SELECT
		id,
		client_id,
		company_id,
		property_id,
		title,
		description,
		location,
		latitude,
		longitude,
		job_type,
		listing_type, COALESCE(job_purpose, ''), requires_right_to_work, vacancy_count,
(
    SELECT COUNT(DISTINCT a.id)::integer
    FROM applications a
    WHERE a.job_id = jobs.id
    AND (
        a.status IN ('accepted', 'completed')
        OR EXISTS (
            SELECT 1
            FROM recruitment_hiring_outcomes h
            WHERE h.application_id = a.id
            AND h.status = 'confirmed'
        )
    )
),
		budget,
		status,
		created_at,
		updated_at
	FROM jobs
	WHERE id = $1
AND (
    (
        jobs.company_id IS NULL
        AND EXISTS (
            SELECT 1 FROM users job_owner
            WHERE job_owner.id = jobs.client_id
              AND job_owner.account_status = 'active'
        )
    )
    OR (
        jobs.company_id IS NOT NULL
        AND EXISTS (
            SELECT 1 FROM companies job_company
            JOIN users company_owner
              ON company_owner.id = job_company.owner_id
            WHERE job_company.id = jobs.company_id
              AND company_owner.account_status = 'active'
        )
    )
)
	LIMIT 1
`

	var job Job

	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&job.ID,
		&job.ClientID,
		&job.CompanyID,
		&job.PropertyID,
		&job.Title,
		&job.Description,
		&job.Location,
		&job.Latitude,
		&job.Longitude,
		&job.JobType,
		&job.ListingType,
		&job.JobPurpose, &job.RequiresRightToWork, &job.VacancyCount, &job.FilledVacancies,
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

	job.RemainingVacancies = remainingVacancyCount(job.VacancyCount, job.FilledVacancies)
	return &job, nil
}
