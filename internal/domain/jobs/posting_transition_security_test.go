package jobs

import (
	"context"
	"errors"
	"testing"

	accessdomain "github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
	usagedomain "github.com/rodrigueghenda/jobira/internal/domain/subscriptions/usage"
)

type postingTransitionUsageRepo struct {
	usagedomain.Repository
	used      int
	status    string
	paidLimit int
	failure   error
}

func (r *postingTransitionUsageRepo) CreateIfNotExists(
	ctx context.Context, userID uint,
) error {
	return r.failure
}

func (r *postingTransitionUsageRepo) GetByUserID(
	ctx context.Context, userID uint,
) (*usagedomain.UserUsage, error) {
	return &usagedomain.UserUsage{
		UserID:              userID,
		JobPostCount:        r.used,
		FreeJobPostsUsed:    r.used,
		FreeJobPostLimit:    5,
		MonetisationEnabled: true,
	}, nil
}

func (r *postingTransitionUsageRepo) GetUserSubscriptionAccess(
	ctx context.Context, userID uint,
) (*usagedomain.SubscriptionAccess, error) {
	return &usagedomain.SubscriptionAccess{
		Status:       r.status,
		JobPostLimit: r.paidLimit,
	}, nil
}

type postingTransitionAccessRepo struct {
	accessdomain.Repository
	status  *accessdomain.ClientAccessStatus
	failure error
}

func (r *postingTransitionAccessRepo) GetClientAccessStatus(
	ctx context.Context, userID uint,
) (*accessdomain.ClientAccessStatus, error) {
	return r.status, r.failure
}

type postingTransitionJobRepo struct {
	*MockRepository
	calls    int
	daily    bool
	lifetime bool
}

func (r *postingTransitionJobRepo) CreateWithPostingUsage(
	ctx context.Context, job *Job,
	countDaily bool, countUsage bool,
) error {
	r.calls++
	r.daily = countDaily
	r.lifetime = countUsage
	job.ID = 101
	return nil
}

func TestPostingTransitionSecurity(t *testing.T) {
	dbFailure := errors.New("posting database unavailable")

	cases := []struct {
		name           string
		used           int
		status         string
		paidLimit      int
		currentAllowed bool
		missingAccess  bool
		legacyOnly     bool
		legacyFailure  error
		accessFailure  error
		wantStatus     string
		wantError      error
	}{
		{
			name: "ActiveSubscriberIncluded",
			used: 5, status: "active", paidLimit: 999999,
			currentAllowed: true,
			wantStatus:     StatusOpen,
		},
		{
			name: "CurrentPaidEntitlementOverridesLegacyLimit",
			used: 5, status: "active", paidLimit: 5,
			currentAllowed: true,
			wantStatus:     StatusOpen,
		},
		{
			name: "CurrentDenialRequiresPayment",
			used: 4, status: "past_due",
			currentAllowed: false,
			wantStatus:     StatusPendingPayment,
		},
		{
			name: "FailedPaymentExhaustedFreeAllowance",
			used: 5, status: "past_due",
			currentAllowed: false,
			wantStatus:     StatusPendingPayment,
		},
		{
			name:           "LegacyDatabaseFailure",
			legacyFailure:  dbFailure,
			currentAllowed: true,
			wantError:      dbFailure,
		},
		{
			name: "CurrentAccessDatabaseFailure",
			used: 4, status: "past_due",
			accessFailure: dbFailure,
			wantError:     dbFailure,
		},
		{
			name: "MissingCurrentAccessResult",
			used: 4, status: "past_due",
			missingAccess: true,
			wantError:     ErrInvalidInput,
		},
		{
			name: "LegacyOnlyExhaustedAllowance",
			used: 5, status: "past_due",
			legacyOnly: true,
			wantError:  usagedomain.ErrJobPostLimitReached,
		},
		{
			name: "FailedPaymentRemainingFreeAllowance",
			used: 4, status: "past_due",
			currentAllowed: true,
			wantStatus:     StatusOpen,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &postingTransitionJobRepo{
				MockRepository: &MockRepository{},
			}

			usageService := usagedomain.NewService(
				&postingTransitionUsageRepo{
					used:      tc.used,
					status:    tc.status,
					paidLimit: tc.paidLimit,
					failure:   tc.legacyFailure,
				},
			)

			var accessService *accessdomain.Service

			if !tc.legacyOnly {
				var status *accessdomain.ClientAccessStatus

				if !tc.missingAccess {
					status = &accessdomain.ClientAccessStatus{
						UserID:             5,
						SubscriptionStatus: tc.status,
						Premium:            tc.status == "active",
						CanPostJob:         tc.currentAllowed,
					}
				}

				accessService = accessdomain.NewService(
					&postingTransitionAccessRepo{
						status:  status,
						failure: tc.accessFailure,
					},
				)
			}

			service := NewService(repo, usageService, accessService)

			req := CreateJobRequest{
				Title:       "Posting transition fixture",
				Description: "Security regression fixture",
				Location:    "London",
				JobPurpose:  "commercial_cleaning",
				JobType:     "commercial",
				ListingType: "shift",
				Budget:      100,
			}

			job, err := service.Create(
				context.Background(), 5, req,
			)

			if tc.wantError != nil {
				if !errors.Is(err, tc.wantError) {
					t.Fatalf("expected %v, got %v", tc.wantError, err)
				}

				if job != nil || repo.calls != 0 {
					t.Fatal("rejected request must not create a job")
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if job == nil {
				t.Fatal("expected created job")
			}

			if job.Status != tc.wantStatus {
				t.Fatalf(
					"expected status %s, got %s",
					tc.wantStatus, job.Status,
				)
			}

			if repo.calls != 1 {
				t.Fatalf("expected one transaction, got %d", repo.calls)
			}

			wantCounters := tc.wantStatus == StatusOpen

			if repo.daily != wantCounters ||
				repo.lifetime != wantCounters {
				t.Fatalf(
					"incorrect counter flags: daily=%v lifetime=%v want=%v",
					repo.daily, repo.lifetime, wantCounters,
				)
			}
		})
	}
}
