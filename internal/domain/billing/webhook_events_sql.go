package billing

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

var ErrWebhookEventClaimLost = errors.New(
	"webhook event processing claim lost",
)

func (r *SQLRepository) ClaimWebhookEvent(
	ctx context.Context,
	eventID string,
	eventType string,
	token string,
) (bool, error) {
	if strings.TrimSpace(eventID) == "" ||
		strings.TrimSpace(eventType) == "" ||
		strings.TrimSpace(token) == "" {
		return false, ErrInvalidInput
	}

	query := `
        INSERT INTO stripe_webhook_events (
            stripe_event_id,
            event_type,
            status,
            processing_token
        )
        VALUES ($1, $2, 'processing', $3)
        ON CONFLICT (stripe_event_id)
        DO UPDATE SET
            status = 'processing',
            processing_token = EXCLUDED.processing_token,
            attempt_count = stripe_webhook_events.attempt_count + 1,
            processing_started_at = NOW(),
            processed_at = NULL,
            updated_at = NOW()
        WHERE stripe_webhook_events.status = 'failed'
          AND stripe_webhook_events.event_type = EXCLUDED.event_type
        RETURNING stripe_event_id
    `

	var claimedID string

	err := r.db.QueryRowContext(
		ctx,
		query,
		eventID,
		eventType,
		token,
	).Scan(&claimedID)

	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return claimedID == eventID, nil
}

func (r *SQLRepository) MarkWebhookEventProcessed(
	ctx context.Context,
	eventID string,
	token string,
) error {
	return r.finishWebhookEvent(
		ctx,
		eventID,
		token,
		true,
	)
}

func (r *SQLRepository) MarkWebhookEventFailed(
	ctx context.Context,
	eventID string,
	token string,
) error {
	return r.finishWebhookEvent(
		ctx,
		eventID,
		token,
		false,
	)
}

func (r *SQLRepository) finishWebhookEvent(
	ctx context.Context,
	eventID string,
	token string,
	processed bool,
) error {
	if strings.TrimSpace(eventID) == "" ||
		strings.TrimSpace(token) == "" {
		return ErrInvalidInput
	}

	status := "failed"

	if processed {
		status = "processed"
	}

	result, err := r.db.ExecContext(
		ctx,
		`
        UPDATE stripe_webhook_events
        SET
            status = $3,
            processed_at = CASE
                WHEN $3 = 'processed' THEN NOW()
                ELSE NULL
            END,
            processing_token = NULL,
            updated_at = NOW()
        WHERE stripe_event_id = $1
          AND processing_token = $2
          AND status = 'processing'
        `,
		eventID,
		token,
		status,
	)

	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()

	if err != nil {
		return err
	}

	if affected != 1 {
		return ErrWebhookEventClaimLost
	}

	return nil
}

func (r *SQLRepository) GetWebhookEventStatus(
	ctx context.Context,
	eventID string,
) (string, error) {
	if strings.TrimSpace(eventID) == "" {
		return "", ErrInvalidInput
	}

	var status string

	err := r.db.QueryRowContext(
		ctx,
		`
        SELECT status
        FROM stripe_webhook_events
        WHERE stripe_event_id = $1
        `,
		eventID,
	).Scan(&status)

	return status, err
}
