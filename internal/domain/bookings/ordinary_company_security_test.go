package bookings

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/companyaccounts"
)

func TestService_Create_CompanySecurity(t *testing.T) {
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

	for _, scheduled := range []bool{false, true} {
		mode := "unscheduled"

		if scheduled {
			mode = "scheduled"
		}

		t.Run(mode, func(t *testing.T) {
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					jobReads := 0
					lookups := 0
					bufferCalls := 0
					availabilityCalls := 0
					conflictCalls := 0
					ordinaryCalls := 0
					scheduledCalls := 0

					var hiringCompanyID *uint

					if !tt.personal {
						id := companyID

						if tt.zeroCompany {
							id = 0
						}

						hiringCompanyID = &id
					}

					checkAuthorized := func() {
						t.Helper()

						if tt.wantErr != nil {
							t.Fatal("denied request reached downstream operation")
						}

						if jobReads != 1 ||
							lookups != tt.wantLookups {
							t.Fatal("authorization must precede downstream operations")
						}
					}

					companyRepo := &attributionCompanyRepository{
						getMemberFn: func(
							ctx context.Context,
							id uint,
							userID uint,
						) (*companyaccounts.CompanyMember, error) {
							lookups++

							if jobReads != 1 {
								t.Fatal("job ownership must be checked first")
							}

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

					start := time.Now().UTC().
						Add(48 * time.Hour).
						Truncate(time.Second)

					end := start.Add(2 * time.Hour)

					checkBooking := func(booking *Booking) {
						t.Helper()
						checkAuthorized()

						if booking.JobID != jobID ||
							booking.ClientID != clientID ||
							booking.CleanerID != cleanerID {
							t.Fatal("incorrect booking identifiers")
						}

						if !sameAttributionCompany(
							booking.HiringCompanyID,
							hiringCompanyID,
						) {
							t.Fatal("incorrect hiring company attribution")
						}

						if booking.PropertyID != nil ||
							booking.ProviderCompanyID != nil {
							t.Fatal("unexpected property or provider attribution")
						}

						if booking.Status != "pending" {
							t.Fatal("incorrect initial booking status")
						}

						if scheduled {
							if booking.ScheduledAt == nil ||
								booking.ScheduledEndAt == nil ||
								!booking.ScheduledAt.Equal(start) ||
								!booking.ScheduledEndAt.Equal(end) {
								t.Fatal("incorrect scheduled times")
							}

							if conflictCalls != 1 ||
								availabilityCalls != 1 {
								t.Fatal("schedule checks must precede persistence")
							}
						} else {
							if booking.ScheduledAt != nil ||
								booking.ScheduledEndAt != nil {
								t.Fatal("unscheduled booking gained schedule")
							}
						}

						booking.ID = 100
					}

					repo := &mockRepository{
						createFn: func(
							ctx context.Context,
							booking *Booking,
						) error {
							ordinaryCalls++

							if scheduled {
								t.Fatal("incorrect ordinary persistence path")
							}

							checkBooking(booking)
							return nil
						},

						createScheduledFn: func(
							ctx context.Context,
							booking *Booking,
							bufferMinutes int,
						) error {
							scheduledCalls++

							if !scheduled {
								t.Fatal("incorrect scheduled persistence path")
							}

							if bufferMinutes != 30 {
								t.Fatal("incorrect persisted booking buffer")
							}

							checkBooking(booking)
							return nil
						},

						hasScheduleConflictFn: func(
							ctx context.Context,
							id uint,
							startAt time.Time,
							endAt time.Time,
							excludeID uint,
						) (bool, error) {
							conflictCalls++
							checkAuthorized()

							if id != cleanerID || excludeID != 0 {
								t.Fatal("incorrect conflict identifiers")
							}

							if !startAt.Equal(start.Add(-30*time.Minute)) ||
								!endAt.Equal(end.Add(30*time.Minute)) {
								t.Fatal("incorrect buffered conflict window")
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
								jobReads++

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
								checkAuthorized()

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
								checkAuthorized()

								if id != cleanerID ||
									!startAt.Equal(start) ||
									!endAt.Equal(end) {
									t.Fatal("incorrect availability arguments")
								}

								return nil
							},
						},
					)

					req := CreateBookingRequest{
						JobID:     jobID,
						CleanerID: cleanerID,
					}

					if scheduled {
						req.ScheduledAt = start.Format(time.RFC3339)
						req.ScheduledEndAt = end.Format(time.RFC3339)
					}

					booking, err := service.Create(
						context.Background(),
						clientID,
						req,
					)

					if !errors.Is(err, tt.wantErr) {
						t.Fatalf(
							"expected error %v, got %v",
							tt.wantErr,
							err,
						)
					}

					if jobReads != 1 {
						t.Fatalf("expected one job read, got %d", jobReads)
					}

					if lookups != tt.wantLookups {
						t.Fatalf(
							"expected %d company lookups, got %d",
							tt.wantLookups,
							lookups,
						)
					}

					if tt.wantErr != nil {
						if booking != nil {
							t.Fatal("denied request returned booking")
						}

						if bufferCalls != 0 ||
							availabilityCalls != 0 ||
							conflictCalls != 0 ||
							ordinaryCalls != 0 ||
							scheduledCalls != 0 {
							t.Fatal("denied request triggered downstream operations")
						}

						return
					}

					if booking == nil || booking.ID != 100 {
						t.Fatal("expected successful booking")
					}

					if scheduled {
						if bufferCalls != 2 ||
							availabilityCalls != 1 ||
							conflictCalls != 1 ||
							scheduledCalls != 1 ||
							ordinaryCalls != 0 {
							t.Fatalf(
								"incorrect scheduled calls: buffer=%d availability=%d conflict=%d scheduled=%d ordinary=%d",
								bufferCalls,
								availabilityCalls,
								conflictCalls,
								scheduledCalls,
								ordinaryCalls,
							)
						}
					} else {
						if bufferCalls != 0 ||
							availabilityCalls != 0 ||
							conflictCalls != 0 ||
							scheduledCalls != 0 ||
							ordinaryCalls != 1 {
							t.Fatal("incorrect unscheduled operations")
						}
					}
				})
			}
		})
	}
}
