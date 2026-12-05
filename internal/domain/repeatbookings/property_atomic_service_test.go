package repeatbookings

import (
	"context"
	"errors"
	"testing"
	"time"

	notificationsdomain "github.com/rodrigueghenda/jobira/internal/domain/notifications"
	"github.com/rodrigueghenda/jobira/internal/domain/propertyprofiles"
)

type atomicCompanyAuthorizerMock struct {
	authorizeFn func(context.Context, uint, uint) (bool, error)
}

func (m *atomicCompanyAuthorizerMock) CanManageCompany(
	ctx context.Context,
	companyID uint,
	userID uint,
) (bool, error) {
	return m.authorizeFn(ctx, companyID, userID)
}

type atomicPropertyAuthorizerMock struct {
	getFn func(context.Context, uint, uint) (*propertyprofiles.Property, error)
}

func (m *atomicPropertyAuthorizerMock) GetByID(
	ctx context.Context,
	requesterID uint,
	propertyID uint,
) (*propertyprofiles.Property, error) {
	return m.getFn(ctx, requesterID, propertyID)
}

type atomicNotificationRepositoryMock struct {
	notificationsdomain.Repository
	createFn func(context.Context, *notificationsdomain.Notification) error
}

func (m *atomicNotificationRepositoryMock) Create(
	ctx context.Context,
	notification *notificationsdomain.Notification,
) error {
	return m.createFn(ctx, notification)
}

func atomicPropertyID(value uint) *uint {
	return &value
}

func equalAtomicPropertyID(a, b *uint) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}

	return *a == *b
}

func TestService_BookingAgain_AtomicPropertyRegression(t *testing.T) {
	lookupError := errors.New("property database failure")
	transactionError := errors.New("transaction failed")
	notificationError := errors.New("notification failed")

	personalProperty := &propertyprofiles.Property{
		ID:       40,
		IsActive: true,
	}

	companyProperty := &propertyprofiles.Property{
		ID:        40,
		CompanyID: atomicPropertyID(25),
		IsActive:  true,
	}

	tests := []struct {
		name                  string
		propertyID            *uint
		companyID             *uint
		property              *propertyprofiles.Property
		lookupError           error
		noAuthorizer          bool
		transactionError      error
		notificationError     error
		expectedError         error
		expectedLookups       int
		expectedTransactions  int
		expectedNotifications int
	}{
		{
			name:                  "personal_property",
			propertyID:            atomicPropertyID(40),
			property:              personalProperty,
			expectedLookups:       1,
			expectedTransactions:  1,
			expectedNotifications: 1,
		},
		{
			name:                  "company_property",
			propertyID:            atomicPropertyID(40),
			companyID:             atomicPropertyID(25),
			property:              companyProperty,
			expectedLookups:       1,
			expectedTransactions:  1,
			expectedNotifications: 1,
		},
		{
			name:                  "legacy_personal",
			expectedTransactions:  1,
			expectedNotifications: 1,
		},
		{
			name:                  "legacy_company",
			companyID:             atomicPropertyID(25),
			expectedTransactions:  1,
			expectedNotifications: 1,
		},
		{
			name:            "revoked_access",
			propertyID:      atomicPropertyID(40),
			lookupError:     propertyprofiles.ErrForbidden,
			expectedError:   ErrForbidden,
			expectedLookups: 1,
		},
		{
			name:            "inactive_property_error",
			propertyID:      atomicPropertyID(40),
			lookupError:     propertyprofiles.ErrPropertyInactive,
			expectedError:   ErrForbidden,
			expectedLookups: 1,
		},
		{
			name:            "inactive_property_record",
			propertyID:      atomicPropertyID(40),
			property:        &propertyprofiles.Property{ID: 40},
			expectedError:   ErrForbidden,
			expectedLookups: 1,
		},
		{
			name:            "deleted_property",
			propertyID:      atomicPropertyID(40),
			lookupError:     propertyprofiles.ErrPropertyNotFound,
			expectedError:   ErrForbidden,
			expectedLookups: 1,
		},
		{
			name:            "cross_company_property",
			propertyID:      atomicPropertyID(40),
			companyID:       atomicPropertyID(26),
			property:        companyProperty,
			expectedError:   ErrForbidden,
			expectedLookups: 1,
		},
		{
			name:            "company_property_on_personal_booking",
			propertyID:      atomicPropertyID(40),
			property:        companyProperty,
			expectedError:   ErrForbidden,
			expectedLookups: 1,
		},
		{
			name:            "personal_property_on_company_booking",
			propertyID:      atomicPropertyID(40),
			companyID:       atomicPropertyID(25),
			property:        personalProperty,
			expectedError:   ErrForbidden,
			expectedLookups: 1,
		},
		{
			name:          "missing_authorizer",
			propertyID:    atomicPropertyID(40),
			noAuthorizer:  true,
			expectedError: ErrForbidden,
		},
		{
			name:          "zero_property_id",
			propertyID:    atomicPropertyID(0),
			expectedError: ErrInvalidInput,
		},
		{
			name:          "zero_company_id",
			companyID:     atomicPropertyID(0),
			expectedError: ErrInvalidInput,
		},
		{
			name:            "nil_property_record",
			propertyID:      atomicPropertyID(40),
			expectedError:   ErrForbidden,
			expectedLookups: 1,
		},
		{
			name:       "incorrect_property_record",
			propertyID: atomicPropertyID(40),
			property: &propertyprofiles.Property{
				ID:       41,
				IsActive: true,
			},
			expectedError:   ErrForbidden,
			expectedLookups: 1,
		},
		{
			name:            "invalid_property_lookup",
			propertyID:      atomicPropertyID(40),
			lookupError:     propertyprofiles.ErrInvalidInput,
			expectedError:   ErrInvalidInput,
			expectedLookups: 1,
		},
		{
			name:            "property_database_failure",
			propertyID:      atomicPropertyID(40),
			lookupError:     lookupError,
			expectedError:   lookupError,
			expectedLookups: 1,
		},
		{
			name:                 "schedule_conflict",
			propertyID:           atomicPropertyID(40),
			property:             personalProperty,
			transactionError:     ErrCleanerUnavailable,
			expectedError:        ErrCleanerUnavailable,
			expectedLookups:      1,
			expectedTransactions: 1,
		},
		{
			name:                 "transaction_failure",
			propertyID:           atomicPropertyID(40),
			property:             personalProperty,
			transactionError:     transactionError,
			expectedError:        transactionError,
			expectedLookups:      1,
			expectedTransactions: 1,
		},
		{
			name:                  "notification_failure_after_transaction",
			propertyID:            atomicPropertyID(40),
			property:              personalProperty,
			notificationError:     notificationError,
			expectedLookups:       1,
			expectedTransactions:  1,
			expectedNotifications: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lookups := 0
			transactions := 0
			notifications := 0
			transactionSucceeded := false

			start := time.Now().UTC().
				Add(24 * time.Hour).
				Truncate(time.Second)

			end := start.Add(2 * time.Hour)

			booking := &BookingSnapshot{
				ID:              10,
				JobID:           7,
				ClientID:        5,
				CleanerID:       8,
				ApplicationID:   atomicPropertyID(33),
				PropertyID:      tt.propertyID,
				HiringCompanyID: tt.companyID,
				Status:          "closed",
			}

			repo := &mockRepository{
				getOriginBookingFn: func(
					ctx context.Context,
					bookingID uint,
				) (*BookingSnapshot, error) {
					if bookingID != 10 {
						t.Fatalf("unexpected booking ID: %d", bookingID)
					}

					return booking, nil
				},

				createRepeatBookingsFn: func(
					context.Context,
					*BookingSnapshot,
					time.Time,
					time.Time,
				) (uint, error) {
					t.Fatal("independent booking write must never execute")
					return 0, nil
				},

				createBookAgainRequestFn: func(
					context.Context,
					*RepeatBookingRequest,
				) error {
					t.Fatal("independent request write must never execute")
					return nil
				},

				createBookAgainTransactionFn: func(
					ctx context.Context,
					input BookAgainTransaction,
				) (*RepeatBookingRequest, error) {
					transactions++

					if lookups != tt.expectedLookups {
						t.Fatal("transaction executed before property authorization")
					}

					if input.OriginalBookingID != 10 ||
						input.JobID != 7 ||
						input.ClientID != 5 ||
						input.CleanerID != 8 ||
						input.Status != "created" {
						t.Fatalf("incorrect transaction input: %+v", input)
					}

					if !equalAtomicPropertyID(
						input.PropertyID, tt.propertyID,
					) || !equalAtomicPropertyID(
						input.HiringCompanyID, tt.companyID,
					) {
						t.Fatal("incorrect property or company attribution")
					}

					if input.ApplicationID == nil ||
						*input.ApplicationID != 33 {
						t.Fatal("application attribution was lost")
					}

					if !input.ScheduledAt.Equal(start) ||
						!input.ScheduledEndAt.Equal(end) {
						t.Fatal("scheduled appointment was modified")
					}

					if input.BufferMinutes != 30 {
						t.Fatalf("unexpected buffer: %d", input.BufferMinutes)
					}

					if input.Message != "Please return" {
						t.Fatalf("unexpected message: %q", input.Message)
					}

					if tt.transactionError != nil {
						return nil, tt.transactionError
					}

					transactionSucceeded = true

					scheduledEndAt := input.ScheduledEndAt

					return &RepeatBookingRequest{
						ID:                50,
						OriginalBookingID: input.OriginalBookingID,
						NewBookingID:      atomicPropertyID(100),
						ClientID:          input.ClientID,
						CleanerID:         input.CleanerID,
						JobID:             input.JobID,
						ScheduledAt:       input.ScheduledAt,
						ScheduledEndAt:    &scheduledEndAt,
						Status:            input.Status,
						Message:           input.Message,
					}, nil
				},
			}

			notificationRepo := &atomicNotificationRepositoryMock{
				createFn: func(
					ctx context.Context,
					notification *notificationsdomain.Notification,
				) error {
					notifications++

					if !transactionSucceeded {
						t.Fatal("notification attempted before transaction success")
					}

					if notification.UserID != 8 ||
						notification.Title != "New repeat booking request" ||
						notification.Type != "repeat_bookings" ||
						notification.IsRead {
						t.Fatalf("incorrect notification: %+v", notification)
					}

					expectedMessage :=
						"A previous client has requested another booking for " +
							start.Format("2 January 2006 at 15:04")

					if notification.Message != expectedMessage {
						t.Fatalf("unexpected notification message: %q",
							notification.Message)
					}

					return tt.notificationError
				},
			}

			service := NewService(
				repo,
				notificationsdomain.NewService(notificationRepo),
				nil,
				nil,
			)

			service.SetCompanyAuthorizer(
				&atomicCompanyAuthorizerMock{
					authorizeFn: func(
						ctx context.Context,
						companyID uint,
						userID uint,
					) (bool, error) {
						if tt.companyID == nil ||
							companyID != *tt.companyID ||
							userID != 5 {
							t.Fatal("incorrect company authorization arguments")
						}

						return true, nil
					},
				},
			)

			if !tt.noAuthorizer {
				service.SetPropertyAuthorizer(
					&atomicPropertyAuthorizerMock{
						getFn: func(
							ctx context.Context,
							requesterID uint,
							propertyID uint,
						) (*propertyprofiles.Property, error) {
							lookups++

							if requesterID != 5 || propertyID != 40 {
								t.Fatal("incorrect property authorization arguments")
							}

							return tt.property, tt.lookupError
						},
					},
				)
			}

			result, err := service.BookingAgain(
				context.Background(),
				10,
				5,
				BookingAgainRequest{
					ScheduledAt:    start.Format(time.RFC3339),
					ScheduledEndAt: end.Format(time.RFC3339),
					Message:        "  Please return  ",
				},
			)

			if tt.expectedError != nil {
				if result != nil || !errors.Is(err, tt.expectedError) {
					t.Fatalf("expected %v, got result=%+v error=%v",
						tt.expectedError, result, err)
				}
			} else {
				if err != nil || result == nil {
					t.Fatalf("expected success, got %v", err)
				}

				if result.ID != 50 ||
					result.NewBookingID == nil ||
					*result.NewBookingID != 100 ||
					result.OriginalBookingID != 10 ||
					result.Status != "created" ||
					result.ScheduledEndAt == nil ||
					!result.ScheduledAt.Equal(start) ||
					!result.ScheduledEndAt.Equal(end) {
					t.Fatalf("incorrect repeat booking response: %+v", result)
				}
			}

			if lookups != tt.expectedLookups {
				t.Fatalf("expected %d property lookups, got %d",
					tt.expectedLookups, lookups)
			}

			if transactions != tt.expectedTransactions {
				t.Fatalf("expected %d transactions, got %d",
					tt.expectedTransactions, transactions)
			}

			if notifications != tt.expectedNotifications {
				t.Fatalf("expected %d notifications, got %d",
					tt.expectedNotifications, notifications)
			}

			if booking.ID != 10 ||
				booking.Status != "closed" ||
				booking.PropertyID != tt.propertyID ||
				booking.HiringCompanyID != tt.companyID {
				t.Fatal("original booking attribution was modified")
			}
		})
	}
}
