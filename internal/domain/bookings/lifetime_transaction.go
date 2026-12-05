package bookings

import (
	"context"
	"database/sql"
	"fmt"

	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
)

func awardLifetimeBookingRewardsTx(
	ctx context.Context,
	tx *sql.Tx,
	bookingID uint,
) error {
	if !lifetimeBookingRewardsReleased {
		return nil
	}

	var cleanerID uint
	var companyID sql.NullInt64
	var rating int
	var repeat bool

	err := tx.QueryRowContext(ctx, `
        SELECT
            b.cleaner_id,
            b.provider_company_id,
            b.client_rating,
            EXISTS (
                SELECT 1
                FROM repeat_booking_requests r
                WHERE r.new_booking_id = b.id
            )
        FROM bookings b
        WHERE b.id = $1
          AND b.status = 'closed'
          AND b.closure_status = 'client_confirmed'
          AND b.client_confirmed_completion = true
    `, bookingID).Scan(
		&cleanerID,
		&companyID,
		&rating,
		&repeat,
	)

	if err != nil {
		return err
	}

	type actor struct {
		kind   reputationdomain.XPActorType
		id     uint
		column string
	}

	actors := []actor{
		{
			reputationdomain.XPActorCleaner,
			cleanerID,
			"cleaner_id",
		},
	}

	if companyID.Valid && companyID.Int64 > 0 {
		actors = append(actors, actor{
			reputationdomain.XPActorCompany,
			uint(companyID.Int64),
			"provider_company_id",
		})
	}

	for _, a := range actors {
		lockKey := fmt.Sprintf(
			"jobira:lifetime-xp:%s:%d", a.kind, a.id,
		)

		if _, err := tx.ExecContext(ctx, `
            SELECT pg_advisory_xact_lock(
                hashtextextended($1,0)
            )
        `, lockKey); err != nil {
			return err
		}

		var completed int64

		query := `
            SELECT COUNT(*)
            FROM bookings
            WHERE ` + a.column + ` = $1
              AND status = 'closed'
              AND closure_status = 'client_confirmed'
              AND client_confirmed_completion = true
        `

		if err := tx.QueryRowContext(
			ctx, query, a.id,
		).Scan(&completed); err != nil {
			return err
		}

		input := reputationdomain.LifetimeBookingReward{
			ActorType:         a.kind,
			ActorID:           a.id,
			BookingID:         bookingID,
			ClientConfirmed:   true,
			Rating:            rating,
			RepeatBooking:     repeat,
			CompletedBookings: completed,
		}

		for _, event := range reputationdomain.LifetimeBookingEvents(input) {
			if _, err := reputationdomain.AwardLifetimeEventTx(
				ctx, tx, a.kind, a.id, event, bookingID,
			); err != nil {
				return err
			}
		}
	}

	return nil
}
