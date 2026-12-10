package jobs

import (
	"context"
	"database/sql"
	"errors"
)

type mutationActor struct {
	ID           uint
	verifiedRole *string
}

func authorizeTransactionalMutationActor(
	ctx context.Context,
	tx *sql.Tx,
	actor mutationActor,
	ownerID uint,
	companyID *uint,
) error {
	if ctx == nil || tx == nil ||
		actor.ID == 0 || ownerID == 0 {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if companyID != nil && *companyID == 0 {
		return ErrForbidden
	}

	var role, status string

	err := tx.QueryRowContext(ctx, `
        SELECT role, account_status
        FROM users
        WHERE id = $1
        FOR SHARE
    `, actor.ID).Scan(&role, &status)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}

	if err != nil {
		return err
	}

	if status != "active" {
		return ErrForbidden
	}

	if actor.verifiedRole != nil {
		*actor.verifiedRole = role
	}

	if role == "admin" {
		return nil
	}

	if companyID == nil {
		if actor.ID != ownerID {
			return ErrForbidden
		}

		return nil
	}

	var workspaceOwnerID uint

	err = tx.QueryRowContext(ctx, `
        SELECT owner_id
        FROM companies
        WHERE id = $1
        FOR SHARE
    `, *companyID).Scan(&workspaceOwnerID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}

	if err != nil {
		return err
	}

	if workspaceOwnerID == actor.ID {
		return nil
	}

	var memberRole, memberStatus string

	err = tx.QueryRowContext(ctx, `
        SELECT role, status
        FROM company_members
        WHERE company_id = $1
          AND user_id = $2
        FOR SHARE
    `, *companyID, actor.ID).Scan(
		&memberRole, &memberStatus,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}

	if err != nil {
		return err
	}

	if memberStatus != "active" {
		return ErrForbidden
	}

	if memberRole != "owner" &&
		memberRole != "admin" {
		return ErrForbidden
	}

	return nil
}
