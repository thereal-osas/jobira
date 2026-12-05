package applications

import (
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
)

func TestCommercialLifetimeApplicationsLive(t *testing.T) {
	cases := []struct {
		name       string
		family     string
		role       string
		owner      bool
		historical int
		used       int
		expected   int
		denied     bool
	}{
		{"FiveFreeApplications", "solo", "cleaner", false, 0, 0, 5, false},
		{"ConcurrentLastAllowance", "solo", "cleaner", false, 4, 4, 1, false},
		{"HistoricalPaidActivity", "solo", "cleaner", false, 100, 0, 5, false},
		{"DuoOwner", "duo", "cleaner", true, 0, 0, 5, false},
		{"SmallTeamOwner", "small_team", "cleaner", true, 0, 0, 5, false},
		{"CompanyOwner", "company", "company", true, 0, 0, 5, false},
		{"CompanyNonOwner", "company", "company", false, 0, 0, 0, true},
		{"DuoNonOwner", "duo", "cleaner", false, 0, 0, 0, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, ctx := openAtomicConcurrencyDB(t)

			atomicRollbackExec(t, ctx, db, `
                UPDATE users
                SET role = '`+tc.role+`',
                    account_family = '`+tc.family+`'
                WHERE id = 20
            `)

			if tc.owner {
				if _, err := db.ExecContext(ctx, `
                    INSERT INTO companies (
                        owner_id, name, account_type
                    )
                    VALUES (20, 'Allowance workspace', $1)
                `, tc.family); err != nil {
					t.Fatal(err)
				}
			}

			if _, err := db.ExecContext(ctx, `
                INSERT INTO user_usage (
                    user_id,
                    application_count,
                    free_application_limit,
                    free_applications_used,
                    free_job_post_limit,
                    free_job_posts_used,
                    daily_application_limit,
                    trial_started_at,
                    trial_ends_at,
                    trial_days,
                    monetisation_enabled
                )
                VALUES (
                    20, $1, 5, $2, 2, 0, 5,
                    now() - interval '90 days',
                    now() - interval '76 days',
                    14, true
                )
            `, tc.historical, tc.used); err != nil {
				t.Fatal(err)
			}

			results := runAtomicConcurrentRequests(
				ctx, db,
				[]uint{10, 11, 12, 13, 14, 15, 16, 17},
			)

			if tc.denied {
				assertAtomicConcurrentResults(
					t, results, 0, ErrInvalidInput,
				)
			} else {
				assertAtomicConcurrentResults(
					t, results, tc.expected,
					subscriptionaccess.ErrApplicationLimitReached,
				)

				assertAtomicConcurrentCounters(
					t, ctx, db,
					tc.expected,
					tc.historical+tc.expected,
					tc.expected,
				)
			}

			atomicLiveCount(t, ctx, db, `
                SELECT free_applications_used
                FROM user_usage
                WHERE user_id = 20
            `, tc.used+tc.expected)

			atomicLiveCount(t, ctx, db, `
                SELECT COUNT(*) FROM applications
            `, tc.expected)

			atomicLiveCount(t, ctx, db, `
                SELECT COUNT(*) FROM application_timeline
            `, tc.expected)
		})
	}
}
