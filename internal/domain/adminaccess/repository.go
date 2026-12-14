package adminaccess

import (
	"context"
	"database/sql"
	"errors"
)

var ErrAccessDenied = errors.New("administrator access denied")

type Reader interface {
	Load(context.Context, uint) (Access, error)
}

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) Load(
	ctx context.Context,
	userID uint,
) (Access, error) {
	result := Access{
		Permissions: make(map[Permission]bool),
	}

	if r == nil || r.db == nil || userID == 0 {
		return Access{}, ErrAccessDenied
	}

	rows, err := r.db.QueryContext(ctx, `
        SELECT
            ra.user_id IS NOT NULL,
            COALESCE(ra.enabled, true),
            rp.permission
        FROM users u
        LEFT JOIN restricted_administrators ra
            ON ra.user_id = u.id
        LEFT JOIN restricted_administrator_permissions rp
            ON rp.user_id = ra.user_id
        WHERE u.id = $1
          AND u.role = 'admin'
          AND u.account_status = 'active'
    `, userID)

	if err != nil {
		return Access{}, err
	}

	defer rows.Close()

	found := false

	for rows.Next() {
		var restricted bool
		var enabled bool
		var permission sql.NullString

		if err := rows.Scan(
			&restricted,
			&enabled,
			&permission,
		); err != nil {
			return Access{}, err
		}

		if found && (result.Restricted != restricted ||
			result.Enabled != enabled) {
			return Access{}, ErrAccessDenied
		}

		found = true
		result.Restricted = restricted
		result.Enabled = enabled

		if permission.Valid {
			p := Permission(permission.String)

			if !IsAssignable(p) {
				return Access{}, ErrAccessDenied
			}

			result.Permissions[p] = true
		}
	}

	if err := rows.Err(); err != nil {
		return Access{}, err
	}

	if !found {
		return Access{}, ErrAccessDenied
	}

	return result, nil
}
