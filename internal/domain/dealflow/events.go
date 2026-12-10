package dealflow

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

type ConversationEvent struct {
	Type              string `json:"type"`
	NegotiationID     uint   `json:"negotiation_id"`
	ApplicationID     uint   `json:"application_id"`
	AttemptNumber     int    `json:"attempt_number"`
	RemainingAttempts int    `json:"remaining_attempts"`
	FinalOffer        bool   `json:"final_offer"`
	Status            string `json:"status"`
	Offer             *Offer `json:"offer,omitempty"`
}

func appendConversationEvent(
	ctx context.Context,
	tx *sql.Tx,
	n *Negotiation,
	actorID uint,
	offer *Offer,
) error {
	link, err := ensureConversation(ctx, tx, n)

	if err != nil {
		return err
	}

	event := ConversationEvent{
		NegotiationID:     n.ID,
		ApplicationID:     n.ApplicationID,
		AttemptNumber:     n.AttemptCount,
		RemainingAttempts: MaxAttempts - n.AttemptCount,
		FinalOffer:        n.AttemptCount == MaxAttempts,
		Status:            n.Status,
		Offer:             offer,
	}

	switch {
	case offer != nil && n.AttemptCount == 1:
		event.Type = "dealflow_offer"

	case offer != nil && n.AttemptCount == MaxAttempts:
		event.Type = "dealflow_final_offer"

	case offer != nil:
		event.Type = "dealflow_counteroffer"

	case n.Status == StatusAccepted:
		event.Type = "dealflow_accepted"
		event.RemainingAttempts = 0

	case n.Status == StatusRejected:
		event.Type = "dealflow_rejected"
		event.RemainingAttempts = 0

	default:
		return fmt.Errorf("unsupported DealFlow event state")
	}

	payload, err := json.Marshal(event)

	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO messages (
            conversation_id,
            sender_id,
            message_type,
            content,
            is_read,
            created_at,
            updated_at
        )
        VALUES (
            $1, $2, 'system', $3,
            FALSE, NOW(), NOW()
        )
    `, link.ConversationID, actorID, string(payload))

	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `
        UPDATE conversations
        SET last_message_at = NOW(),
            updated_at = NOW()
        WHERE id = $1
    `, link.ConversationID)

	return err
}
