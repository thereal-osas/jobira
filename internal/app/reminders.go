package app

import (
	"context"
	"log"
	"time"
)

type bookingReminderProcessor interface {
	ProcessBookingReminders(ctx context.Context, now time.Time) error
}

// RunBookingReminders processes booking reminders every interval
// until ctx is cancelled. It returns immediately when interval is
// zero, which keeps reminders off until the schedule is agreed.
func (a *App) RunBookingReminders(
	ctx context.Context,
	interval time.Duration,
) {
	if a.bookingsService == nil {
		return
	}

	runReminderLoop(
		ctx,
		interval,
		a.bookingsService,
		time.Now,
	)
}

func runReminderLoop(
	ctx context.Context,
	interval time.Duration,
	processor bookingReminderProcessor,
	now func() time.Time,
) {
	if interval <= 0 {
		return
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return

		case <-ticker.C:
			if err := processor.ProcessBookingReminders(
				ctx,
				now(),
			); err != nil && ctx.Err() == nil {
				log.Printf(
					"booking reminders failed: %v",
					err,
				)
			}
		}
	}
}
