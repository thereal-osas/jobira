package bookings

import (
	"context"
	"fmt"
)

func (r *SQLRepository) CountClientConfirmedBookings(ctx context.Context, cleanerID uint,
) (int, error) {
	if cleanerID == 0 {
		return 0, ErrInvalidInput
	}

	const query = `
		SELECT COUNT(*)
		FROM bookings
		WHERE cleaner_id = $1
			AND status = 'closed'
			AND closure_status = 'client_confirmed'
			AND client_confirmed_completion = true
	`

	var count int

	if err := r.db.QueryRowContext(
		ctx,
		query,
		cleanerID,
	).Scan(&count); err != nil {
		return 0, fmt.Errorf(
			"count client-confirmed bookings: %w",
			err,
		)
	}

	return count, nil
}

func (r *SQLRepository) CountRepeatClients(ctx context.Context, cleanerID uint) (int, error) {
	if cleanerID == 0 {
		return 0, ErrInvalidInput
	}

	const query = `
		SELECT COUNT (*)
		FROM (
			SELECT client_id
			FROM bookings
			WHERE cleaner_id = $1
				AND status = 'closed'
				AND closure_status = 'client_confirmed'
				AND client_confirmed_completion = true
			GROUP BY client_id
			HAVING COUNT(*) >= 2
		) AS repeat_clients
	`

	var count int

	if err := r.db.QueryRowContext(
		ctx,
		query,
		cleanerID,
	).Scan(&count); err != nil {
		return 0, fmt.Errorf(
			"count repeat clients: %w",
			err,
		)
	}

	return count, nil
}
