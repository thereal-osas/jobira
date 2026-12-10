package users

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"
)

var ErrUserNotFound = errors.New("user not found")

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{
		db: db,
	}
}

func (r *SQLRepository) GetByID(ctx context.Context, id uint) (*User, error) {
	query := `
		SELECT
			id,
			full_name,
			email,
			role,
			account_status,
			COALESCE(suspension_reason, ''),
			suspended_by,
			COALESCE(suspended_at::text, ''),
			public_code,
			created_at,
			updated_at
		FROM users
		WHERE id =$1
		LIMIT 1
	`
	var user User
	var dbID int64
	var suspendedBy sql.NullInt64

	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&dbID,
		&user.FullName,
		&user.Email,
		&user.Role,
		&user.AccountStatus,
		&user.SuspensionReason,
		&suspendedBy,
		&user.SuspendedAt,
		&user.PublicCode,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrUserNotFound
		}

		return nil, err
	}

	user.ID = uint(dbID)

	if suspendedBy.Valid {
		value := uint(suspendedBy.Int64)
		user.SuspendedBy = &value
	}

	return &user, nil
}

func (r *SQLRepository) Suspend(ctx context.Context, userID uint, adminID uint, reason string) error {
	query := `
		UPDATE users
		SET
			account_status = 'suspended',
			suspension_reason = $1,
			suspended_by = $2,
			suspended_at = $3,
			updated_at = $3
		WHERE id = $4
	`

	now := time.Now()

	result, err := r.db.ExecContext(
		ctx,
		query,
		reason,
		adminID,
		now,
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
		return ErrUserNotFound
	}

	return nil
}

func (r *SQLRepository) Reactivate(ctx context.Context, userID uint) error {
	query := `
		UPDATE users
		SET
			account_status = 'active',
			updated_at = $1
		WHERE id = $2
	`

	result, err := r.db.ExecContext(
		ctx,
		query,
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
		return ErrUserNotFound
	}

	return nil
}

func (r *SQLRepository) ListForAdmin(ctx context.Context, filters AdminUserFilters) ([]User, int, error) {
	bashWhere := `
		FROM users
		WHERE 1 = 1
	`

	args := []interface{}{}
	argsPosition := 1

	if filters.Search != "" {
		bashWhere += `
			AND (
				LOWER(full_name) LIKE LOWER($` + strconv.Itoa(argsPosition) + `)
				OR LOWER(email) LIKE LOWER($` + strconv.Itoa(argsPosition) + `)
				OR LOWER(public_code) LIKE LOWER($` + strconv.Itoa(argsPosition) + `)
			)
		`
		args = append(args, "%"+filters.Search+"%")
		argsPosition++
	}

	if filters.Role != "" {
		bashWhere += `
			AND LOWER(role) = LOWER($` + strconv.Itoa(argsPosition) + `)
		`

		args = append(args, filters.Role)
		argsPosition++
	}

	if filters.AccountStatus != "" {
		bashWhere += `
		AND LOWER(account_status) = LOWER($` + strconv.Itoa(argsPosition) + `)
	`

		args = append(args, filters.AccountStatus)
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
			full_name,
			email,
			role,
			account_status,
			COALESCE(suspension_reason, ''),
			suspended_by,
			COALESCE(suspended_at::text, ''),
			public_code,
			created_at,
			updated_at
	` + bashWhere + `
		ORDER BY created_at DESC,  id DESC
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

	users := make([]User, 0)

	for rows.Next() {
		var user User
		var dbID int64
		var suspendedBy sql.NullInt64

		if err := rows.Scan(
			&dbID,
			&user.FullName,
			&user.Email,
			&user.Role,
			&user.AccountStatus,
			&user.SuspensionReason,
			&suspendedBy,
			&user.SuspendedAt,
			&user.PublicCode,
			&user.CreatedAt,
			&user.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}

		user.ID = uint(dbID)

		if suspendedBy.Valid {
			value := uint(suspendedBy.Int64)
			user.SuspendedBy = &value
		}

		users = append(users, user)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return users, total, nil
}
