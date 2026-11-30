package repeatbookings

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/companyaccounts"
	"github.com/rodrigueghenda/jobira/internal/domain/propertyprofiles"
)

type repeatCompanyMembershipRepository struct {
	companyaccounts.Repository

	getMemberFn func(
		context.Context,
		uint,
		uint,
	) (*companyaccounts.CompanyMember, error)
}

func (r *repeatCompanyMembershipRepository) GetMember(
	ctx context.Context,
	companyID uint,
	userID uint,
) (*companyaccounts.CompanyMember, error) {
	return r.getMemberFn(ctx, companyID, userID)
}

func TestService_BookingAgain_CompanySecurity(t *testing.T) {
	databaseError := errors.New("membership database unavailable")

	tests := []struct {
		name                     string
		companyID                *uint
		propertyID               *uint
		role                     string
		status                   string
		membershipError          error
		propertyError            error
		missingAuthorizer        bool
		wrongClient              bool
		expectedError            error
		expectedMembershipChecks int
		expectedPropertyChecks   int
		expectedTransactions     int
	}{
		{
			name:                     "active_owner_legacy_booking",
			companyID:                atomicPropertyID(25),
			role:                     "owner",
			status:                   "active",
			expectedMembershipChecks: 1,
			expectedTransactions:     1,
		},
		{
			name:                     "active_admin_legacy_booking",
			companyID:                atomicPropertyID(25),
			role:                     "admin",
			status:                   "active",
			expectedMembershipChecks: 1,
			expectedTransactions:     1,
		},
		{
			name:                     "active_cleaner_denied",
			companyID:                atomicPropertyID(25),
			role:                     "cleaner",
			status:                   "active",
			expectedError:            ErrForbidden,
			expectedMembershipChecks: 1,
		},
		{
			name:                     "inactive_admin_denied",
			companyID:                atomicPropertyID(25),
			role:                     "admin",
			status:                   "inactive",
			expectedError:            ErrForbidden,
			expectedMembershipChecks: 1,
		},
		{
			name:                     "inactive_owner_denied",
			companyID:                atomicPropertyID(25),
			role:                     "owner",
			status:                   "inactive",
			expectedError:            ErrForbidden,
			expectedMembershipChecks: 1,
		},
		{
			name:                     "removed_member_denied",
			companyID:                atomicPropertyID(25),
			membershipError:          companyaccounts.ErrMemberNotFound,
			expectedError:            ErrForbidden,
			expectedMembershipChecks: 1,
		},
		{
			name:                     "deleted_company_denied",
			companyID:                atomicPropertyID(25),
			membershipError:          companyaccounts.ErrCompanyNotFound,
			expectedError:            ErrForbidden,
			expectedMembershipChecks: 1,
		},
		{
			name:                     "membership_forbidden",
			companyID:                atomicPropertyID(25),
			membershipError:          companyaccounts.ErrForbidden,
			expectedError:            ErrForbidden,
			expectedMembershipChecks: 1,
		},
		{
			name:                     "membership_database_failure",
			companyID:                atomicPropertyID(25),
			membershipError:          databaseError,
			expectedError:            databaseError,
			expectedMembershipChecks: 1,
		},
		{
			name:              "missing_company_authorizer",
			companyID:         atomicPropertyID(25),
			missingAuthorizer: true,
			expectedError:     ErrForbidden,
		},
		{
			name:          "zero_company_id",
			companyID:     atomicPropertyID(0),
			expectedError: ErrInvalidInput,
		},
		{
			name:                 "personal_booking_without_company_authorizer",
			missingAuthorizer:    true,
			expectedTransactions: 1,
		},
		{
			name:                 "personal_booking_skips_membership_lookup",
			expectedTransactions: 1,
		},
		{
			name:                     "owner_with_authorized_company_property",
			companyID:                atomicPropertyID(25),
			propertyID:               atomicPropertyID(40),
			role:                     "owner",
			status:                   "active",
			expectedMembershipChecks: 1,
			expectedPropertyChecks:   1,
			expectedTransactions:     1,
		},
		{
			name:                     "admin_without_property_access",
			companyID:                atomicPropertyID(25),
			propertyID:               atomicPropertyID(40),
			role:                     "admin",
			status:                   "active",
			propertyError:            propertyprofiles.ErrPropertyNotFound,
			expectedError:            ErrForbidden,
			expectedMembershipChecks: 1,
			expectedPropertyChecks:   1,
		},
		{
			name:                     "revoked_member_with_existing_property",
			companyID:                atomicPropertyID(25),
			propertyID:               atomicPropertyID(40),
			membershipError:          companyaccounts.ErrMemberNotFound,
			expectedError:            ErrForbidden,
			expectedMembershipChecks: 1,
		},
		{
			name:                     "cleaner_cannot_use_company_property",
			companyID:                atomicPropertyID(25),
			propertyID:               atomicPropertyID(40),
			role:                     "cleaner",
			status:                   "active",
			expectedError:            ErrForbidden,
			expectedMembershipChecks: 1,
		},
		{
			name:          "different_original_booking_owner",
			companyID:     atomicPropertyID(25),
			role:          "owner",
			status:        "active",
			wrongClient:   true,
			expectedError: ErrForbidden,
		},
		{
			name:                     "unknown_membership_role",
			companyID:                atomicPropertyID(25),
			role:                     "unknown",
			status:                   "active",
			expectedError:            ErrForbidden,
			expectedMembershipChecks: 1,
		},
		{
			name:                     "unknown_membership_status",
			companyID:                atomicPropertyID(25),
			role:                     "admin",
			status:                   "unknown",
			expectedError:            ErrForbidden,
			expectedMembershipChecks: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			membershipChecks := 0
			propertyChecks := 0
			transactions := 0

			start := time.Now().UTC().
				Add(24 * time.Hour).
				Truncate(time.Second)

			end := start.Add(2 * time.Hour)

			bookingClientID := uint(5)

			if tt.wrongClient {
				bookingClientID = 99
			}

			original := &BookingSnapshot{
				ID:              10,
				JobID:           7,
				ClientID:        bookingClientID,
				CleanerID:       8,
				ApplicationID:   atomicPropertyID(33),
				HiringCompanyID: tt.companyID,
				PropertyID:      tt.propertyID,
				Status:          "closed",
			}

			companyRepo := &repeatCompanyMembershipRepository{
				getMemberFn: func(
					ctx context.Context,
					companyID uint,
					userID uint,
				) (*companyaccounts.CompanyMember, error) {
					membershipChecks++

					if companyID != 25 || userID != 5 {
						t.Fatalf(
							"unexpected membership lookup: company=%d user=%d",
							companyID,
							userID,
						)
					}

					if tt.membershipError != nil {
						return nil, tt.membershipError
					}

					return &companyaccounts.CompanyMember{
						ID:        60,
						CompanyID: companyID,
						UserID:    userID,
						Role:      tt.role,
						Status:    tt.status,
					}, nil
				},
			}

			repo := &mockRepository{
				getOriginBookingFn: func(
					ctx context.Context,
					bookingID uint,
				) (*BookingSnapshot, error) {
					if bookingID != 10 {
						t.Fatal("incorrect original booking ID")
					}

					return original, nil
				},

				createRepeatBookingsFn: func(
					context.Context,
					*BookingSnapshot,
					time.Time,
					time.Time,
				) (uint, error) {
					t.Fatal("independent booking write is forbidden")
					return 0, nil
				},

				createBookAgainRequestFn: func(
					context.Context,
					*RepeatBookingRequest,
				) error {
					t.Fatal("independent request write is forbidden")
					return nil
				},

				createBookAgainTransactionFn: func(
					ctx context.Context,
					input BookAgainTransaction,
				) (*RepeatBookingRequest, error) {
					transactions++

					if tt.expectedError != nil {
						t.Fatal("unauthorized transaction executed")
					}

					if membershipChecks != tt.expectedMembershipChecks ||
						propertyChecks != tt.expectedPropertyChecks {
						t.Fatal("transaction executed before authorization")
					}

					if !equalAtomicPropertyID(
						input.HiringCompanyID,
						tt.companyID,
					) || !equalAtomicPropertyID(
						input.PropertyID,
						tt.propertyID,
					) {
						t.Fatal("booking attribution changed")
					}

					if input.ClientID != 5 ||
						input.CleanerID != 8 ||
						input.JobID != 7 ||
						input.OriginalBookingID != 10 {
						t.Fatal("incorrect transaction identity")
					}

					if !input.ScheduledAt.Equal(start) ||
						!input.ScheduledEndAt.Equal(end) {
						t.Fatal("incorrect appointment schedule")
					}

					return &RepeatBookingRequest{
						ID:                50,
						OriginalBookingID: input.OriginalBookingID,
						NewBookingID:      atomicPropertyID(100),
						ClientID:          input.ClientID,
						CleanerID:         input.CleanerID,
						JobID:             input.JobID,
						ScheduledAt:       start,
						ScheduledEndAt:    &end,
						Status:            input.Status,
					}, nil
				},
			}

			service := NewService(repo, nil, nil, nil)

			if !tt.missingAuthorizer {
				service.SetCompanyAuthorizer(
					companyaccounts.NewService(companyRepo),
				)
			}

			service.SetPropertyAuthorizer(
				&atomicPropertyAuthorizerMock{
					getFn: func(
						ctx context.Context,
						requesterID uint,
						propertyID uint,
					) (*propertyprofiles.Property, error) {
						propertyChecks++

						if requesterID != 5 || propertyID != 40 {
							t.Fatal("incorrect property lookup")
						}

						if membershipChecks != tt.expectedMembershipChecks {
							t.Fatal("property lookup preceded company authorization")
						}

						if tt.propertyError != nil {
							return nil, tt.propertyError
						}

						return &propertyprofiles.Property{
							ID:        propertyID,
							CompanyID: tt.companyID,
							IsActive:  true,
						}, nil
					},
				},
			)

			result, err := service.BookingAgain(
				context.Background(),
				10,
				5,
				BookingAgainRequest{
					ScheduledAt:    start.Format(time.RFC3339),
					ScheduledEndAt: end.Format(time.RFC3339),
					Message:        "Please return",
				},
			)

			if tt.expectedError != nil {
				if result != nil ||
					!errors.Is(err, tt.expectedError) {
					t.Fatalf(
						"expected %v, got result=%+v error=%v",
						tt.expectedError,
						result,
						err,
					)
				}
			} else {
				if err != nil || result == nil {
					t.Fatalf("expected success, got %v", err)
				}

				if result.ID != 50 ||
					result.NewBookingID == nil ||
					*result.NewBookingID != 100 ||
					result.Status != "created" {
					t.Fatalf("incorrect response: %+v", result)
				}
			}

			if membershipChecks != tt.expectedMembershipChecks {
				t.Fatalf(
					"expected %d membership checks, got %d",
					tt.expectedMembershipChecks,
					membershipChecks,
				)
			}

			if propertyChecks != tt.expectedPropertyChecks {
				t.Fatalf(
					"expected %d property checks, got %d",
					tt.expectedPropertyChecks,
					propertyChecks,
				)
			}

			if transactions != tt.expectedTransactions {
				t.Fatalf(
					"expected %d transactions, got %d",
					tt.expectedTransactions,
					transactions,
				)
			}
		})
	}
}
