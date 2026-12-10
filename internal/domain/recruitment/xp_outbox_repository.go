package recruitment

import (
	"context"
	"errors"
	"time"
)

var (
	ErrXPOutboxClaimLost = errors.New(
		"recruitment XP outbox claim is no longer owned",
	)
	ErrInvalidXPOutboxItem = errors.New(
		"invalid recruitment XP outbox item",
	)
)

type XPOutboxItem struct {
	ID              uint
	HiringOutcomeID uint
	HiringCompanyID uint
	CandidateID     uint
	Attempts        int
	LockedUntil     time.Time
}

type XPOutboxRepository interface {
	ClaimNext(ctx context.Context, lease time.Duration) (*XPOutboxItem, error)
	MarkCompleted(ctx context.Context, item XPOutboxItem) error
	MarkFailed(ctx context.Context, item XPOutboxItem, reason string) error
}
