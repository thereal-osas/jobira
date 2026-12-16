package favorites

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/lib/pq"
	"log"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
)

type TalentPoolEligibilityWorker struct {
	db *sql.DB
}

func NewTalentPoolEligibilityWorker(
	db *sql.DB,
) *TalentPoolEligibilityWorker {
	return &TalentPoolEligibilityWorker{db: db}
}

func (w *TalentPoolEligibilityWorker) ProcessOne(
	ctx context.Context,
) (bool, error) {
	var selectedID uint
	return w.processOne(ctx, nil, &selectedID)
}

func (w *TalentPoolEligibilityWorker) processOne(
	ctx context.Context,
	excluded []int64,
	selectedID *uint,
) (bool, error) {
	if w == nil || w.db == nil {
		return false, errors.New("talent pool eligibility worker not configured")
	}

	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	var entryID, companyID, cleanerID uint
	var status string
	var previous sql.NullBool
	var revision int64

	err = tx.QueryRowContext(ctx, `
        SELECT id, company_id, cleaner_id, status,
               last_subscription_eligible, eligibility_revision
        FROM company_talent_pool
        WHERE (
            status = 'accepted'
            OR (
                status = 'pending'
                AND expires_at > clock_timestamp()
            )
        )
AND id <> ALL(COALESCE($1::bigint[], ARRAY[]::bigint[]))
AND (
              eligibility_checked_at IS NULL
              OR eligibility_checked_at <= NOW() - INTERVAL '60 seconds'
          )
        ORDER BY eligibility_checked_at ASC NULLS FIRST, id
        LIMIT 1
        FOR UPDATE SKIP LOCKED
`, pq.Array(excluded)).Scan(
		&entryID,
		&companyID,
		&cleanerID,
		&status,
		&previous,
		&revision,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	*selectedID = entryID

	access, err := subscriptionaccess.GetCleanerTalentPoolAccessInTransaction(
		ctx, tx, cleanerID,
	)
	if err != nil {
		return false, err
	}

	changed := previous.Valid && previous.Bool != access.Eligible

	if changed {
		revision++

		var ownerID uint

		err = tx.QueryRowContext(ctx, `
            SELECT owner_id
            FROM companies
            WHERE id=$1
        `, companyID).Scan(&ownerID)
		if err != nil {
			return false, err
		}

		var cleanerTitle, cleanerMessage string
		var ownerTitle, ownerMessage string

		if access.Eligible {
			cleanerTitle = "Talent Pool Eligibility Restored"
			ownerTitle = "Cleaner Talent Pool Eligibility Restored"

			if status == "pending" {
				cleanerMessage = "Your subscription eligibility has been restored. Review your pending talent pool invitation."
				ownerMessage = "A cleaner with a pending invitation now has an eligible subscription."
			} else {
				cleanerMessage = "Your subscription eligibility has been restored. Your existing talent pool relationship remains available."
				ownerMessage = "A cleaner in your talent pool now has an eligible subscription again."
			}
		} else {
			cleanerTitle = "Talent Pool Subscription Required"
			ownerTitle = "Cleaner Talent Pool Eligibility Changed"

			if status == "pending" {
				cleanerMessage = "An eligible subscription is required before accepting your pending talent pool invitation."
				ownerMessage = "A cleaner with a pending invitation no longer has an eligible subscription."
			} else {
				cleanerMessage = "Your talent pool relationship has been preserved, but your subscription eligibility is no longer active."
				ownerMessage = "A cleaner in your talent pool no longer has an eligible subscription. The relationship has been preserved."
			}
		}

		recipients := []struct {
			id      uint
			title   string
			message string
		}{
			{cleanerID, cleanerTitle, cleanerMessage},
			{ownerID, ownerTitle, ownerMessage},
		}

		for _, recipient := range recipients {
			key := fmt.Sprintf(
				"talent-pool-eligibility:%d:%d:%d",
				entryID, revision, recipient.id,
			)

			_, err = tx.ExecContext(ctx, `
                INSERT INTO notifications (
                    user_id,title,message,type,
                    is_read,dedupe_key,created_at,updated_at
                )
                SELECT id,$2,$3,'talent_pool',
                       false,$4,NOW(),NOW()
                FROM users
                WHERE id=$1
                  AND account_status='active'
                ON CONFLICT (dedupe_key)
                    WHERE dedupe_key IS NOT NULL
                DO NOTHING
            `, recipient.id, recipient.title, recipient.message, key)

			if err != nil {
				return false, err
			}
		}
	}

	_, err = tx.ExecContext(ctx, `
        UPDATE company_talent_pool
        SET last_subscription_eligible=$2,
            eligibility_revision=$3,
            eligibility_checked_at=NOW()
        WHERE id=$1
    `, entryID, access.Eligible, revision)

	if err != nil {
		return false, err
	}

	if err := tx.Commit(); err != nil {
		return false, err
	}

	return true, nil
}

func (w *TalentPoolEligibilityWorker) Run(
	ctx context.Context,
) error {
	if w == nil || w.db == nil {
		return errors.New("talent pool eligibility worker not configured")
	}

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil

		case <-ticker.C:
			w.processInvitationLifecycle(ctx)
			var excluded []int64
			for i := 0; i < 100; i++ {
				if ctx.Err() != nil {
					return nil
				}

				workCtx, cancel := context.WithTimeout(
					ctx, 10*time.Second,
				)

				var selectedID uint
				processed, err := w.processOne(
					workCtx, excluded, &selectedID,
				)
				cancel()

				if err != nil {
					if ctx.Err() != nil {
						return nil
					}

					log.Printf(
						"talent pool eligibility processing failed: entry=%d error=%v",
						selectedID, err,
					)

					if selectedID == 0 {
						break
					}

					excluded = append(excluded, int64(selectedID))
					continue
				}

				if !processed {
					break
				}
			}
		}
	}
}
