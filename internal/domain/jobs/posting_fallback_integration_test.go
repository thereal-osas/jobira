package jobs_test

import (
	"context"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
	"github.com/rodrigueghenda/jobira/internal/domain/subscriptions/usage"
)

func TestLivePostingFallback(t *testing.T) {
	cases := []struct {
		name         string
		lifetime     int
		daily        int
		failed       bool
		wantStatus   string
		wantLifetime int
		wantDaily    int
	}{
		{
			name:         "ActiveSubscriber",
			lifetime:     5,
			daily:        5,
			wantStatus:   "open",
			wantLifetime: 6,
			wantDaily:    6,
		},
		{
			name:         "FailedRemainingFree",
			lifetime:     4,
			daily:        1,
			failed:       true,
			wantStatus:   "open",
			wantLifetime: 5,
			wantDaily:    2,
		},
		{
			name:         "FailedExhaustedLifetime",
			lifetime:     5,
			daily:        1,
			failed:       true,
			wantStatus:   "pending_payment",
			wantLifetime: 5,
			wantDaily:    1,
		},
		{
			name:         "FailedExhaustedDaily",
			lifetime:     4,
			daily:        5,
			failed:       true,
			wantStatus:   "pending_payment",
			wantLifetime: 4,
			wantDaily:    5,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := preparePostingFailure(
				t, tc.lifetime, tc.daily,
			)

			ctx := context.Background()

			if tc.failed {
				markPostingFailure(t, db)
			}

			assertPostingFailureCounters(
				t, db, tc.lifetime, tc.daily, 0,
			)

			service := jobs.NewService(
				jobs.NewSQLRepository(db),
				usage.NewService(
					usage.NewSQLRepository(db),
				),
				subscriptionaccess.NewService(
					subscriptionaccess.NewSQLRepository(db),
				),
			)

			job, err := service.Create(
				ctx,
				7,
				jobs.CreateJobRequest{
					Title:       "Live fallback domestic clean",
					Description: "Live posting security fixture",
					Location:    "London",
					JobType:     "domestic",
					ListingType: "shift",
					JobPurpose:  "personal_cleaning",
					Budget:      50,
				},
			)

			if err != nil {
				t.Fatal(err)
			}

			if job == nil || job.ID == 0 {
				t.Fatal("expected persisted job")
			}

			if job.Status != tc.wantStatus {
				t.Fatalf(
					"expected %s, got %s",
					tc.wantStatus, job.Status,
				)
			}

			var storedStatus string

			err = db.QueryRow(`
                SELECT status FROM jobs
                WHERE id = $1 AND client_id = 7
            `, job.ID).Scan(&storedStatus)

			if err != nil {
				t.Fatal(err)
			}

			if storedStatus != tc.wantStatus {
				t.Fatalf(
					"stored status mismatch: %s",
					storedStatus,
				)
			}

			assertPostingFailureCounters(
				t, db,
				tc.wantLifetime,
				tc.wantDaily,
				1,
			)

			if tc.failed {
				markPostingFailure(t, db)

				assertPostingFailureCounters(
					t, db,
					tc.wantLifetime,
					tc.wantDaily,
					1,
				)
			}

			if tc.wantStatus == "pending_payment" {
				var openJobs int

				err = db.QueryRow(`
                    SELECT COUNT(*) FROM jobs
                    WHERE client_id = 7
                      AND status = 'open'
                `).Scan(&openJobs)

				if err != nil {
					t.Fatal(err)
				}

				if openJobs != 0 {
					t.Fatal("unpaid job became open")
				}
			}
		})
	}
}
