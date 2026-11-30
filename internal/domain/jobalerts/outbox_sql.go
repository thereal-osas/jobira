package jobalerts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

func (r *SQLRepository) ClaimNext(
	ctx context.Context,
	lease time.Duration,
) (*JobAlertOutboxItem, error) {
	if lease <= 0 {
		return nil, ErrInvalidJobAlertOutboxItem
	}

	const query = `
WITH candidate AS (
SELECT id
FROM job_alert_outbox
WHERE (
status = 'pending'
AND next_attempt_at <= NOW()
)
OR (
status = 'processing'
AND locked_until < NOW()
)
ORDER BY id
FOR UPDATE SKIP LOCKED
LIMIT 1
)
UPDATE job_alert_outbox AS o
SET
status = 'processing',
attempts = o.attempts + 1,
locked_until = NOW() + ($1 * INTERVAL '1 second'),
updated_at = NOW()
FROM candidate
WHERE o.id = candidate.id
RETURNING
o.id,
o.job_id,
o.attempts,
o.locked_until
`

	var item JobAlertOutboxItem

	err := r.db.QueryRowContext(
		ctx,
		query,
		lease.Seconds(),
	).Scan(
		&item.ID,
		&item.JobID,
		&item.Attempts,
		&item.LockedUntil,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("claim job alert event: %w", err)
	}

	return &item, nil
}

func (r *SQLRepository) MarkCompleted(
	ctx context.Context,
	item JobAlertOutboxItem,
) error {
	if item.ID == 0 || item.JobID == 0 || item.Attempts < 1 {
		return ErrInvalidJobAlertOutboxItem
	}

	const query = `
UPDATE job_alert_outbox
SET
status = 'completed',
locked_until = NULL,
completed_at = NOW(),
last_error = NULL,
updated_at = NOW()
WHERE id = $1
  AND job_id = $2
  AND attempts = $3
  AND status = 'processing'
  AND locked_until >= NOW()
`

	result, err := r.db.ExecContext(
		ctx,
		query,
		item.ID,
		item.JobID,
		item.Attempts,
	)
	if err != nil {
		return fmt.Errorf("complete job alert event: %w", err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrJobAlertOutboxLeaseLost
	}

	return nil
}

func (r *SQLRepository) MarkFailed(
	ctx context.Context,
	item JobAlertOutboxItem,
	reason string,
) error {
	if item.ID == 0 || item.JobID == 0 || item.Attempts < 1 {
		return ErrInvalidJobAlertOutboxItem
	}

	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "unknown job alert processing failure"
	}

	if len(reason) > 2000 {
		reason = reason[:2000]
	}

	delaySeconds := int64(5)

	for i := 1; i < item.Attempts && delaySeconds < 300; i++ {
		delaySeconds *= 2
		if delaySeconds > 300 {
			delaySeconds = 300
		}
	}

	const query = `
UPDATE job_alert_outbox
SET
status = 'pending',
locked_until = NULL,
last_error = $4,
next_attempt_at = NOW() + ($5 * INTERVAL '1 second'),
updated_at = NOW()
WHERE id = $1
  AND job_id = $2
  AND attempts = $3
  AND status = 'processing'
  AND locked_until >= NOW()
`

	result, err := r.db.ExecContext(
		ctx,
		query,
		item.ID,
		item.JobID,
		item.Attempts,
		reason,
		delaySeconds,
	)
	if err != nil {
		return fmt.Errorf("retry job alert event: %w", err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrJobAlertOutboxLeaseLost
	}

	return nil
}
