package repeatbookings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/companyaccounts"
	"github.com/rodrigueghenda/jobira/internal/domain/propertyprofiles"
)

func TestHandler_BookAgain_CompanySecurityContract(t *testing.T) {
	internalError := errors.New(
		"private database diagnostic: membership_query_failed",
	)

	tests := []struct {
		name                      string
		companyID                 *uint
		propertyID                *uint
		propertyCompanyID         *uint
		companyAllowed            bool
		companyError              error
		propertyError             error
		transactionError          error
		originError               error
		missingCompanyAuthorizer  bool
		missingPropertyAuthorizer bool
		unauthenticated           bool
		wrongClient               bool
		injection                 string
		expectedStatus            int
		expectedOriginChecks      int
		expectedCompanyChecks     int
		expectedPropertyChecks    int
		expectedTransactions      int
	}{
		{
			name:                   "personal_property_success",
			propertyID:             atomicPropertyID(40),
			expectedStatus:         http.StatusCreated,
			expectedOriginChecks:   1,
			expectedPropertyChecks: 1,
			expectedTransactions:   1,
		},
		{
			name:                   "company_property_success",
			companyID:              atomicPropertyID(25),
			propertyID:             atomicPropertyID(40),
			propertyCompanyID:      atomicPropertyID(25),
			companyAllowed:         true,
			expectedStatus:         http.StatusCreated,
			expectedOriginChecks:   1,
			expectedCompanyChecks:  1,
			expectedPropertyChecks: 1,
			expectedTransactions:   1,
		},
		{
			name:                 "legacy_personal_success",
			expectedStatus:       http.StatusCreated,
			expectedOriginChecks: 1,
			expectedTransactions: 1,
		},
		{
			name:                  "legacy_company_success",
			companyID:             atomicPropertyID(25),
			companyAllowed:        true,
			expectedStatus:        http.StatusCreated,
			expectedOriginChecks:  1,
			expectedCompanyChecks: 1,
			expectedTransactions:  1,
		},
		{
			name:                  "company_access_denied",
			companyID:             atomicPropertyID(25),
			expectedStatus:        http.StatusForbidden,
			expectedOriginChecks:  1,
			expectedCompanyChecks: 1,
		},
		{
			name:                  "revoked_company_membership",
			companyID:             atomicPropertyID(25),
			companyError:          companyaccounts.ErrMemberNotFound,
			expectedStatus:        http.StatusForbidden,
			expectedOriginChecks:  1,
			expectedCompanyChecks: 1,
		},
		{
			name:                     "missing_company_authorizer",
			companyID:                atomicPropertyID(25),
			missingCompanyAuthorizer: true,
			expectedStatus:           http.StatusForbidden,
			expectedOriginChecks:     1,
		},
		{
			name:                  "company_database_error_sanitized",
			companyID:             atomicPropertyID(25),
			companyError:          internalError,
			expectedStatus:        http.StatusInternalServerError,
			expectedOriginChecks:  1,
			expectedCompanyChecks: 1,
		},
		{
			name:                   "property_access_denied",
			propertyID:             atomicPropertyID(40),
			propertyError:          propertyprofiles.ErrForbidden,
			expectedStatus:         http.StatusForbidden,
			expectedOriginChecks:   1,
			expectedPropertyChecks: 1,
		},
		{
			name:                   "inactive_property_denied",
			propertyID:             atomicPropertyID(40),
			propertyError:          propertyprofiles.ErrPropertyInactive,
			expectedStatus:         http.StatusForbidden,
			expectedOriginChecks:   1,
			expectedPropertyChecks: 1,
		},
		{
			name:                   "cross_company_property_denied",
			companyID:              atomicPropertyID(25),
			propertyID:             atomicPropertyID(40),
			propertyCompanyID:      atomicPropertyID(99),
			companyAllowed:         true,
			expectedStatus:         http.StatusForbidden,
			expectedOriginChecks:   1,
			expectedCompanyChecks:  1,
			expectedPropertyChecks: 1,
		},
		{
			name:                      "missing_property_authorizer",
			propertyID:                atomicPropertyID(40),
			missingPropertyAuthorizer: true,
			expectedStatus:            http.StatusForbidden,
			expectedOriginChecks:      1,
		},
		{
			name:                   "property_database_error_sanitized",
			propertyID:             atomicPropertyID(40),
			propertyError:          internalError,
			expectedStatus:         http.StatusInternalServerError,
			expectedOriginChecks:   1,
			expectedPropertyChecks: 1,
		},
		{
			name:                 "transaction_error_sanitized",
			transactionError:     internalError,
			expectedStatus:       http.StatusInternalServerError,
			expectedOriginChecks: 1,
			expectedTransactions: 1,
		},
		{
			name:                 "origin_database_error_sanitized",
			originError:          internalError,
			expectedStatus:       http.StatusInternalServerError,
			expectedOriginChecks: 1,
		},
		{
			name:                 "schedule_conflict",
			transactionError:     ErrCleanerUnavailable,
			expectedStatus:       http.StatusConflict,
			expectedOriginChecks: 1,
			expectedTransactions: 1,
		},
		{
			name:                 "zero_company_id",
			companyID:            atomicPropertyID(0),
			expectedStatus:       http.StatusBadRequest,
			expectedOriginChecks: 1,
		},
		{
			name:            "unauthenticated_payload_injection",
			unauthenticated: true,
			injection:       `,"client_id":5,"company_id":25`,
			expectedStatus:  http.StatusUnauthorized,
		},
		{
			name:                 "foreign_booking_identity_injection",
			wrongClient:          true,
			injection:            `,"client_id":5,"user_id":5,"original_booking_id":10`,
			expectedStatus:       http.StatusForbidden,
			expectedOriginChecks: 1,
		},
		{
			name:                   "company_attribution_injection",
			companyID:              atomicPropertyID(25),
			propertyID:             atomicPropertyID(40),
			propertyCompanyID:      atomicPropertyID(25),
			companyAllowed:         true,
			injection:              `,"property_id":999,"company_id":999,"hiring_company_id":999,"provider_company_id":999,"client_id":999,"cleaner_id":999,"job_id":999,"application_id":999,"original_booking_id":999,"new_booking_id":999,"status":"confirmed","buffer_minutes":0`,
			expectedStatus:         http.StatusCreated,
			expectedOriginChecks:   1,
			expectedCompanyChecks:  1,
			expectedPropertyChecks: 1,
			expectedTransactions:   1,
		},
		{
			name:                 "legacy_attribution_injection",
			injection:            `,"property_id":999,"company_id":999,"hiring_company_id":999,"PropertyID":999,"HiringCompanyID":999`,
			expectedStatus:       http.StatusCreated,
			expectedOriginChecks: 1,
			expectedTransactions: 1,
		},
		{
			name:                   "null_and_duplicate_attribution_injection",
			companyID:              atomicPropertyID(25),
			propertyID:             atomicPropertyID(40),
			propertyCompanyID:      atomicPropertyID(25),
			companyAllowed:         true,
			injection:              `,"property_id":999,"property_id":null,"hiring_company_id":999,"hiring_company_id":null`,
			expectedStatus:         http.StatusCreated,
			expectedOriginChecks:   1,
			expectedCompanyChecks:  1,
			expectedPropertyChecks: 1,
			expectedTransactions:   1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			originChecks := 0
			companyChecks := 0
			propertyChecks := 0
			transactions := 0

			start := time.Now().UTC().
				Add(24 * time.Hour).
				Truncate(time.Second)

			end := start.Add(2 * time.Hour)

			original := &BookingSnapshot{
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
					originChecks++

					if bookingID != 10 {
						t.Fatal("payload changed original booking ID")
					}

					if tt.originError != nil {
						return nil, tt.originError
					}

					return original, nil
				},

				createRepeatBookingsFn: func(
					context.Context,
					*BookingSnapshot,
					time.Time,
					time.Time,
				) (uint, error) {
					t.Fatal("independent booking write executed")
					return 0, nil
				},

				createBookAgainRequestFn: func(
					context.Context,
					*RepeatBookingRequest,
				) error {
					t.Fatal("independent request write executed")
					return nil
				},

				createBookAgainTransactionFn: func(
					ctx context.Context,
					input BookAgainTransaction,
				) (*RepeatBookingRequest, error) {
					transactions++

					if transactions > tt.expectedTransactions {
						t.Fatal("unexpected booking transaction")
					}

					if companyChecks != tt.expectedCompanyChecks ||
						propertyChecks != tt.expectedPropertyChecks {
						t.Fatal("transaction preceded authorization")
					}

					if input.OriginalBookingID != 10 ||
						input.ClientID != 5 ||
						input.CleanerID != 8 ||
						input.JobID != 7 {
						t.Fatal("payload changed booking identity")
					}

					if !equalAtomicPropertyID(
						input.PropertyID,
						tt.propertyID,
					) || !equalAtomicPropertyID(
						input.HiringCompanyID,
						tt.companyID,
					) {
						t.Fatal("payload changed booking attribution")
					}

					if input.ApplicationID == nil ||
						*input.ApplicationID != 33 {
						t.Fatal("payload changed application ID")
					}

					if input.Status != "created" ||
						input.BufferMinutes != 30 {
						t.Fatal("payload changed server-controlled fields")
					}

					if !input.ScheduledAt.Equal(start) ||
						!input.ScheduledEndAt.Equal(end) ||
						input.Message != "Please return" {
						t.Fatal("incorrect appointment details")
					}

					if tt.transactionError != nil {
						return nil, tt.transactionError
					}

					return &RepeatBookingRequest{
						ID:                50,
						OriginalBookingID: input.OriginalBookingID,
						NewBookingID:      atomicPropertyID(100),
						ClientID:          input.ClientID,
						CleanerID:         input.CleanerID,
						JobID:             input.JobID,
						ScheduledAt:       input.ScheduledAt,
						ScheduledEndAt:    &input.ScheduledEndAt,
						Status:            input.Status,
						Message:           input.Message,
						CreatedAt:         start,
						UpdatedAt:         start,
					}, nil
				},
			}

			service := NewService(repo, nil, nil, nil)

			if !tt.missingCompanyAuthorizer {
				service.SetCompanyAuthorizer(
					&atomicCompanyAuthorizerMock{
						authorizeFn: func(
							ctx context.Context,
							companyID uint,
							userID uint,
						) (bool, error) {
							companyChecks++

							if companyID != 25 || userID != 5 {
								t.Fatal("incorrect company authorization")
							}

							return tt.companyAllowed, tt.companyError
						},
					},
				)
			}

			if !tt.missingPropertyAuthorizer {
				service.SetPropertyAuthorizer(
					&atomicPropertyAuthorizerMock{
						getFn: func(
							ctx context.Context,
							requesterID uint,
							propertyID uint,
						) (*propertyprofiles.Property, error) {
							propertyChecks++

							if requesterID != 5 || propertyID != 40 {
								t.Fatal("incorrect property authorization")
							}

							if companyChecks != tt.expectedCompanyChecks {
								t.Fatal("property lookup preceded company authorization")
							}

							if tt.propertyError != nil {
								return nil, tt.propertyError
							}

							return &propertyprofiles.Property{
								ID:        propertyID,
								CompanyID: tt.propertyCompanyID,
								IsActive:  true,
							}, nil
						},
					},
				)
			}

			handler := NewHandler(service)

			body := fmt.Sprintf(
				`{"scheduled_at":%q,"scheduled_end_at":%q,"message":"Please return"%s}`,
				start.Format(time.RFC3339),
				end.Format(time.RFC3339),
				tt.injection,
			)

			req := httptest.NewRequest(
				http.MethodPost,
				"/repeat-bookings/bookings/10/book-again",
				strings.NewReader(body),
			)

			req.Header.Set("Content-Type", "application/json")

			req = requestWithURLParam(req, "bookingID", "10")

			if !tt.unauthenticated {
				userID := uint(5)

				if tt.wrongClient {
					userID = 99
				}

				req = requestWithUser(req, userID, "client")
			}

			recorder := httptest.NewRecorder()

			handler.BookAgain(recorder, req)

			if recorder.Code != tt.expectedStatus {
				t.Fatalf(
					"expected HTTP %d, got %d: %s",
					tt.expectedStatus,
					recorder.Code,
					recorder.Body.String(),
				)
			}

			if originChecks != tt.expectedOriginChecks ||
				companyChecks != tt.expectedCompanyChecks ||
				propertyChecks != tt.expectedPropertyChecks ||
				transactions != tt.expectedTransactions {
				t.Fatalf(
					"incorrect call counts: origin=%d company=%d property=%d transactions=%d",
					originChecks,
					companyChecks,
					propertyChecks,
					transactions,
				)
			}

			if tt.expectedStatus == http.StatusInternalServerError {
				responseBody := recorder.Body.String()

				if strings.Contains(responseBody, internalError.Error()) ||
					strings.Contains(responseBody, "membership_query_failed") {
					t.Fatal("internal database details leaked")
				}

				if !strings.Contains(responseBody, "internal server error") {
					t.Fatal("generic error message missing")
				}
			}

			if tt.expectedStatus == http.StatusCreated {
				var result RepeatBookingRequest

				if err := json.Unmarshal(
					recorder.Body.Bytes(),
					&result,
				); err != nil {
					t.Fatalf("invalid success JSON: %v", err)
				}

				if result.ID != 50 ||
					result.OriginalBookingID != 10 ||
					result.NewBookingID == nil ||
					*result.NewBookingID != 100 ||
					result.ClientID != 5 ||
					result.CleanerID != 8 ||
					result.JobID != 7 ||
					result.Status != "created" ||
					result.Message != "Please return" {
					t.Fatalf("incorrect success response: %+v", result)
				}

				if !result.ScheduledAt.Equal(start) ||
					result.ScheduledEndAt == nil ||
					!result.ScheduledEndAt.Equal(end) {
					t.Fatal("incorrect response schedule")
				}

				var fields map[string]json.RawMessage

				if err := json.Unmarshal(
					recorder.Body.Bytes(),
					&fields,
				); err != nil {
					t.Fatal(err)
				}

				for _, key := range []string{
					"id",
					"original_booking_id",
					"new_booking_id",
					"client_id",
					"cleaner_id",
					"job_id",
					"scheduled_at",
					"scheduled_end_at",
					"status",
					"message",
					"created_at",
					"updated_at",
				} {
					if _, exists := fields[key]; !exists {
						t.Fatalf("missing response field: %s", key)
					}
				}

				for _, key := range []string{
					"property_id",
					"company_id",
					"hiring_company_id",
					"provider_company_id",
					"application_id",
					"buffer_minutes",
					"access_instructions",
					"cleaning_instructions",
				} {
					if _, exists := fields[key]; exists {
						t.Fatalf("unexpected response field: %s", key)
					}
				}
			}
		})
	}
}
