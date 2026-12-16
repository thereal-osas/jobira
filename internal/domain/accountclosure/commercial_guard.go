package accountclosure

import (
	"context"
	"database/sql"
	"errors"
	"sort"
)

var ErrCommercialActivityUnavailable = errors.New(
	"account unavailable for new commercial activity",
)

func LockActiveCommercialAccounts(
	ctx context.Context,
	tx *sql.Tx,
	userIDs ...uint,
) error {
	if tx == nil || len(userIDs) == 0 {
		return ErrCommercialActivityUnavailable
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	ids := append([]uint(nil), userIDs...)

	for _, id := range ids {
		if id == 0 {
			return ErrCommercialActivityUnavailable
		}
	}

	sort.Slice(ids, func(i, j int) bool {
		return ids[i] < ids[j]
	})

	var previous uint

	for _, id := range ids {
		if id == previous {
			continue
		}

		var state State

		err := tx.QueryRowContext(ctx, `
            SELECT account_status
            FROM users
            WHERE id = $1
            FOR UPDATE
        `, id).Scan(&state)

		if errors.Is(err, sql.ErrNoRows) {
			return ErrCommercialActivityUnavailable
		}

		if err != nil {
			return err
		}

		if !AllowsNewCommercialActivity(state) {
			return ErrCommercialActivityUnavailable
		}

		previous = id
	}

	return nil
}
