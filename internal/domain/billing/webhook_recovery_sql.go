package billing

import (
	"context"
	"time"
)

// RecoverInterruptedWebhookEvents must only be called
// when all webhook processing workers have been stopped.
func (r *SQLRepository) RecoverInterruptedWebhookEvents(
	ctx context.Context,
	before time.Time,
) (int64, error) {
	if before.IsZero() || before.After(time.Now().UTC()) {
		return 0, ErrInvalidInput
	}

	result, err := r.db.ExecContext(
		ctx,
		`
        UPDATE stripe_webhook_events
        SET
            status = 'failed',
            processing_token = NULL,
            processed_at = NULL,
            updated_at = NOW()
        WHERE status = 'processing'
          AND processing_started_at < $1
        `,
		before.UTC(),
	)

	if err != nil {
		return 0, err
	}

	return result.RowsAffected()
}
