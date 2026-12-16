package favorites

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"time"

	"github.com/lib/pq"
)

func (w *TalentPoolEligibilityWorker) ProcessInvitationReminder(
	ctx context.Context,
) (bool, error) {
	var selectedID uint
	return w.processInvitationReminder(ctx, nil, &selectedID)
}

func (w *TalentPoolEligibilityWorker) processInvitationReminder(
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
          AND expires_at > clock_timestamp()
          AND (
              (
                  expires_at <= clock_timestamp() + INTERVAL '24 hours'
                  AND one_day_reminder_at IS NULL
              )
              OR
              (
                  expires_at > clock_timestamp() + INTERVAL '24 hours'
                  AND expires_at <= clock_timestamp() + INTERVAL '168 hours'
                  AND seven_day_reminder_at IS NULL
              )
          )
          AND id <> ALL(
              COALESCE($1::bigint[], ARRAY[]::bigint[])
          )
        ORDER BY expires_at, id
        LIMIT 1
        FOR UPDATE SKIP LOCKED
    `, pq.Array(excluded)).Scan(
		&entryID, &cleanerID, &companyID,
	)

	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	*selectedID = entryID

	var reminderDays int

	err = tx.QueryRowContext(ctx, `
        WITH timing AS (
            SELECT clock_timestamp() AS current_time
        )
        UPDATE company_talent_pool p
        SET seven_day_reminder_at = CASE
                WHEN p.expires_at > timing.current_time + INTERVAL '24 hours'
                THEN timing.current_time
                ELSE p.seven_day_reminder_at
            END,
            one_day_reminder_at = CASE
                WHEN p.expires_at <= timing.current_time + INTERVAL '24 hours'
                THEN timing.current_time
                ELSE p.one_day_reminder_at
            END,
            updated_at = timing.current_time
        FROM timing
        WHERE p.id = $1
          AND p.status = 'pending'
          AND p.expires_at > timing.current_time
          AND (
              (
                  p.expires_at <= timing.current_time + INTERVAL '24 hours'
                  AND p.one_day_reminder_at IS NULL
              )
              OR
              (
                  p.expires_at > timing.current_time + INTERVAL '24 hours'
                  AND p.expires_at <= timing.current_time + INTERVAL '168 hours'
                  AND p.seven_day_reminder_at IS NULL
              )
          )
        RETURNING CASE
            WHEN p.expires_at <= timing.current_time + INTERVAL '24 hours'
            THEN 1
            ELSE 7
        END
    `, entryID).Scan(&reminderDays)

	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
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

	cleanerMessage := fmt.Sprintf(
		"Your Talent Pool invitation expires within %d day(s).",
		reminderDays,
	)

	ownerMessage := fmt.Sprintf(
		"A pending Talent Pool invitation expires within %d day(s).",
		reminderDays,
	)

	recipients := []struct {
		id      uint
		message string
	}{
		{cleanerID, cleanerMessage},
		{ownerID, ownerMessage},
	}

	for _, recipient := range recipients {
		key := fmt.Sprintf(
			"talent-pool-reminder:%d:%d:%d",
			entryID, reminderDays, recipient.id,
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
                'Talent Pool Invitation Reminder',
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
			return false, err
		}
	}

	if err := tx.Commit(); err != nil {
		return false, err
	}

	return true, nil
}

func (w *TalentPoolEligibilityWorker) processInvitationLifecycle(
	ctx context.Context,
) {
	processors := []struct {
		name    string
		process func(context.Context, []int64, *uint) (bool, error)
	}{
		{"expiration", w.processExpiredInvitation},
		{"reminder", w.processInvitationReminder},
	}

	for _, processor := range processors {
		var excluded []int64

		for i := 0; i < 100; i++ {
			if ctx.Err() != nil {
				return
			}

			workCtx, cancel := context.WithTimeout(
				ctx, 10*time.Second,
			)

			var selectedID uint

			processed, err := processor.process(
				workCtx, excluded, &selectedID,
			)

			cancel()

			if err != nil {
				if ctx.Err() != nil {
					return
				}

				log.Printf(
					"talent pool %s failed: entry=%d error=%v",
					processor.name, selectedID, err,
				)

				if selectedID == 0 {
					break
				}

				excluded = append(
					excluded, int64(selectedID),
				)

				continue
			}

			if !processed {
				break
			}
		}
	}
}
