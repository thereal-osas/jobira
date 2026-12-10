package dealflow

import (
	"context"
	"database/sql"
	"errors"
)

type ConversationLink struct {
	ConversationID uint `json:"conversation_id"`
	ApplicationID  uint `json:"application_id"`
}

func ensureConversation(
	ctx context.Context,
	tx *sql.Tx,
	n *Negotiation,
) (*ConversationLink, error) {
	result := &ConversationLink{
		ApplicationID: n.ApplicationID,
	}

	err := tx.QueryRowContext(ctx, `
        INSERT INTO conversations (
            application_id,
            client_id,
            cleaner_id,
            status,
            created_at,
            updated_at
        )
        VALUES (
            $1, $2, $3, 'active',
            NOW(), NOW()
        )
        ON CONFLICT (application_id)
        DO NOTHING
        RETURNING id
    `,
		n.ApplicationID,
		n.ClientID,
		n.CleanerID,
	).Scan(&result.ConversationID)

	if errors.Is(err, sql.ErrNoRows) {
		var clientID, cleanerID uint
		var status string

		err = tx.QueryRowContext(ctx, `
            SELECT id, client_id, cleaner_id, status
            FROM conversations
            WHERE application_id = $1
            FOR UPDATE
        `, n.ApplicationID).Scan(
			&result.ConversationID,
			&clientID,
			&cleanerID,
			&status,
		)

		if err != nil {
			return nil, err
		}

		if clientID != n.ClientID ||
			cleanerID != n.CleanerID ||
			status != "active" {
			return nil, ErrForbidden
		}
	}

	if err != nil {
		return nil, err
	}

	return result, nil
}

func (r *SQLRepository) OpenConversation(
	ctx context.Context,
	applicationID uint,
	actorID uint,
) (*ConversationLink, error) {
	if applicationID == 0 || actorID == 0 {
		return nil, ErrInvalidOffer
	}

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return nil, err
	}

	defer tx.Rollback()

	n, _, err := lockApplication(
		ctx, tx, applicationID, actorID,
	)

	if err != nil {
		return nil, err
	}

	result, err := ensureConversation(ctx, tx, n)

	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return result, nil
}
