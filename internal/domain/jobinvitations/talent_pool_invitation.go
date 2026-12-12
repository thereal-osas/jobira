package jobinvitations

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/lib/pq"
	"github.com/rodrigueghenda/jobira/internal/domain/favorites"
)

func (r *SQLRepository) createTalentPoolInvitation(
	ctx context.Context,
	invitation *JobInvitation,
) error {
	if invitation == nil ||
		invitation.TalentPoolEntryID == nil ||
		*invitation.TalentPoolEntryID == 0 ||
		invitation.JobID == 0 ||
		invitation.ClientID == 0 ||
		invitation.CleanerID == 0 {
		return ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx, `
        SELECT pg_advisory_xact_lock(
            hashtextextended(
                'jobira:dealflow:job:' || $1::text, 0
            )
        )
    `, invitation.JobID)

	if err != nil {
		return err
	}

	var companyID uint

	err = tx.QueryRowContext(ctx, `
        SELECT j.company_id
        FROM jobs j
        JOIN companies c
          ON c.id = j.company_id
        WHERE j.id = $1
          AND j.client_id = $2
          AND j.status = 'open'
          AND c.owner_id = $2
          AND c.account_type = 'company'
        FOR UPDATE OF j FOR SHARE OF c
    `,
		invitation.JobID,
		invitation.ClientID,
	).Scan(&companyID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}
	if err != nil {
		return err
	}

	var entryID uint

	err = tx.QueryRowContext(ctx, `
        SELECT id
        FROM company_talent_pool
        WHERE id = $1
          AND company_id = $2
          AND cleaner_id = $3
          AND status = 'accepted'
        FOR SHARE
    `,
		*invitation.TalentPoolEntryID,
		companyID,
		invitation.CleanerID,
	).Scan(&entryID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}
	if err != nil {
		return err
	}

	err = favorites.AuthorizeTalentPoolOfferInTransaction(
		ctx,
		tx,
		invitation.ClientID,
		companyID,
		invitation.CleanerID,
	)

	if err != nil {
		switch {
		case errors.Is(err, favorites.ErrInvalidInput):
			return ErrInvalidInput
		case errors.Is(err, favorites.ErrTalentForbidden),
			errors.Is(err, favorites.ErrTalentSubscription),
			errors.Is(err, favorites.ErrCleanerTalentSubscription):
			return ErrForbidden
		default:
			return err
		}
	}

	var exists bool

	err = tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM job_invitations
            WHERE job_id = $1
              AND cleaner_id = $2
        )
    `,
		invitation.JobID,
		invitation.CleanerID,
	).Scan(&exists)

	if err != nil {
		return err
	}

	if exists {
		return ErrInvitationExists
	}

	err = tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM applications
            WHERE job_id = $1
              AND cleaner_id = $2
        ) OR EXISTS (
            SELECT 1
            FROM bookings
            WHERE job_id = $1
              AND cleaner_id = $2
        )
    `, invitation.JobID, invitation.CleanerID).Scan(&exists)

	if err != nil {
		return err
	}

	if exists {
		return ErrInvitationExists
	}

	now := time.Now().UTC()

	invitation.Status = "sent"

	err = tx.QueryRowContext(ctx, `
        INSERT INTO job_invitations (
            job_id,
            client_id,
            cleaner_id,
            status,
            message,
            created_at,
            updated_at,
            talent_pool_entry_id
        )
        VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
        RETURNING id,created_at,updated_at
    `,
		invitation.JobID,
		invitation.ClientID,
		invitation.CleanerID,
		invitation.Status,
		invitation.Message,
		now,
		now,
		entryID,
	).Scan(
		&invitation.ID,
		&invitation.CreatedAt,
		&invitation.UpdatedAt,
	)

	if err != nil {
		var pgErr *pq.Error

		if errors.As(err, &pgErr) &&
			pgErr.Code == "23505" {
			return ErrInvitationExists
		}

		return err
	}

	return tx.Commit()
}
