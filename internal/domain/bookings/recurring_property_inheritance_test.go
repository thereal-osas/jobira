package bookings

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/rodrigueghenda/jobira/internal/domain/propertyprofiles"
)

type recurringPropertyJobRepository struct {
	jobs.Repository
	getFn func(context.Context, uint) (*jobs.Job, error)
}

func (m *recurringPropertyJobRepository) GetByID(
	ctx context.Context,
	id uint,
) (*jobs.Job, error) {
	return m.getFn(ctx, id)
}

type recurringPropertyAuthorizer struct {
	getFn func(context.Context, uint, uint) (*propertyprofiles.Property, error)
}

func (m *recurringPropertyAuthorizer) GetByID(
	ctx context.Context,
	requesterID uint,
	propertyID uint,
) (*propertyprofiles.Property, error) {
	return m.getFn(ctx, requesterID, propertyID)
}

func recurringPropertyID(id uint) *uint {
	return &id
}

func TestService_CreateRecurring_PropertyInheritance(t *testing.T) {
	const (
		clientID      uint = 10
		cleanerID     uint = 20
		jobID         uint = 30
		companyID     uint = 40
		propertyID    uint = 50
		applicationID uint = 60
	)

	databaseErr := errors.New("property database unavailable")

	tests := []struct {
		name              string
		company           *uint
		property          *uint
		propertyCompany   *uint
		returnedID        uint
		inactive          bool
		nilProperty       bool
		noAuthorizer      bool
		foreignJob        bool
		propertyErr       error
		jobErr            error
		wantErr           error
		wantPropertyCalls int
		wantCompanyCalls  int
	}{
		{
			name:              "personal_property",
			property:          recurringPropertyID(propertyID),
			wantPropertyCalls: 1,
		},
		{
			name:              "company_property",
			company:           recurringPropertyID(companyID),
			property:          recurringPropertyID(propertyID),
			propertyCompany:   recurringPropertyID(companyID),
			wantPropertyCalls: 1,
			wantCompanyCalls:  1,
		},
		{
			name:         "legacy_personal",
			noAuthorizer: true,
		},
		{
			name:             "legacy_company",
			company:          recurringPropertyID(companyID),
			noAuthorizer:     true,
			wantCompanyCalls: 1,
		},
		{
			name:              "revoked_property_access",
			property:          recurringPropertyID(propertyID),
			propertyErr:       propertyprofiles.ErrForbidden,
			wantErr:           ErrForbidden,
			wantPropertyCalls: 1,
		},
		{
			name:              "deleted_property",
			property:          recurringPropertyID(propertyID),
			propertyErr:       propertyprofiles.ErrPropertyNotFound,
			wantErr:           ErrForbidden,
			wantPropertyCalls: 1,
		},
		{
			name:              "inactive_property_error",
			property:          recurringPropertyID(propertyID),
			propertyErr:       propertyprofiles.ErrPropertyInactive,
			wantErr:           ErrForbidden,
			wantPropertyCalls: 1,
		},
		{
			name:              "inactive_property_record",
			property:          recurringPropertyID(propertyID),
			inactive:          true,
			wantErr:           ErrForbidden,
			wantPropertyCalls: 1,
		},
		{
			name:              "cross_company_property",
			company:           recurringPropertyID(companyID),
			property:          recurringPropertyID(propertyID),
			propertyCompany:   recurringPropertyID(99),
			wantErr:           ErrForbidden,
			wantPropertyCalls: 1,
		},
		{
			name:              "company_property_on_personal_job",
			property:          recurringPropertyID(propertyID),
			propertyCompany:   recurringPropertyID(companyID),
			wantErr:           ErrForbidden,
			wantPropertyCalls: 1,
		},
		{
			name:              "personal_property_on_company_job",
			company:           recurringPropertyID(companyID),
			property:          recurringPropertyID(propertyID),
			wantErr:           ErrForbidden,
			wantPropertyCalls: 1,
		},
		{
			name:         "missing_property_authorizer",
			property:     recurringPropertyID(propertyID),
			noAuthorizer: true,
			wantErr:      ErrForbidden,
		},
		{
			name:     "zero_property_id",
			property: recurringPropertyID(0),
			wantErr:  ErrInvalidInput,
		},
		{
			name:     "zero_company_id",
			company:  recurringPropertyID(0),
			property: recurringPropertyID(propertyID),
			wantErr:  ErrInvalidInput,
		},
		{
			name:              "nil_property_record",
			property:          recurringPropertyID(propertyID),
			nilProperty:       true,
			wantErr:           ErrForbidden,
			wantPropertyCalls: 1,
		},
		{
			name:              "incorrect_property_identity",
			property:          recurringPropertyID(propertyID),
			returnedID:        99,
			wantErr:           ErrForbidden,
			wantPropertyCalls: 1,
		},
		{
			name:              "invalid_property_lookup",
			property:          recurringPropertyID(propertyID),
			propertyErr:       propertyprofiles.ErrInvalidInput,
			wantErr:           ErrInvalidInput,
			wantPropertyCalls: 1,
		},
		{
			name:              "property_database_failure",
			property:          recurringPropertyID(propertyID),
			propertyErr:       databaseErr,
			wantErr:           databaseErr,
			wantPropertyCalls: 1,
		},
		{
			name:       "foreign_job",
			property:   recurringPropertyID(propertyID),
			foreignJob: true,
			wantErr:    ErrForbidden,
		},
		{
			name:     "job_database_failure",
			property: recurringPropertyID(propertyID),
			jobErr:   databaseErr,
			wantErr:  databaseErr,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jobCalls := 0
			propertyCalls := 0
			companyCalls := 0
			bufferCalls := 0
			availabilityCalls := 0
			conflictCalls := 0
			persistCalls := 0

			ownerID := clientID

			if tt.foreignJob {
				ownerID = 99
			}

			jobRepo := &recurringPropertyJobRepository{
				getFn: func(
					ctx context.Context,
					id uint,
				) (*jobs.Job, error) {
					jobCalls++

					if id != jobID {
						t.Fatal("incorrect job identifier")
					}

					if tt.jobErr != nil {
						return nil, tt.jobErr
					}

					return &jobs.Job{
						ID:         jobID,
						ClientID:   ownerID,
						CompanyID:  tt.company,
						PropertyID: tt.property,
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
						t.Fatal("booking buffer changed")
					}

					return false, nil
				},
			}

			service := NewService(
				repo, nil, nil, nil, nil, nil, nil,
			)

			service.SetCompanyAttribution(
				NewCompanyAttributionAdapter(jobRepo, nil),
			)

			service.SetHiringCompanyAuthorizer(
				&recurringHiringCompanyAuthorizerMock{
					authorizeFn: func(
						ctx context.Context,
						id uint,
						userID uint,
					) (bool, error) {
						companyCalls++

						if id != companyID || userID != clientID {
							t.Fatal("incorrect company identifiers")
						}

						return true, nil
					},
				},
			)

			if !tt.noAuthorizer {
				service.SetBookingPropertyAuthorizer(
					&recurringPropertyAuthorizer{
						getFn: func(
							ctx context.Context,
							requesterID uint,
							id uint,
						) (*propertyprofiles.Property, error) {
							propertyCalls++

							if requesterID != clientID || id != propertyID {
								t.Fatal("incorrect property lookup identifiers")
							}

							if tt.propertyErr != nil {
								return nil, tt.propertyErr
							}

							if tt.nilProperty {
								return nil, nil
							}

							returnedID := propertyID

							if tt.returnedID != 0 {
								returnedID = tt.returnedID
							}

							return &propertyprofiles.Property{
								ID:        returnedID,
								CompanyID: tt.propertyCompany,
								IsActive:  !tt.inactive,
							}, nil
						},
					},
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

						if propertyCalls != tt.wantPropertyCalls ||
							companyCalls != tt.wantCompanyCalls {
							t.Fatal("authorisation must precede availability")
						}

						if id != cleanerID {
							t.Fatal("incorrect cleaner identifier")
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

						if id != cleanerID ||
							endAt.Sub(startAt) != 2*time.Hour {
							t.Fatal("incorrect appointment")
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

						if params.ClientID != clientID ||
							params.CleanerID != cleanerID ||
							params.JobID != jobID {
							t.Fatal("incorrect booking identifiers")
						}

						if !sameAttributionCompany(
							params.PropertyID,
							tt.property,
						) {
							t.Fatal("property attribution changed")
						}

						if !sameAttributionCompany(
							params.HiringCompanyID,
							tt.company,
						) {
							t.Fatal("company attribution changed")
						}

						if params.ApplicationID == nil ||
							*params.ApplicationID != applicationID {
							t.Fatal("application attribution changed")
						}

						if len(params.Slots) != 3 ||
							params.BufferMinutes != 30 {
							t.Fatal("incorrect recurring schedule")
						}

						if propertyCalls != tt.wantPropertyCalls ||
							companyCalls != tt.wantCompanyCalls {
							t.Fatal("incorrect authorisation sequence")
						}

						return &RecurringBookingSeriesResponse{
							Series: RecurringBookingSeries{
								ID:         99,
								PropertyID: params.PropertyID,
								ClientID:   clientID,
								CleanerID:  cleanerID,
								JobID:      jobID,
								Status:     "active",
							},
						}, nil
					},
				},
			)

			req := validRecurringTestRequest()
			req.ApplicationID = recurringPropertyID(applicationID)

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

			if jobCalls != 1 ||
				propertyCalls != tt.wantPropertyCalls ||
				companyCalls != tt.wantCompanyCalls {
				t.Fatalf(
					"unexpected lookups: job=%d property=%d company=%d",
					jobCalls,
					propertyCalls,
					companyCalls,
				)
			}

			if tt.wantErr != nil {
				if result != nil ||
					bufferCalls != 0 ||
					availabilityCalls != 0 ||
					conflictCalls != 0 ||
					persistCalls != 0 {
					t.Fatal("denied request produced downstream effects")
				}

				return
			}

			if result == nil || result.Series.ID != 99 {
				t.Fatal("expected successful recurring series")
			}

			if !sameAttributionCompany(
				result.Series.PropertyID,
				tt.property,
			) {
				t.Fatal("incorrect response property")
			}

			if bufferCalls != 1 ||
				availabilityCalls != 3 ||
				conflictCalls != 3 ||
				persistCalls != 1 {
				t.Fatal("incorrect successful execution counts")
			}
		})
	}
}
