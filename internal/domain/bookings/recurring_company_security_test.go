package bookings

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/companyaccounts"
)

func TestService_CreateRecurring_CompanySecurity(t *testing.T) {
	const (
		clientID  uint = 10
		cleanerID uint = 20
		jobID     uint = 30
		companyID uint = 40
	)

	databaseErr := errors.New("company database unavailable")

	tests := []struct {
		name          string
		personal      bool
		zeroCompany   bool
		noAuthorizer  bool
		role          string
		status        string
		membershipErr error
		ownershipErr  error
		wantErr       error
		wantLookups   int
	}{
		{
			name:        "active_owner",
			role:        "owner",
			status:      "active",
			wantLookups: 1,
		},
		{
			name:        "active_admin",
			role:        "admin",
			status:      "active",
			wantLookups: 1,
		},
		{
			name:        "active_cleaner_denied",
			role:        "cleaner",
			status:      "active",
			wantErr:     ErrForbidden,
			wantLookups: 1,
		},
		{
			name:        "inactive_owner_denied",
			role:        "owner",
			status:      "inactive",
			wantErr:     ErrForbidden,
			wantLookups: 1,
		},
		{
			name:        "inactive_admin_denied",
			role:        "admin",
			status:      "inactive",
			wantErr:     ErrForbidden,
			wantLookups: 1,
		},
		{
			name:          "removed_member_denied",
			membershipErr: companyaccounts.ErrMemberNotFound,
			wantErr:       ErrForbidden,
			wantLookups:   1,
		},
		{
			name:          "deleted_company_denied",
			membershipErr: companyaccounts.ErrCompanyNotFound,
			wantErr:       ErrForbidden,
			wantLookups:   1,
		},
		{
			name:          "membership_forbidden",
			membershipErr: companyaccounts.ErrForbidden,
			wantErr:       ErrForbidden,
			wantLookups:   1,
		},
		{
			name:          "membership_database_failure",
			membershipErr: databaseErr,
			wantErr:       databaseErr,
			wantLookups:   1,
		},
		{
			name:         "missing_authorizer",
			noAuthorizer: true,
			wantErr:      ErrForbidden,
		},
		{
			name:        "zero_company_id",
			zeroCompany: true,
			wantErr:     ErrInvalidInput,
		},
		{
			name:         "personal_without_authorizer",
			personal:     true,
			noAuthorizer: true,
		},
		{
			name:     "personal_skips_company_lookup",
			personal: true,
		},
		{
			name:         "foreign_job_denied",
			ownershipErr: ErrForbidden,
			wantErr:      ErrForbidden,
		},
		{
			name:        "unknown_member_role_denied",
			role:        "unknown",
			status:      "active",
			wantErr:     ErrForbidden,
			wantLookups: 1,
		},
		{
			name:        "unknown_member_status_denied",
			role:        "admin",
			status:      "unknown",
			wantErr:     ErrForbidden,
			wantLookups: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lookups := 0
			bufferCalls := 0
			availabilityCalls := 0
			conflictCalls := 0
			persistCalls := 0

			var hiringCompanyID *uint

			if !tt.personal {
				id := companyID
				if tt.zeroCompany {
					id = 0
				}
				hiringCompanyID = &id
			}

			companyRepo := &attributionCompanyRepository{
				getMemberFn: func(
					ctx context.Context,
					id uint,
					userID uint,
				) (*companyaccounts.CompanyMember, error) {
					lookups++

					if id != companyID || userID != clientID {
						t.Fatal("incorrect membership identifiers")
					}

					if tt.membershipErr != nil {
						return nil, tt.membershipErr
					}

					return &companyaccounts.CompanyMember{
						ID:        60,
						CompanyID: id,
						UserID:    userID,
						Role:      tt.role,
						Status:    tt.status,
					}, nil
				},
			}

			repo := &mockRepository{
				hasScheduleConflictFn: func(
					ctx context.Context,
					id uint,
					startAt time.Time,
					endAt time.Time,
					excludeID uint,
				) (bool, error) {
					conflictCalls++

					if tt.wantErr != nil {
						t.Fatal("denied request reached conflict check")
					}

					if id != cleanerID || excludeID != 0 {
						t.Fatal("incorrect conflict identifiers")
					}

					if endAt.Sub(startAt) != 180*time.Minute {
						t.Fatal("booking buffer was not preserved")
					}

					return false, nil
				},
			}

			service := NewService(
				repo, nil, nil, nil, nil, nil, nil,
			)

			service.SetCompanyAttribution(
				&mockBookingCompanyAttribution{
					getHiringCompanyIDFn: func(
						ctx context.Context,
						id uint,
						userID uint,
					) (*uint, error) {
						if id != jobID || userID != clientID {
							t.Fatal("incorrect job ownership identifiers")
						}

						return hiringCompanyID, tt.ownershipErr
					},
				},
			)

			if !tt.noAuthorizer {
				service.SetHiringCompanyAuthorizer(
					companyaccounts.NewService(companyRepo),
				)
			}

			service.SetAvailabilityChecker(
				&mockRecurringAvailabilityChecker{
					bufferFn: func(
						ctx context.Context,
						id uint,
					) (int, error) {
						bufferCalls++

						if tt.wantErr != nil {
							t.Fatal("denied request reached buffer lookup")
						}

						if lookups != tt.wantLookups {
							t.Fatal("company authorisation must run first")
						}

						if id != cleanerID {
							t.Fatal("incorrect buffer cleaner ID")
						}

						return 30, nil
					},
					validateFn: func(
						ctx context.Context,
						id uint,
						startAt time.Time,
						endAt time.Time,
					) error {
						availabilityCalls++

						if tt.wantErr != nil {
							t.Fatal("denied request reached availability")
						}

						if id != cleanerID {
							t.Fatal("incorrect availability cleaner ID")
						}

						if endAt.Sub(startAt) != 2*time.Hour {
							t.Fatal("incorrect appointment duration")
						}

						return nil
					},
				},
			)

			service.SetRecurringBookingRepository(
				&mockRecurringBookingRepository{
					createFn: func(
						ctx context.Context,
						params CreateRecurringSeriesParams,
					) (*RecurringBookingSeriesResponse, error) {
						persistCalls++

						if tt.wantErr != nil {
							t.Fatal("denied request reached persistence")
						}

						if lookups != tt.wantLookups {
							t.Fatal("incorrect authorisation order")
						}

						if params.ClientID != clientID ||
							params.CleanerID != cleanerID ||
							params.JobID != jobID {
							t.Fatal("incorrect persistence identifiers")
						}

						if !sameAttributionCompany(
							params.HiringCompanyID,
							hiringCompanyID,
						) {
							t.Fatal("company attribution changed")
						}

						if params.PropertyID != nil {
							t.Fatal("legacy job gained a property")
						}

						if len(params.Slots) != 3 ||
							params.BufferMinutes != 30 {
							t.Fatal("incorrect recurring schedule")
						}

						return &RecurringBookingSeriesResponse{
							Series: RecurringBookingSeries{
								ID:        99,
								ClientID:  clientID,
								CleanerID: cleanerID,
								JobID:     jobID,
								Status:    "active",
							},
						}, nil
					},
				},
			)

			req := validRecurringTestRequest()

			start := time.Now().UTC().AddDate(0, 0, 14)
			req.StartsOn = start.Format("2006-01-02")
			req.EndsOn = start.AddDate(0, 0, 14).Format("2006-01-02")

			result, err := service.CreateRecurring(
				context.Background(),
				clientID,
				req,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("expected %v, got %v", tt.wantErr, err)
			}

			if lookups != tt.wantLookups {
				t.Fatalf(
					"expected %d membership lookups, got %d",
					tt.wantLookups,
					lookups,
				)
			}

			if tt.wantErr != nil {
				if result != nil {
					t.Fatal("denied request returned a result")
				}

				if bufferCalls != 0 ||
					availabilityCalls != 0 ||
					conflictCalls != 0 ||
					persistCalls != 0 {
					t.Fatal("denied request triggered downstream operations")
				}

				return
			}

			if result == nil || result.Series.ID != 99 {
				t.Fatal("expected successful recurring series")
			}

			if bufferCalls != 1 ||
				availabilityCalls != 3 ||
				conflictCalls != 3 ||
				persistCalls != 1 {
				t.Fatalf(
					"unexpected calls: buffer=%d availability=%d conflict=%d persist=%d",
					bufferCalls,
					availabilityCalls,
					conflictCalls,
					persistCalls,
				)
			}
		})
	}
}
