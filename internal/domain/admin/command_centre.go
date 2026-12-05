package admin

import (
	"context"
	"database/sql"
	"time"
)

type CommandCentreRepository struct {
	db *sql.DB
}

func NewCommandCentreRepository(db *sql.DB) *CommandCentreRepository {
	return &CommandCentreRepository{db: db}
}

type CommandCentreAccounts struct {
	Total         int64            `json:"total"`
	Enabled       int64            `json:"enabled"`
	Suspended     int64            `json:"suspended"`
	NewLast7Days  int64            `json:"new_last_7_days"`
	NewLast30Days int64            `json:"new_last_30_days"`
	ByFamily      map[string]int64 `json:"by_family"`
}

type CommandCentreMarketplace struct {
	Companies    int64 `json:"companies"`
	Jobs         int64 `json:"jobs"`
	Applications int64 `json:"applications"`
	Bookings     int64 `json:"bookings"`
}

type CommandCentreOverview struct {
	Revenue     CommandCentreRevenue     `json:"revenue"`
	Activity    CommandCentreActivity    `json:"activity"`
	Moderation  CommandCentreModeration  `json:"moderation"`
	GeneratedAt time.Time                `json:"generated_at"`
	Accounts    CommandCentreAccounts    `json:"accounts"`
	Marketplace CommandCentreMarketplace `json:"marketplace"`
}

const commandCentreAccountsSQL = `
SELECT
    COUNT(*),
    COUNT(*) FILTER (WHERE account_status = 'active'),
    COUNT(*) FILTER (WHERE account_status = 'suspended'),
    COUNT(*) FILTER (
        WHERE created_at >= $1::timestamp - INTERVAL '7 days'
        AND created_at <= $1::timestamp
    ),
    COUNT(*) FILTER (
        WHERE created_at >= $1::timestamp - INTERVAL '30 days'
        AND created_at <= $1::timestamp
    )
FROM users
WHERE role <> 'admin'
`

const commandCentreFamiliesSQL = `
SELECT
    COALESCE(NULLIF(BTRIM(account_family), ''), 'unclassified'),
    COUNT(*)
FROM users
WHERE role <> 'admin'
GROUP BY 1
ORDER BY 1
`

const commandCentreMarketplaceSQL = `
SELECT
    (SELECT COUNT(*) FROM companies),
    (SELECT COUNT(*) FROM jobs),
    (SELECT COUNT(*) FROM applications),
    (SELECT COUNT(*) FROM bookings)
`

func (r *CommandCentreRepository) Overview(
	ctx context.Context,
) (*CommandCentreOverview, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	result := &CommandCentreOverview{
		Accounts: CommandCentreAccounts{
			ByFamily: map[string]int64{},
		},
	}

	if err := tx.QueryRowContext(ctx,
		`SELECT transaction_timestamp()`,
	).Scan(&result.GeneratedAt); err != nil {
		return nil, err
	}

	result.GeneratedAt = result.GeneratedAt.UTC()

	asOf := result.GeneratedAt.Format("2006-01-02 15:04:05.999999")

	if err := tx.QueryRowContext(
		ctx, commandCentreAccountsSQL, asOf,
	).Scan(
		&result.Accounts.Total,
		&result.Accounts.Enabled,
		&result.Accounts.Suspended,
		&result.Accounts.NewLast7Days,
		&result.Accounts.NewLast30Days,
	); err != nil {
		return nil, err
	}

	rows, err := tx.QueryContext(ctx, commandCentreFamiliesSQL)
	if err != nil {
		return nil, err
	}

	for rows.Next() {
		var family string
		var count int64

		if err := rows.Scan(&family, &count); err != nil {
			rows.Close()
			return nil, err
		}

		result.Accounts.ByFamily[family] = count
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}

	if err := rows.Close(); err != nil {
		return nil, err
	}

	if err := tx.QueryRowContext(
		ctx, commandCentreMarketplaceSQL,
	).Scan(
		&result.Marketplace.Companies,
		&result.Marketplace.Jobs,
		&result.Marketplace.Applications,
		&result.Marketplace.Bookings,
	); err != nil {
		return nil, err
	}

	if err := populateCommandCentreMetrics(
		ctx, tx, asOf, result,
	); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return result, nil
}
