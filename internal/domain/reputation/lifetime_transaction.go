package reputation

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

func AwardLifetimeEventTx(
	ctx context.Context,
	tx *sql.Tx,
	actorType XPActorType,
	actorID uint,
	event XPEvent,
	sourceID uint,
) (bool, error) {
	if tx == nil {
		return false, errors.New("XP transaction required")
	}

	if !validXPActor(actorType, actorID) {
		return false, ErrInvalidXPActor
	}

	points, ok := LifetimeRewardForEvent(event)

	if !ok || event == XPPaidReferral {
		return false, ErrInvalidXPEvent
	}

	var sourceKey string

	switch event {
	case XPBookings50, XPBookings100,
		XPBookings500, XPBookings1000:
		sourceKey = fmt.Sprintf("milestone:%s", event)
	default:
		if sourceID == 0 {
			return false, ErrInvalidXPSource
		}

		sourceKey = fmt.Sprintf(
			"lifetime:%s:%d", event, sourceID,
		)
	}

	var ledgerID int64

	err := tx.QueryRowContext(ctx, `
        INSERT INTO xp_ledger (
            actor_type, actor_id, event_code,
            source_key, points
        )
        VALUES ($1,$2,$3,$4,$5)
        ON CONFLICT (
            actor_type, actor_id, event_code, source_key
        ) DO NOTHING
        RETURNING id
    `, actorType, actorID, event, sourceKey, points).
		Scan(&ledgerID)

	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO xp_balances (
            actor_type, actor_id, total_xp
        )
        VALUES ($1,$2,$3)
        ON CONFLICT (actor_type, actor_id)
        DO UPDATE SET
            total_xp = xp_balances.total_xp + EXCLUDED.total_xp,
            updated_at = NOW()
    `, actorType, actorID, points)

	if err != nil {
		return false, err
	}

	return true, nil
}
