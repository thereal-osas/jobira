package jobalerts

import (
	"context"
	"errors"
	"time"
)

var (
	ErrInvalidJobAlertOutboxItem = errors.New("invalid job alert outbox item")
	ErrJobAlertOutboxLeaseLost   = errors.New("job alert outbox lease lost")
)

type JobAlertOutboxItem struct {
	ID          uint
	JobID       uint
	Attempts    int
	LockedUntil time.Time
}

type JobAlertOutboxRepository interface {
	ClaimNext(ctx context.Context, lease time.Duration) (*JobAlertOutboxItem, error)
	MarkCompleted(ctx context.Context, item JobAlertOutboxItem) error
	MarkFailed(ctx context.Context, item JobAlertOutboxItem, reason string) error
}
