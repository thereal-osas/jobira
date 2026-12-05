package jobs_test

import (
	"context"
	"sync"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
)

func TestCommercialLifetimePostingLive(t *testing.T) {
	cases := []struct {
		name         string
		historical   int
		used         int
		paid         bool
		expectedOpen int
		expectedUsed int
	}{
		{"TwoFreePosts", 0, 0, false, 2, 2},
		{"ConcurrentLastFreePost", 1, 1, false, 1, 2},
		{"HistoricalPaidPosts", 100, 0, false, 2, 2},
		{"PaidPreservesAllowance", 100, 1, true, 6, 1},
		{"FailedSubscriptionFallback", 100, 1, false, 1, 2},
		{"ExhaustedRequiresPayment", 100, 2, false, 0, 2},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := preparePostingFailure(t, tc.historical, 0)

			postingFailureExec(t, db, `
                UPDATE user_usage
                SET free_job_post_limit = 2,
                    free_job_posts_used = $1
                WHERE user_id = 7
            `, tc.used)

			if !tc.paid {
				markPostingFailure(t, db)
			}

			ctx := context.Background()
			repo := jobs.NewSQLRepository(db)

			type result struct {
				job *jobs.Job
				err error
			}

			results := make(chan result, 6)
			start := make(chan struct{})
			var workers sync.WaitGroup

			for i := 0; i < 6; i++ {
				workers.Add(1)

				go func() {
					defer workers.Done()

					job := &jobs.Job{
						ClientID:    7,
						Title:       "Commercial allowance fixture",
						Description: "Isolated allowance test",
						Location:    "London",
						JobType:     "domestic",
						ListingType: "shift",
						JobPurpose:  "personal_cleaning",
						Budget:      50,
						Status:      "open",
					}

					<-start

					err := repo.CreateWithPostingUsage(
						ctx, job, true, true,
					)

					results <- result{job, err}
				}()
			}

			close(start)
			workers.Wait()
			close(results)

			open := 0
			pending := 0

			for result := range results {
				if result.err != nil {
					t.Fatal(result.err)
				}

				if result.job.ID == 0 {
					t.Fatal("Missing persisted job ID")
				}

				switch result.job.Status {
				case "open":
					open++
				case "pending_payment":
					pending++
				default:
					t.Fatalf(
						"Unexpected job status: %s",
						result.job.Status,
					)
				}
			}

			if open != tc.expectedOpen ||
				pending != 6-tc.expectedOpen {
				t.Fatalf(
					"Open=%d pending=%d expected open=%d",
					open, pending, tc.expectedOpen,
				)
			}

			var used, total, daily, storedOpen, storedPending int

			err := db.QueryRow(`
                SELECT free_job_posts_used, job_post_count
                FROM user_usage WHERE user_id = 7
            `).Scan(&used, &total)

			if err != nil {
				t.Fatal(err)
			}

			err = db.QueryRow(`
                SELECT jobs_posted_today
                FROM user_daily_access
                WHERE user_id = 7
                  AND access_date = CURRENT_DATE
            `).Scan(&daily)

			if err != nil {
				t.Fatal(err)
			}

			err = db.QueryRow(`
                SELECT
                    COUNT(*) FILTER (WHERE status = 'open'),
                    COUNT(*) FILTER (WHERE status = 'pending_payment')
                FROM jobs WHERE client_id = 7
            `).Scan(&storedOpen, &storedPending)

			if err != nil {
				t.Fatal(err)
			}

			if used != tc.expectedUsed ||
				total != tc.historical+tc.expectedOpen ||
				daily != tc.expectedOpen ||
				storedOpen != open ||
				storedPending != pending {
				t.Fatalf(
					"Incorrect counters: free=%d total=%d daily=%d open=%d pending=%d",
					used, total, daily, storedOpen, storedPending,
				)
			}
		})
	}
}
