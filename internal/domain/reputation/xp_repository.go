package reputation

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

var (
	ErrInvalidXPActor  = errors.New("invalid XP actor")
	ErrInvalidXPEvent  = errors.New("invalid XP event")
	ErrInvalidXPSource = errors.New("invalid XP source")
)

type XPActorType string

const (
	XPActorCleaner XPActorType = "cleaner"
	XPActorCompany XPActorType = "company"
)

type XPBalance struct {
	ActorType XPActorType `json:"actor_type"`
	ActorID   uint        `json:"actor_id"`
	TotalXP   int64       `json:"total_xp"`
	Stage     XPStage     `json:"stage"`
}

type XPRepository interface {
	AwardXP(ctx context.Context, actorType XPActorType, actorID uint, event XPEvent, sourceKey string) (bool, error)
	GetXPBalance(ctx context.Context, actorType XPActorType, actorID uint) (*XPBalance, error)
}

func validXPActor(actorType XPActorType, actorID uint) bool {
	return actorID > 0 &&
		(actorType == XPActorCleaner || actorType == XPActorCompany)
}

func (r *SQLRepository) AwardXP(ctx context.Context, actorType XPActorType, actorID uint, event XPEvent, sourceKey string) (bool, error) {
	if !validXPActor(actorType, actorID) {
		return false, ErrInvalidXPActor
	}

	if sourceKey == "" {
		return false, ErrInvalidXPSource
	}

	points, valid := RewardForEvent(event)
	if !valid || points <= 0 || event == XPPaidReferral {
		return false, ErrInvalidXPEvent
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin XP transcation: %w", err)
	}
	defer tx.Rollback()

	var ledgerID int64

	err = tx.QueryRowContext(
		ctx,
		`
		INSERT INTO xp_ledger (
			actor_type,
			actor_id,
			event_code,
			source_key,
			points
		)	
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (
			actor_type,
			actor_id,
			event_code,
			source_key
		)	
			DO NOTHING
			RETURNING id
		`,
		actorType,
		actorID,
		event,
		sourceKey,
		points,
	).Scan(&ledgerID)

	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("insert XP ledger: %w", err)
	}

	_, err = tx.ExecContext(
		ctx,
		`
		INSERT INTO xp_balances (
			actor_type,
			actor_id,
			total_xp	
		)
			VALUES ($1, $2, $3)
			ON CONFLICT (actor_type, actor_id)
			DO UPDATE SET
				total_xp = xp_balances.total_xp + EXCLUDED.total_xp,
				updated_at = NOW()
		`,
		actorType,
		actorID,
		points,
	)
	if err != nil {
		return false, fmt.Errorf("update XP balance: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit XP transaction: %w", err)
	}

	return true, nil
}

func (r *SQLRepository) GetXPBalance(ctx context.Context, actorType XPActorType, actorID uint) (*XPBalance, error) {
	if !validXPActor(actorType, actorID) {
		return nil, ErrInvalidXPActor
	}

	var totalXp int64

	err := r.db.QueryRowContext(
		ctx,
		`
		SELECT total_xp
		FROM xp_balances
		WHERE actor_type = $1
			AND actor_id = $2	
		`,
		actorType,
		actorID,
	).Scan(&totalXp)

	if errors.Is(err, sql.ErrNoRows) {
		totalXp = 0
	} else if err != nil {
		return nil, fmt.Errorf("get XP balance: %w", err)
	}

	return &XPBalance{
		ActorType: actorType,
		ActorID:   actorID,
		TotalXP:   totalXp,
		Stage:     CalculateXPStage(int(totalXp)),
	}, nil
}
