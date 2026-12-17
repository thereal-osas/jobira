package users

import (
	"context"
	"database/sql"
	"errors"
	"github.com/rodrigueghenda/jobira/internal/adminaudit"
	"strconv"
	"strings"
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
			COALESCE(account_family, ''),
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
		&user.AccountFamily,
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
	if userID == 0 || adminID == 0 {
		return ErrInvalidInput
	}

	if userID == adminID {
		return ErrCannotSuspendSelf
	}

	reason = strings.TrimSpace(reason)
	if reason == "" {
		return ErrSuspensionReasonRequired
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var previousStatus string

	err = tx.QueryRowContext(
		ctx,
		`SELECT account_status
         FROM users
         WHERE id = $1
         FOR UPDATE`,
		userID,
	).Scan(&previousStatus)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrUserNotFound
	}
	if err != nil {
		return err
	}

	if previousStatus == "closing" || previousStatus == "closed" {
		return ErrProtectedAccountClosure
	}
	if previousStatus == "suspended" {
		return ErrUserAlreadySuspended
	}

	result, err := tx.ExecContext(
		ctx,
		`UPDATE users
         SET account_status = 'suspended',
             suspension_reason = $1,
             suspended_by = $2,
             suspended_at = $3,
             updated_at = $3
         WHERE id = $4`,
		reason,
		adminID,
		time.Now(),
		userID,
	)
	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrUserNotFound
	}

	err = adminaudit.Record(ctx, tx, adminaudit.Entry{
		AdminUserID: adminID,
		Action:      "user.suspend",
		TargetType:  "user",
		TargetID:    userID,
		Reason:      reason,
		PreviousState: map[string]string{
			"account_status": previousStatus,
		},
		NewState: map[string]string{
			"account_status": "suspended",
		},
	})
	if err != nil {
		return err
	}

	return tx.Commit()
}

func (r *SQLRepository) Reactivate(ctx context.Context, userID uint, adminID uint) error {
	if userID == 0 || adminID == 0 {
		return ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var previousStatus string

	err = tx.QueryRowContext(
		ctx,
		`SELECT account_status
         FROM users
         WHERE id = $1
         FOR UPDATE`,
		userID,
	).Scan(&previousStatus)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrUserNotFound
	}
	if err != nil {
		return err
	}

	if previousStatus == "closing" || previousStatus == "closed" {
		return ErrProtectedAccountClosure
	}
	if previousStatus == "active" {
		return ErrUserAlreadyActive
	}

	result, err := tx.ExecContext(
		ctx,
		`UPDATE users
         SET account_status = 'active',
             updated_at = $1
         WHERE id = $2`,
		time.Now(),
		userID,
	)
	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrUserNotFound
	}

	err = adminaudit.Record(ctx, tx, adminaudit.Entry{
		AdminUserID: adminID,
		Action:      "user.reactivate",
		TargetType:  "user",
		TargetID:    userID,
		PreviousState: map[string]string{
			"account_status": previousStatus,
		},
		NewState: map[string]string{
			"account_status": "active",
		},
	})
	if err != nil {
		return err
	}

	return tx.Commit()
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
