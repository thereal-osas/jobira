package profilemedia

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/rodrigueghenda/jobira/internal/adminaudit"
	"github.com/rodrigueghenda/jobira/internal/domain/profiles"
	"strings"
	"time"
)

var (
	ErrInvalidModerationDecision = errors.New("Invalid moderation decision")
	ErrModerationConflict        = errors.New("moderation status conflict")
)

type ModerationEvent struct {
	ID             uint             `json:"id"`
	MediaID        uint             `json:"media_id"`
	PreviousStatus ModerationStatus `json:"previous_status"`
	NewStatus      ModerationStatus `json:"new_status"`
	Provider       string           `json:"provider"`
	Reason         string           `json:"reason,omitempty"`
	Score          *float64         `json:"score"`
	ReviewedBy     *uint            `json:"reviewed_by,omitempty"`
	CreatedAt      time.Time        `json:"created_at"`
}

func (r *SQLRepository) ApplyModerationDecision(
	ctx context.Context,
	mediaID uint,
	expectedStatus ModerationStatus,
	decision ModerationDecision,
	reviewerID *uint,
) error {
	return r.ApplyModerationDecisionAuthorized(
		ctx, mediaID, expectedStatus,
		decision, reviewerID, nil,
	)
}

func (r *SQLRepository) ApplyModerationDecisionAuthorized(
	ctx context.Context,
	mediaID uint,
	expectedStatus ModerationStatus,
	decision ModerationDecision,
	reviewerID *uint,
	authorize func(context.Context, *sql.Tx) error,
) error {
	if mediaID == 0 {
		return ErrInvalidInput
	}

	if expectedStatus != ModerationPending &&
		expectedStatus != ModerationApproved &&
		expectedStatus != ModerationRejected {
		return ErrInvalidModerationDecision
	}

	if decision.Status != ModerationApproved &&
		decision.Status != ModerationRejected {
		return ErrInvalidModerationDecision
	}

	decision.Provider = strings.TrimSpace(decision.Provider)
	decision.Reason = strings.TrimSpace(decision.Reason)

	if decision.Provider == "" {
		return ErrInvalidModerationDecision
	}

	if decision.Score != nil {
		score := *decision.Score
		if score < 0 || score > 100 {
			return ErrInvalidModerationDecision
		}
	}

	if reviewerID != nil && *reviewerID == 0 {
		return ErrInvalidModerationDecision
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if authorize != nil {
		if err := authorize(ctx, tx); err != nil {
			return err
		}
	}

	var PreviousStatus ModerationStatus

	err = tx.QueryRowContext(
		ctx,
		`
		SELECT moderation_status
		FROM profile_media
		WHERE id = $1
		FOR UPDATE
		`,
		mediaID,
	).Scan(&PreviousStatus)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrMediaNotFound
	}
	if err != nil {
		return err
	}

	if PreviousStatus != expectedStatus {
		return ErrModerationConflict
	}

	_, err = tx.ExecContext(
		ctx,
		`
		UPDATE profile_media
			SET moderation_status = $2,
		moderation_provider = $3,
		moderation_reason = $4,
		moderation_score = $5,
		moderated_at = NOW(),
		moderated_by = $6,
		moderation_attempts = moderation_attempts + 1,
		moderation_updated_at = NOW(),
		updated_at = NOW()
		WHERE id = $1
		`,
		mediaID,
		decision.Status,
		decision.Provider,
		decision.Reason,
		decision.Score,
		reviewerID,
	)
	if err != nil {
		return fmt.Errorf("update moderation status: %w", err)
	}

	_, err = tx.ExecContext(
		ctx,
		`
		INSERT INTO profile_media_moderation_events (
			media_id,
			previous_status,
			new_status,
			provider,
			reason,
			score,
			reviewed_by
		)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`,
		mediaID,
		PreviousStatus,
		decision.Status,
		decision.Provider,
		decision.Reason,
		decision.Score,
		reviewerID,
	)
	if err != nil {
		return fmt.Errorf("insert moderation audit event: %w", err)
	}
	if reviewerID != nil {
		action := "media.approve"
		if decision.Status == ModerationRejected {
			action = "media.reject"
		}

		err = adminaudit.Record(ctx, tx, adminaudit.Entry{
			AdminUserID: *reviewerID,
			Action:      action,
			TargetType:  "profile_media",
			TargetID:    mediaID,
			Reason:      decision.Reason,
			PreviousState: map[string]string{
				"moderation_status": string(PreviousStatus),
			},
			NewState: map[string]string{
				"moderation_status": string(decision.Status),
			},
		})
		if err != nil {
			return fmt.Errorf("record media administrative audit: %w", err)
		}
	}

	if PreviousStatus != decision.Status {
		if err := profiles.ReconcilePortfolioMediaXPTx(
			ctx, tx, mediaID,
		); err != nil {
			return fmt.Errorf(
				"reconcile portfolio historical XP: %w", err,
			)
		}
	}

	return tx.Commit()
}

func (r *SQLRepository) ListModerationEvents(ctx context.Context, mediaID uint) ([]ModerationEvent, error) {
	if mediaID == 0 {
		return nil, ErrInvalidInput
	}

	rows, err := r.db.QueryContext(
		ctx,
		`
		SELECT
			id,
			media_id,
			previous_status,
			new_status,
			provider,
			COALESCE(reason, ''),
			score,
			reviewed_by,
			created_at
		FROM profile_media_moderation_events
		WHERE media_id = $1
		ORDER BY created_at DESC, id DESC
		`,
		mediaID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := make([]ModerationEvent, 0)

	for rows.Next() {
		var event ModerationEvent
		var previousStatus sql.NullString
		var reviewedBy sql.NullInt64
		var score sql.NullFloat64

		err := rows.Scan(
			&event.ID,
			&event.MediaID,
			&previousStatus,
			&event.NewStatus,
			&event.Provider,
			&event.Reason,
			&score,
			&reviewedBy,
			&event.CreatedAt,
		)
		if err != nil {
			return nil, err
		}

		if previousStatus.Valid {
			event.PreviousStatus = ModerationStatus(previousStatus.String)
		}

		if reviewedBy.Valid {
			id := uint(reviewedBy.Int64)
			event.ReviewedBy = &id
		}

		if score.Valid {
			value := score.Float64
			event.Score = &value
		}

		events = append(events, event)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return events, nil
}
