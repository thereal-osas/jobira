package subscriptionaccess

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

type familyIntegrationCase struct {
	name     string
	status   string
	eligible bool
	premium  bool
}

func runFamilyIntegrationCases(
	t *testing.T,
	cleaner bool,
	cases []familyIntegrationCase,
) {
	t.Helper()

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			repo := NewSQLRepository(db)
			ctx := context.Background()
			userID := uint(42)
			paidLimit := 0
			if tc.eligible {
				paidLimit = 999999
			}

			mock.ExpectExec("INSERT INTO user_usage").
				WithArgs(userID, sqlmock.AnyArg()).
				WillReturnResult(sqlmock.NewResult(1, 1))

			mock.ExpectExec("INSERT INTO user_daily_access").
				WithArgs(userID, sqlmock.AnyArg()).
				WillReturnResult(sqlmock.NewResult(1, 1))

			expression := postingPaidAccessSQL

			if cleaner {
				expression = cleanerPaidAccessSQL
			}

			queryPattern := regexp.QuoteMeta(
				effectiveSubscriptionStatusSQL,
			) + ".*" + regexp.QuoteMeta(
				expression,
			) + ".*" + regexp.QuoteMeta(
				"LEFT JOIN subscription_plans sp ON sp.id = us.plan_id",
			)

			if cleaner {
				mock.ExpectQuery(queryPattern).
					WithArgs(userID).
					WillReturnRows(
						sqlmock.NewRows([]string{
							"user_id",
							"subscription_status",
							"paid_access_eligible",
							"paid_application_limit",
							"trial_active",
							"application_count",
							"free_application_limit",
							"free_applications_used",
							"applications_today",
							"daily_application_limit",
							"visibility_delay",
						}).AddRow(
							userID,
							tc.status,
							tc.eligible,
							paidLimit,
							false,
							5,
							5, 5,
							5,
							5,
							20,
						),
					)
			} else {
				mock.ExpectQuery(queryPattern).
					WithArgs(userID).
					WillReturnRows(
						sqlmock.NewRows([]string{
							"user_id",
							"subscription_status",
							"paid_access_eligible",
							"paid_job_post_limit",
							"job_post_count",
							"free_job_post_limit",
							"free_job_posts_used",
							"jobs_posted_today",
							"daily_job_post_limit",
						}).AddRow(
							userID,
							tc.status,
							tc.eligible,
							paidLimit,
							5,
							5, 5,
							5,
							5,
						),
					)
			}

			mock.ExpectQuery("FROM platform_access_settings").
				WillReturnRows(
					sqlmock.NewRows([]string{
						"role",
						"account_family",
						"account_status",
						"launch_enabled",
						"launch_started",
						"now",
						"standard_available",
						"paid",
					}).AddRow(
						"cleaner",
						"solo",
						"active",
						false,
						nil,
						time.Now().UTC(),
						false,
						tc.eligible,
					),
				)

			if cleaner {
				status, err := repo.GetCleanerAccessStatus(
					ctx, userID,
				)
				if err != nil {
					t.Fatal(err)
				}

				if status.Premium != tc.premium {
					t.Fatalf(
						"expected premium=%v, got %v",
						tc.premium,
						status.Premium,
					)
				}

				if status.CanApply != tc.premium ||
					status.HasInstantAlerts != tc.premium ||
					status.HasPriorityPlacement != tc.premium ||
					status.HasPremiumProfile != tc.premium ||
					status.HasEarlyJobAccess != tc.premium ||
					status.CanViewClientDetails != tc.premium {
					t.Fatal("unexpected cleaner entitlement")
				}

				if !status.CanViewJobs {
					t.Fatal("basic job visibility was removed")
				}
			} else {
				status, err := repo.GetClientAccessStatus(
					ctx, userID,
				)
				if err != nil {
					t.Fatal(err)
				}

				if status.Premium != tc.premium {
					t.Fatalf(
						"expected premium=%v, got %v",
						tc.premium,
						status.Premium,
					)
				}

				if status.CanPostJob != tc.premium {
					t.Fatal("unexpected posting entitlement")
				}
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestFamilyIntegrationCleanerEligible(t *testing.T) {
	runFamilyIntegrationCases(t, true,
		[]familyIntegrationCase{
			{"eligible_solo", "active", true, true},
			{"eligible_team", "active", true, true},
			{"eligible_company", "active", true, true},
		},
	)
}

func TestFamilyIntegrationCleanerIneligible(t *testing.T) {
	runFamilyIntegrationCases(t, true,
		[]familyIntegrationCase{
			{"wrong_family", "active", false, false},
			{"missing_or_inactive_plan", "active", false, false},
			{"expired", "expired", true, false},
			{"cancelled", "cancelled", true, false},
			{"past_due", "past_due", true, false},
		},
	)
}

func TestFamilyIntegrationPostingEligible(t *testing.T) {
	runFamilyIntegrationCases(t, false,
		[]familyIntegrationCase{
			{"eligible_household", "active", true, true},
			{"eligible_company", "active", true, true},
			{"eligible_recruiter", "active", true, true},
		},
	)
}

func TestFamilyIntegrationPostingIneligible(t *testing.T) {
	runFamilyIntegrationCases(t, false,
		[]familyIntegrationCase{
			{"posting_disabled", "active", false, false},
			{"invalid_plan", "active", false, false},
			{"expired", "expired", true, false},
			{"cancelled", "cancelled", true, false},
			{"past_due", "past_due", true, false},
		},
	)
}
