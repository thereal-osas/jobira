package jobalerts

import (
	"context"
	"fmt"
)

// ListActiveForMatching retrieves alerts for eligible active professionals.
// Subscription and optional verification are deliberately not required.
func (r *SQLRepository) ListActiveForMatching(
	ctx context.Context,
) ([]JobAlert, error) {
	const query = `
SELECT
a.id,
a.user_id,
a.location,
a.job_type,
a.minimum_budget,
a.is_active,
a.created_at,
a.updated_at
FROM job_alerts a
INNER JOIN users u
ON u.id = a.user_id
WHERE a.is_active = TRUE
  AND u.account_status = 'active'
  AND (
EXISTS (
SELECT 1
FROM cleaner_profiles cp
WHERE cp.user_id = u.id
)
OR EXISTS (
SELECT 1
FROM company_members cm
INNER JOIN companies c
ON c.id = cm.company_id
WHERE cm.user_id = u.id
  AND cm.status = 'active'
  AND cm.role = 'cleaner'
  AND c.account_type IN (
  'duo',
  'small_team',
  'company'
  )
)
  )
ORDER BY a.id ASC
`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list eligible job alerts: %w", err)
	}
	defer rows.Close()

	alerts := make([]JobAlert, 0)

	for rows.Next() {
		var alert JobAlert

		if err := rows.Scan(
			&alert.ID,
			&alert.UserID,
			&alert.Location,
			&alert.JobType,
			&alert.MinimumBudget,
			&alert.IsActive,
			&alert.CreatedAt,
			&alert.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan eligible job alert: %w", err)
		}

		alerts = append(alerts, alert)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate eligible job alerts: %w", err)
	}

	return alerts, nil
}
