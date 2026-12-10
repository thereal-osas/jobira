package auth

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) CreateUser(ctx context.Context, user *User) error {
	return r.createUser(ctx, user, false)
}

func (r *SQLRepository) createUser(ctx context.Context, user *User, retried bool) error {
	query := `
		INSERT INTO users (full_name, email, password_hash, role, created_at, updated_at, account_family)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''))
		RETURNING id, public_code
		`

	now := time.Now()

	user.CreatedAt = now
	user.UpdatedAt = now
	err := r.db.QueryRowContext(
		ctx,
		query,
		user.FullName,
		user.Email,
		user.PasswordHash,
		user.Role,
		user.CreatedAt,
		user.UpdatedAt,
		user.AccountFamily,
	).Scan(&user.ID, &user.PublicCode)
	if err != nil {
		// The public code is random; a clash is very unlikely, so one retry is plenty.
		if strings.Contains(err.Error(), "users_public_code_key") {
			if !retried {
				return r.createUser(ctx, user, true)
			}

			return err
		}

		if strings.Contains(strings.ToLower(err.Error()), "duplicate key") {
			return ErrEmailAlreadyInUse
		}
		return err
	}

	return nil
}

func (r *SQLRepository) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	query := `
		SELECT
			id,
			full_name,
			email,
			password_hash,
			role,
			account_status,
			public_code,
COALESCE(account_family, '') AS account_family,
			created_at,
			updated_at
		FROM users
		WHERE email = $1
		LIMIT 1
	`

	var user User

	err := r.db.QueryRowContext(
		ctx,
		query,
		email,
	).Scan(
		&user.ID,
		&user.FullName,
		&user.Email,
		&user.PasswordHash,
		&user.Role,
		&user.AccountStatus,
		&user.PublicCode,
		&user.AccountFamily,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrInvalidCredentials
		}

		return nil, err
	}

	return &user, nil
}
