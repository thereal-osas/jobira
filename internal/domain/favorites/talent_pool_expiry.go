package favorites

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/lib/pq"
)

func expireCompanyTalentInvitations(
	ctx context.Context,
	tx *sql.Tx,
	companyID uint,
) error {
	rows, err := tx.QueryContext(ctx, `
        UPDATE company_talent_pool
        SET status = 'expired',
            ended_at = clock_timestamp(),
            ended_by = NULL,
            updated_at = clock_timestamp()
        WHERE company_id = $1
          AND status = 'pending'
          AND expires_at <= clock_timestamp()
        RETURNING id, cleaner_id
    `, companyID)
	if err != nil {
		return err
	}

	type expiredEntry struct {
		id        uint
		cleanerID uint
	}

	var entries []expiredEntry

	for rows.Next() {
		var entry expiredEntry
		if err := rows.Scan(
			&entry.id,
			&entry.cleanerID,
		); err != nil {
			rows.Close()
			return err
		}

		entries = append(entries, entry)
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}

	if err := rows.Close(); err != nil {
		return err
	}

	if len(entries) == 0 {
		return nil
	}

	var ownerID uint

	if err := tx.QueryRowContext(ctx, `
        SELECT owner_id
        FROM companies
        WHERE id = $1
    `, companyID).Scan(&ownerID); err != nil {
		return err
	}

	for _, entry := range entries {
		if err := notifyTalentInvitationExpired(
			ctx, tx, entry.id,
			entry.cleanerID, ownerID,
		); err != nil {
			return err
		}
	}

	return nil
}

func notifyTalentInvitationExpired(
	ctx context.Context,
	tx *sql.Tx,
	entryID uint,
	cleanerID uint,
	ownerID uint,
) error {
	recipients := []struct {
		id      uint
		message string
	}{
		{
			cleanerID,
			"Your Talent Pool invitation has expired.",
		},
		{
			ownerID,
			"A Talent Pool invitation has expired and its capacity has been released.",
		},
	}

	for _, recipient := range recipients {
		key := fmt.Sprintf(
			"talent-pool-expired:%d:%d",
			entryID,
			recipient.id,
		)

		_, err := tx.ExecContext(ctx, `
            INSERT INTO notifications (
                user_id,
                title,
                message,
                type,
                dedupe_key
            )
            SELECT
                id,
                'Talent Pool Invitation Expired',
                $2,
                'talent_pool',
                $3
            FROM users
            WHERE id = $1
              AND account_status = 'active'
            ON CONFLICT (dedupe_key)
                WHERE dedupe_key IS NOT NULL
            DO NOTHING
        `, recipient.id, recipient.message, key)

		if err != nil {
			return err
		}
	}

	return nil
}

func (w *TalentPoolEligibilityWorker) ProcessExpiredInvitation(
	ctx context.Context,
) (bool, error) {
	var selectedID uint
	return w.processExpiredInvitation(ctx, nil, &selectedID)
}

func (w *TalentPoolEligibilityWorker) processExpiredInvitation(
	ctx context.Context,
	excluded []int64,
	selectedID *uint,
) (bool, error) {
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	var entryID uint
	var cleanerID uint
	var companyID uint

	err = tx.QueryRowContext(ctx, `
        SELECT id, cleaner_id, company_id
        FROM company_talent_pool
        WHERE status = 'pending'
          AND expires_at <= clock_timestamp()
        AND id <> ALL(COALESCE($1::bigint[], ARRAY[]::bigint[]))
        ORDER BY expires_at, id
        LIMIT 1
        FOR UPDATE SKIP LOCKED
    `, pq.Array(excluded)).Scan(&entryID, &cleanerID, &companyID)

	if err == sql.ErrNoRows {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	*selectedID = entryID

	result, err := tx.ExecContext(ctx, `
        UPDATE company_talent_pool
        SET status = 'expired',
            ended_at = clock_timestamp(),
            ended_by = NULL,
            updated_at = clock_timestamp()
        WHERE id = $1
          AND status = 'pending'
          AND expires_at <= clock_timestamp()
    `, entryID)

	if err != nil {
		return false, err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	if affected != 1 {
		return false, fmt.Errorf(
			"talent pool expiry: unexpected affected rows: %d",
			affected,
		)
	}

	var ownerID uint

	err = tx.QueryRowContext(ctx, `
        SELECT owner_id
        FROM companies
        WHERE id = $1
    `, companyID).Scan(&ownerID)

	if err != nil {
		return false, err
	}

	if err := notifyTalentInvitationExpired(
		ctx, tx, entryID, cleanerID, ownerID,
	); err != nil {
		return false, err
	}

	if err := tx.Commit(); err != nil {
		return false, err
	}

	return true, nil
}
