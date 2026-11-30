package bookings

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/rodrigueghenda/jobira/internal/domain/propertyprofiles"
)

func TestService_Create_PropertyInheritance(t *testing.T) {
	propertyID := uint(40)
	companyID := uint(25)
	otherCompanyID := uint(99)

	databaseErr := errors.New("property database unavailable")

	tests := []struct {
		name         string
		jobProperty  *uint
		jobCompany   *uint
		property     *propertyprofiles.Property
		propertyErr  error
		noAuthorizer bool
		wrongOwner   bool
		wantErr      error
		wantLookups  int
	}{
		{
			name: "legacy personal booking",
		},
		{
			name:       "legacy company booking",
			jobCompany: &companyID,
		},
		{
			name:        "personal property",
			jobProperty: &propertyID,
			property: &propertyprofiles.Property{
				ID:       propertyID,
				IsActive: true,
			},
			wantLookups: 1,
		},
		{
			name:        "company property",
			jobProperty: &propertyID,
			jobCompany:  &companyID,
			property: &propertyprofiles.Property{
				ID:        propertyID,
				CompanyID: &companyID,
				IsActive:  true,
			},
			wantLookups: 1,
		},
		{
			name:        "unauthorised property",
			jobProperty: &propertyID,
			propertyErr: propertyprofiles.ErrForbidden,
			wantErr:     ErrForbidden,
			wantLookups: 1,
		},
		{
			name:        "inactive property",
			jobProperty: &propertyID,
			property: &propertyprofiles.Property{
				ID:       propertyID,
				IsActive: false,
			},
			wantErr:     ErrForbidden,
			wantLookups: 1,
		},
		{
			name:        "cross company property",
			jobProperty: &propertyID,
			jobCompany:  &companyID,
			property: &propertyprofiles.Property{
				ID:        propertyID,
				CompanyID: &otherCompanyID,
				IsActive:  true,
			},
			wantErr:     ErrForbidden,
			wantLookups: 1,
		},
		{
			name:         "missing authorizer",
			jobProperty:  &propertyID,
			noAuthorizer: true,
			wantErr:      ErrForbidden,
		},
		{
			name:        "property lookup failure",
			jobProperty: &propertyID,
			propertyErr: databaseErr,
			wantErr:     databaseErr,
			wantLookups: 1,
		},
		{
			name:        "deleted property",
			jobProperty: &propertyID,
			propertyErr: propertyprofiles.ErrPropertyNotFound,
			wantErr:     ErrForbidden,
			wantLookups: 1,
		},
		{
			name:        "wrong job owner",
			jobProperty: &propertyID,
			wrongOwner:  true,
			wantErr:     ErrForbidden,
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
					ordinaryCalls := 0
					scheduledCalls := 0
					jobReads := 0

					checkBooking := func(booking *Booking) {
						t.Helper()

						if tt.wantErr != nil {
							t.Fatal("rejected property must not reach repository")
						}

						if !equalBookingAttributionID(
							booking.PropertyID,
							tt.jobProperty,
						) {
							t.Fatal("incorrect inherited property ID")
						}

						if !equalBookingAttributionID(
							booking.HiringCompanyID,
							tt.jobCompany,
						) {
							t.Fatal("incorrect inherited company ID")
						}

						if booking.JobID != 10 ||
							booking.ClientID != 5 ||
							booking.CleanerID != 30 {
							t.Fatalf("incorrect booking attribution: %+v", booking)
						}

						if booking.Status != "pending" {
							t.Fatalf("unexpected status: %s", booking.Status)
						}

						if booking.ProviderCompanyID != nil {
							t.Fatal("provider company must remain unset")
						}

						if scheduled {
							if booking.ScheduledAt == nil ||
								booking.ScheduledEndAt == nil {
								t.Fatal("scheduled booking must retain both times")
							}
						} else {
							if booking.ScheduledAt != nil ||
								booking.ScheduledEndAt != nil {
								t.Fatal("unscheduled booking must retain nil times")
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
							checkBooking(booking)
							return nil
						},
						createScheduledFn: func(
							ctx context.Context,
							booking *Booking,
							bufferMinutes int,
						) error {
							scheduledCalls++

							if bufferMinutes != 0 {
								t.Fatalf(
									"unexpected buffer: %d",
									bufferMinutes,
								)
							}

							checkBooking(booking)
							return nil
						},
					}

					jobRepo := &attributionJobRepository{
						getByIDFn: func(
							ctx context.Context,
							id uint,
						) (*jobs.Job, error) {
							jobReads++

							if id != 10 {
								t.Fatalf("unexpected job ID: %d", id)
							}

							ownerID := uint(5)

							if tt.wrongOwner {
								ownerID = 99
							}

							return &jobs.Job{
								ID:         10,
								ClientID:   ownerID,
								CompanyID:  tt.jobCompany,
								PropertyID: tt.jobProperty,
							}, nil
						},
					}

					adapter := NewCompanyAttributionAdapter(
						jobRepo,
						&attributionCompanyRepository{},
					)

					authorizer := &bookingPropertyAuthorizerMock{
						property: tt.property,
						err:      tt.propertyErr,
					}

					service := NewService(
						repo,
						nil,
						nil,
						nil,
						nil,
						nil,
						nil,
					)

					service.SetCompanyAttribution(adapter)

					propertySecurityBufferCalls := 0
					propertySecurityAvailabilityCalls := 0
					propertySecurityConflictCalls := 0

					service.SetAvailabilityChecker(
						&mockRecurringAvailabilityChecker{
							bufferFn: func(
								ctx context.Context,
								cleanerID uint,
							) (int, error) {
								propertySecurityBufferCalls++

								if tt.wantErr != nil {
									t.Fatal("rejected property reached buffer lookup")
								}

								if jobReads != 1 ||
									authorizer.calls != tt.wantLookups {
									t.Fatal("buffer lookup preceded property authorization")
								}

								if cleanerID != 30 {
									t.Fatal("incorrect buffer cleaner ID")
								}

								return 0, nil
							},

							validateFn: func(
								ctx context.Context,
								cleanerID uint,
								startAt time.Time,
								endAt time.Time,
							) error {
								propertySecurityAvailabilityCalls++

								if tt.wantErr != nil {
									t.Fatal("rejected property reached availability")
								}

								if jobReads != 1 ||
									authorizer.calls != tt.wantLookups {
									t.Fatal("availability preceded property authorization")
								}

								if cleanerID != 30 ||
									!endAt.After(startAt) {
									t.Fatal("incorrect availability arguments")
								}

								return nil
							},
						},
					)

					repo.hasScheduleConflictFn = func(
						ctx context.Context,
						cleanerID uint,
						startAt time.Time,
						endAt time.Time,
						excludeBookingID uint,
					) (bool, error) {
						propertySecurityConflictCalls++

						if tt.wantErr != nil {
							t.Fatal("rejected property reached conflict checks")
						}

						if jobReads != 1 ||
							authorizer.calls != tt.wantLookups {
							t.Fatal("conflict check preceded property authorization")
						}

						if cleanerID != 30 ||
							excludeBookingID != 0 ||
							!endAt.After(startAt) {
							t.Fatal("incorrect conflict arguments")
						}

						return false, nil
					}
					service.SetHiringCompanyAuthorizer(
						&recurringHiringCompanyAuthorizerMock{
							authorizeFn: func(
								ctx context.Context,
								id uint,
								userID uint,
							) (bool, error) {
								if tt.jobCompany == nil ||
									id != *tt.jobCompany ||
									userID != 5 {
									t.Fatal("incorrect company authorisation arguments")
								}

								return true, nil
							},
						},
					)

					if !tt.noAuthorizer {
						service.SetBookingPropertyAuthorizer(
							authorizer,
						)
					}

					req := CreateBookingRequest{
						JobID:     10,
						CleanerID: 30,
					}

					if scheduled {
						start := time.Now().Add(48 * time.Hour).UTC()
						end := start.Add(2 * time.Hour)

						req.ScheduledAt = start.Format(time.RFC3339)
						req.ScheduledEndAt = end.Format(time.RFC3339)
					}

					booking, err := service.Create(
						context.Background(),
						5,
						req,
					)

					if tt.wantErr != nil || !scheduled {
						if propertySecurityBufferCalls != 0 ||
							propertySecurityAvailabilityCalls != 0 ||
							propertySecurityConflictCalls != 0 {
							t.Fatal("unexpected scheduling operations")
						}
					} else {
						if propertySecurityBufferCalls != 2 ||
							propertySecurityAvailabilityCalls != 1 ||
							propertySecurityConflictCalls != 1 {
							t.Fatalf(
								"incorrect scheduling calls: buffer=%d availability=%d conflict=%d",
								propertySecurityBufferCalls,
								propertySecurityAvailabilityCalls,
								propertySecurityConflictCalls,
							)
						}
					}

					if !errors.Is(err, tt.wantErr) {
						t.Fatalf(
							"expected error %v, got %v",
							tt.wantErr,
							err,
						)
					}

					if jobReads != 1 {
						t.Fatalf(
							"expected one job lookup, got %d",
							jobReads,
						)
					}

					if authorizer.calls != tt.wantLookups {
						t.Fatalf(
							"expected %d property lookups, got %d",
							tt.wantLookups,
							authorizer.calls,
						)
					}

					if authorizer.calls > 0 {
						if authorizer.userID != 5 ||
							authorizer.propertyID != propertyID {
							t.Fatal("incorrect property authorisation arguments")
						}
					}

					if tt.wantErr != nil {
						if booking != nil {
							t.Fatal("rejected booking must return nil")
						}

						if ordinaryCalls != 0 ||
							scheduledCalls != 0 {
							t.Fatal("rejected booking reached repository")
						}

						return
					}

					if booking == nil || booking.ID != 100 {
						t.Fatalf("expected created booking, got %+v", booking)
					}

					if !equalBookingAttributionID(
						booking.PropertyID,
						tt.jobProperty,
					) {
						t.Fatal("returned booking lost inherited property")
					}

					if !equalBookingAttributionID(
						booking.HiringCompanyID,
						tt.jobCompany,
					) {
						t.Fatal("returned booking lost inherited company")
					}

					if scheduled {
						if scheduledCalls != 1 ||
							ordinaryCalls != 0 {
							t.Fatal("incorrect scheduled repository path")
						}
					} else {
						if ordinaryCalls != 1 ||
							scheduledCalls != 0 {
							t.Fatal("incorrect ordinary repository path")
						}
					}
				})
			}
		})
	}
}
