package adminaccess

import (
	"context"
	"database/sql"
	"errors"
	"net/mail"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"github.com/rodrigueghenda/jobira/internal/adminaudit"
)

var ErrInvalidManagementInput = errors.New(
	"invalid administrator management input",
)

type CreateRequest struct {
	FullName    string       `json:"full_name"`
	Email       string       `json:"email"`
	Password    string       `json:"password"`
	Permissions []Permission `json:"permissions"`
}

type UpdateRequest struct {
	Enabled     bool         `json:"enabled"`
	Permissions []Permission `json:"permissions"`
	Reason      string       `json:"reason"`
}

func validatePermissions(permissions []Permission) error {
	if len(permissions) > 12 {
		return ErrInvalidManagementInput
	}

	seen := make(map[Permission]bool)

	for _, permission := range permissions {
		if !IsAssignable(permission) || seen[permission] {
			return ErrInvalidManagementInput
		}

		seen[permission] = true
	}

	return nil
}

func lockSuperAdministrator(
	ctx context.Context,
	tx *sql.Tx,
	actorID uint,
) error {
	if actorID == 0 {
		return ErrAccessDenied
	}

	var id uint

	err := tx.QueryRowContext(ctx, `
        SELECT u.id
        FROM users u
        WHERE u.id = $1
          AND u.role = 'admin'
          AND u.account_status = 'active'
          AND NOT EXISTS (
              SELECT 1
              FROM restricted_administrators ra
              WHERE ra.user_id = u.id
          )
        FOR UPDATE OF u
    `, actorID).Scan(&id)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrAccessDenied
	}

	return err
}

func replacePermissions(
	ctx context.Context,
	tx *sql.Tx,
	userID uint,
	permissions []Permission,
) error {
	_, err := tx.ExecContext(ctx, `
        DELETE FROM restricted_administrator_permissions
        WHERE user_id = $1
    `, userID)

	if err != nil {
		return err
	}

	for _, permission := range permissions {
		_, err := tx.ExecContext(ctx, `
            INSERT INTO restricted_administrator_permissions
                (user_id, permission)
            VALUES ($1, $2)
        `, userID, string(permission))

		if err != nil {
			return err
		}
	}

	return nil
}

func permissionState(
	enabled bool,
	permissions []Permission,
) map[string]string {
	state := map[string]string{
		"enabled": strconv.FormatBool(enabled),
	}

	for _, permission := range permissions {
		state[string(permission)] = "true"
	}

	return state
}

func (r *SQLRepository) CreateRestricted(
	ctx context.Context,
	actorID uint,
	req CreateRequest,
) (uint, error) {
	if r == nil || r.db == nil || actorID == 0 {
		return 0, ErrAccessDenied
	}

	req.FullName = strings.TrimSpace(req.FullName)
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))

	address, err := mail.ParseAddress(req.Email)

	if err != nil ||
		address.Address != req.Email ||
		len(req.Email) > 254 ||
		req.FullName == "" ||
		utf8.RuneCountInString(req.FullName) > 100 ||
		len(req.Password) < 12 ||
		len(req.Password) > 72 ||
		validatePermissions(req.Permissions) != nil {
		return 0, ErrInvalidManagementInput
	}

	hash, err := bcrypt.GenerateFromPassword(
		[]byte(req.Password),
		bcrypt.DefaultCost,
	)

	if err != nil {
		return 0, err
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelSerializable,
	})

	if err != nil {
		return 0, err
	}

	defer tx.Rollback()

	if err := lockSuperAdministrator(
		ctx, tx, actorID,
	); err != nil {
		return 0, err
	}

	var userID uint

	err = tx.QueryRowContext(ctx, `
        INSERT INTO users (
            full_name, email, password_hash,
            role, account_family, account_status,
            created_at, updated_at
        )
        VALUES (
            $1, $2, $3,
            'admin', NULL, 'active',
            NOW(), NOW()
        )
        RETURNING id
    `, req.FullName, req.Email, string(hash)).Scan(&userID)

	if err != nil {
		return 0, err
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO restricted_administrators (
            user_id, created_by, enabled
        )
        VALUES ($1, $2, false)
    `, userID, actorID)

	if err != nil {
		return 0, err
	}

	if err := replacePermissions(
		ctx, tx, userID, req.Permissions,
	); err != nil {
		return 0, err
	}

	err = adminaudit.Record(ctx, tx, adminaudit.Entry{
		AdminUserID: actorID,
		Action:      "restricted_admin_created",
		TargetType:  "user",
		TargetID:    userID,
		NewState:    permissionState(false, req.Permissions),
	})

	if err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}

	return userID, nil
}

func (r *SQLRepository) UpdateRestricted(
	ctx context.Context,
	actorID uint,
	userID uint,
	req UpdateRequest,
) error {
	if r == nil || r.db == nil ||
		actorID == 0 || userID == 0 || actorID == userID {
		return ErrAccessDenied
	}

	req.Reason = strings.TrimSpace(req.Reason)

	if req.Reason == "" ||
		utf8.RuneCountInString(req.Reason) > 2000 ||
		validatePermissions(req.Permissions) != nil {
		return ErrInvalidManagementInput
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelSerializable,
	})

	if err != nil {
		return err
	}

	defer tx.Rollback()

	if err := lockSuperAdministrator(
		ctx, tx, actorID,
	); err != nil {
		return err
	}

	var previousEnabled bool

	err = tx.QueryRowContext(ctx, `
        SELECT ra.enabled
        FROM restricted_administrators ra
        JOIN users u ON u.id = ra.user_id
        WHERE ra.user_id = $1
          AND u.role = 'admin'
        FOR UPDATE OF ra, u
    `, userID).Scan(&previousEnabled)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrAccessDenied
	}

	if err != nil {
		return err
	}

	rows, err := tx.QueryContext(ctx, `
        SELECT permission
        FROM restricted_administrator_permissions
        WHERE user_id = $1
    `, userID)

	if err != nil {
		return err
	}

	previousPermissions := []Permission{}

	for rows.Next() {
		var permission Permission

		if err := rows.Scan(&permission); err != nil {
			rows.Close()
			return err
		}

		previousPermissions = append(
			previousPermissions, permission,
		)
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}

	if err := rows.Close(); err != nil {
		return err
	}

	if err := replacePermissions(
		ctx, tx, userID, req.Permissions,
	); err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `
        UPDATE restricted_administrators
        SET enabled = $2, updated_at = NOW()
        WHERE user_id = $1
    `, userID, req.Enabled)

	if err != nil {
		return err
	}

	err = adminaudit.Record(ctx, tx, adminaudit.Entry{
		AdminUserID: actorID,
		Action:      "restricted_admin_updated",
		TargetType:  "user",
		TargetID:    userID,
		Reason:      req.Reason,
		PreviousState: permissionState(
			previousEnabled, previousPermissions,
		),
		NewState: permissionState(
			req.Enabled, req.Permissions,
		),
	})

	if err != nil {
		return err
	}

	return tx.Commit()
}
