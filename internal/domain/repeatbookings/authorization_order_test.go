package repeatbookings

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/companyaccounts"
	"github.com/rodrigueghenda/jobira/internal/domain/propertyprofiles"
)

func TestBookingAgain_AuthorizationOrder(t *testing.T) {
	companyID := uint(25)
	propertyID := uint(40)
	otherCompanyID := uint(99)
	zeroID := uint(0)

	databaseErr := errors.New("authorization database unavailable")

	tests := []struct {
		name                      string
		personal                  bool
		legacy                    bool
		foreignOwner              bool
		invalidStatus             bool
		missingCompanyAuthorizer  bool
		missingPropertyAuthorizer bool
		zeroCompany               bool
		zeroProperty              bool
		companyDenied             bool
		companyErr                error
		propertyErr               error
		inactiveProperty          bool
		missingProperty           bool
		wrongPropertyID           bool
		wrongCompany              bool
		wantErr                   error
		wantCompanyCalls          int
		wantPropertyCalls         int
	}{
		{
			name:              "authorized_company_property",
			wantCompanyCalls:  1,
			wantPropertyCalls: 1,
		},
		{
			name:              "authorized_personal_property",
			personal:          true,
			wantPropertyCalls: 1,
		},
		{
			name:             "authorized_legacy_company",
			legacy:           true,
			wantCompanyCalls: 1,
		},
		{
			name:     "authorized_legacy_personal",
			personal: true,
			legacy:   true,
		},
		{
			name:         "foreign_booking_owner",
			foreignOwner: true,
			wantErr:      ErrForbidden,
		},
		{
			name:          "invalid_booking_status",
			invalidStatus: true,
			wantErr:       ErrInvalidInput,
		},
		{
			name:             "revoked_company_permission",
			companyDenied:    true,
			wantErr:          ErrForbidden,
			wantCompanyCalls: 1,
		},
		{
			name:             "removed_company_member",
			companyErr:       companyaccounts.ErrMemberNotFound,
			wantErr:          ErrForbidden,
			wantCompanyCalls: 1,
		},
		{
			name:             "deleted_company",
			companyErr:       companyaccounts.ErrCompanyNotFound,
			wantErr:          ErrForbidden,
			wantCompanyCalls: 1,
		},
		{
			name:             "company_database_failure",
			companyErr:       databaseErr,
			wantErr:          databaseErr,
			wantCompanyCalls: 1,
		},
		{
			name:                     "missing_company_authorizer",
			missingCompanyAuthorizer: true,
			wantErr:                  ErrForbidden,
		},
		{
			name:        "invalid_company_id",
			zeroCompany: true,
			wantErr:     ErrInvalidInput,
		},
		{
			name:              "revoked_property_access",
			propertyErr:       propertyprofiles.ErrForbidden,
			wantErr:           ErrForbidden,
			wantCompanyCalls:  1,
			wantPropertyCalls: 1,
		},
		{
			name:              "deleted_property",
			propertyErr:       propertyprofiles.ErrPropertyNotFound,
			wantErr:           ErrForbidden,
			wantCompanyCalls:  1,
			wantPropertyCalls: 1,
		},
		{
			name:              "inactive_property_error",
			propertyErr:       propertyprofiles.ErrPropertyInactive,
			wantErr:           ErrForbidden,
			wantCompanyCalls:  1,
			wantPropertyCalls: 1,
		},
		{
			name:              "inactive_property_record",
			inactiveProperty:  true,
			wantErr:           ErrForbidden,
			wantCompanyCalls:  1,
			wantPropertyCalls: 1,
		},
		{
			name:              "nil_property_record",
			missingProperty:   true,
			wantErr:           ErrForbidden,
			wantCompanyCalls:  1,
			wantPropertyCalls: 1,
		},
		{
			name:              "wrong_property_id",
			wrongPropertyID:   true,
			wantErr:           ErrForbidden,
			wantCompanyCalls:  1,
			wantPropertyCalls: 1,
		},
		{
			name:              "cross_company_property",
			wrongCompany:      true,
			wantErr:           ErrForbidden,
			wantCompanyCalls:  1,
			wantPropertyCalls: 1,
		},
		{
			name:                      "missing_property_authorizer",
			missingPropertyAuthorizer: true,
			wantErr:                   ErrForbidden,
			wantCompanyCalls:          1,
		},
		{
			name:              "property_database_failure",
			propertyErr:       databaseErr,
			wantErr:           databaseErr,
			wantCompanyCalls:  1,
			wantPropertyCalls: 1,
		},
		{
			name:             "invalid_property_id",
			zeroProperty:     true,
			wantErr:          ErrInvalidInput,
			wantCompanyCalls: 1,
		},
		{
			name:              "revoked_personal_property",
			personal:          true,
			propertyErr:       propertyprofiles.ErrForbidden,
			wantErr:           ErrForbidden,
			wantPropertyCalls: 1,
		},
		{
			name:             "revoked_legacy_company",
			legacy:           true,
			companyDenied:    true,
			wantErr:          ErrForbidden,
			wantCompanyCalls: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			originCalls := 0
			companyCalls := 0
			propertyCalls := 0
			transactionCalls := 0

			original := &BookingSnapshot{
				ID:        12,
				JobID:     10,
				ClientID:  5,
				CleanerID: 30,
				Status:    "completed",
			}

			if !tt.personal {
				original.HiringCompanyID = &companyID
			}

			if !tt.legacy {
				original.PropertyID = &propertyID
			}

			if tt.zeroCompany {
				original.HiringCompanyID = &zeroID
			}

			if tt.zeroProperty {
				original.PropertyID = &zeroID
			}

			if tt.foreignOwner {
				original.ClientID = 99
			}

			if tt.invalidStatus {
				original.Status = "pending"
			}

			repo := &mockRepository{
				getOriginBookingFn: func(
					ctx context.Context,
					id uint,
				) (*BookingSnapshot, error) {
					originCalls++

					if id != 12 {
						t.Fatal("incorrect original booking ID")
					}

					return original, nil
				},

				createBookAgainTransactionFn: func(
					ctx context.Context,
					input BookAgainTransaction,
				) (*RepeatBookingRequest, error) {
					transactionCalls++

					if tt.wantErr != nil {
						t.Fatal("unauthorized transaction attempted")
					}

					if companyCalls != tt.wantCompanyCalls ||
						propertyCalls != tt.wantPropertyCalls {
						t.Fatal("transaction preceded authorization")
					}

					if input.OriginalBookingID != 12 ||
						input.ClientID != 5 ||
						input.CleanerID != 30 ||
						input.JobID != 10 {
						t.Fatal("incorrect transaction identifiers")
					}

					if !samePropertyCompany(
						input.HiringCompanyID,
						original.HiringCompanyID,
					) || !samePropertyCompany(
						input.PropertyID,
						original.PropertyID,
					) {
						t.Fatal("incorrect inherited attribution")
					}

					return &RepeatBookingRequest{
						ID: 100,
					}, nil
				},

				createRepeatBookingsFn: func(
					ctx context.Context,
					booking *BookingSnapshot,
					start time.Time,
					end time.Time,
				) (uint, error) {
					t.Fatal("legacy booking persistence attempted")
					return 0, nil
				},

				createBookAgainRequestFn: func(
					ctx context.Context,
					request *RepeatBookingRequest,
				) error {
					t.Fatal("non-atomic request persistence attempted")
					return nil
				},
			}

			var blockChecker BlockChecker
			var availabilityChecker AvailabilityChecker

			if tt.wantErr != nil {
				blockChecker = &authorizationOrderBlockGuard{t: t}
				availabilityChecker = &authorizationOrderAvailabilityGuard{}
			}

			service := NewService(
				repo,
				nil,
				blockChecker,
				availabilityChecker,
			)

			if !tt.missingCompanyAuthorizer {
				service.SetCompanyAuthorizer(
					&atomicCompanyAuthorizerMock{
						authorizeFn: func(
							ctx context.Context,
							id uint,
							userID uint,
						) (bool, error) {
							companyCalls++

							if originCalls != 1 ||
								propertyCalls != 0 {
								t.Fatal("incorrect company authorization order")
							}

							if id != companyID || userID != 5 {
								t.Fatal("incorrect company authorization arguments")
							}

							return !tt.companyDenied, tt.companyErr
						},
					},
				)
			}

			if !tt.missingPropertyAuthorizer {
				service.SetPropertyAuthorizer(
					&atomicPropertyAuthorizerMock{
						getFn: func(
							ctx context.Context,
							userID uint,
							id uint,
						) (*propertyprofiles.Property, error) {
							propertyCalls++

							if originCalls != 1 ||
								companyCalls != tt.wantCompanyCalls {
								t.Fatal("incorrect property authorization order")
							}

							if userID != 5 || id != propertyID {
								t.Fatal("incorrect property authorization arguments")
							}

							if tt.propertyErr != nil {
								return nil, tt.propertyErr
							}

							if tt.missingProperty {
								return nil, nil
							}

							property := &propertyprofiles.Property{
								ID:        propertyID,
								CompanyID: original.HiringCompanyID,
								IsActive:  !tt.inactiveProperty,
							}

							if tt.wrongPropertyID {
								property.ID = 999
							}

							if tt.wrongCompany {
								property.CompanyID = &otherCompanyID
							}

							return property, nil
						},
					},
				)
			}

			start := time.Now().UTC().
				Add(48 * time.Hour).
				Truncate(time.Second)

			req := BookingAgainRequest{
				ScheduledAt: start.Format(time.RFC3339),
				ScheduledEndAt: start.Add(2 * time.Hour).
					Format(time.RFC3339),
				Message: "Repeat booking security test",
			}

			result, err := service.BookingAgain(
				context.Background(),
				12,
				5,
				req,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected error %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if originCalls != 1 ||
				companyCalls != tt.wantCompanyCalls ||
				propertyCalls != tt.wantPropertyCalls {
				t.Fatalf(
					"incorrect calls: origin=%d company=%d property=%d",
					originCalls,
					companyCalls,
					propertyCalls,
				)
			}

			if tt.wantErr != nil {
				if result != nil || transactionCalls != 0 {
					t.Fatal("denied booking reached persistence")
				}

				return
			}

			if result == nil ||
				result.ID != 100 ||
				transactionCalls != 1 {
				t.Fatal("authorized booking failed")
			}
		})
	}
}

type authorizationOrderBlockGuard struct {
	BlockChecker
	t *testing.T
}

func (g *authorizationOrderBlockGuard) IsBlocked(
	ctx context.Context,
	userID uint,
	cleanerID uint,
) (bool, error) {
	g.t.Helper()
	g.t.Fatal("unauthorized request reached cleaner blocking checks")
	return false, nil
}

// The embedded interface is intentionally nil.
// Any unexpected availability method call fails the test.
type authorizationOrderAvailabilityGuard struct {
	AvailabilityChecker
}
