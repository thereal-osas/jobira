package bookings

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/rodrigueghenda/jobira/internal/domain/propertyprofiles"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func TestRecurringPropertyHTTPContract(t *testing.T) {
	propertyID := uint(50)
	companyID := uint(40)

	databaseErr := errors.New(
		"private database diagnostic must not be exposed",
	)

	tests := []struct {
		name          string
		property      *uint
		company       *uint
		injection     string
		propertyErr   error
		persistErr    error
		companyDenied bool
		foreignJob    bool
		inactive      bool
		crossCompany  bool
		wantStatus    int
	}{
		{
			name:       "personal_property",
			property:   &propertyID,
			wantStatus: http.StatusCreated,
		},
		{
			name:       "company_property",
			property:   &propertyID,
			company:    &companyID,
			wantStatus: http.StatusCreated,
		},
		{
			name:       "legacy_personal",
			wantStatus: http.StatusCreated,
		},
		{
			name:       "legacy_company",
			company:    &companyID,
			wantStatus: http.StatusCreated,
		},
		{
			name:       "foreign_property_injection",
			property:   &propertyID,
			injection:  `,"property_id":999`,
			wantStatus: http.StatusCreated,
		},
		{
			name:       "null_property_injection",
			property:   &propertyID,
			injection:  `,"property_id":null`,
			wantStatus: http.StatusCreated,
		},
		{
			name:       "zero_property_injection",
			property:   &propertyID,
			injection:  `,"property_id":0`,
			wantStatus: http.StatusCreated,
		},
		{
			name:       "legacy_property_injection",
			injection:  `,"property_id":50`,
			wantStatus: http.StatusCreated,
		},
		{
			name:       "duplicate_property_injection",
			property:   &propertyID,
			injection:  `,"property_id":50,"property_id":999`,
			wantStatus: http.StatusCreated,
		},
		{
			name:       "camel_case_property_injection",
			property:   &propertyID,
			injection:  `,"propertyId":999`,
			wantStatus: http.StatusCreated,
		},
		{
			name:       "company_attribution_injection",
			property:   &propertyID,
			company:    &companyID,
			injection:  `,"hiring_company_id":999,"company_id":999`,
			wantStatus: http.StatusCreated,
		},
		{
			name:       "personal_company_injection",
			property:   &propertyID,
			injection:  `,"hiring_company_id":40`,
			wantStatus: http.StatusCreated,
		},
		{
			name:        "revoked_property_access",
			property:    &propertyID,
			propertyErr: propertyprofiles.ErrForbidden,
			wantStatus:  http.StatusForbidden,
		},
		{
			name:        "deleted_property",
			property:    &propertyID,
			propertyErr: propertyprofiles.ErrPropertyNotFound,
			wantStatus:  http.StatusForbidden,
		},
		{
			name:       "inactive_property",
			property:   &propertyID,
			inactive:   true,
			wantStatus: http.StatusForbidden,
		},
		{
			name:         "cross_company_property",
			property:     &propertyID,
			company:      &companyID,
			crossCompany: true,
			wantStatus:   http.StatusForbidden,
		},
		{
			name:          "revoked_company_membership",
			property:      &propertyID,
			company:       &companyID,
			companyDenied: true,
			wantStatus:    http.StatusForbidden,
		},
		{
			name:       "foreign_job",
			property:   &propertyID,
			foreignJob: true,
			wantStatus: http.StatusForbidden,
		},
		{
			name:        "property_database_failure",
			property:    &propertyID,
			propertyErr: databaseErr,
			wantStatus:  http.StatusInternalServerError,
		},
		{
			name:       "persistence_database_failure",
			property:   &propertyID,
			persistErr: databaseErr,
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			persistCalls := 0
			bufferCalls := 0
			availabilityCalls := 0
			conflictCalls := 0

			repo := &mockRepository{
				hasScheduleConflictFn: func(
					ctx context.Context,
					cleanerID uint,
					startAt, endAt time.Time,
					excludeID uint,
				) (bool, error) {
					conflictCalls++

					if cleanerID != 20 || excludeID != 0 {
						t.Fatal("incorrect conflict arguments")
					}

					return false, nil
				},
			}

			service := NewService(
				repo, nil, nil, nil, nil, nil, nil,
			)

			jobRepo := &recurringPropertyJobRepository{
				getFn: func(
					ctx context.Context,
					id uint,
				) (*jobs.Job, error) {
					if id != 30 {
						t.Fatal("incorrect job ID")
					}

					ownerID := uint(10)

					if tt.foreignJob {
						ownerID = 99
					}

					return &jobs.Job{
						ID:         30,
						ClientID:   ownerID,
						PropertyID: tt.property,
						CompanyID:  tt.company,
					}, nil
				},
			}

			service.SetCompanyAttribution(
				NewCompanyAttributionAdapter(jobRepo, nil),
			)

			service.SetHiringCompanyAuthorizer(
				&recurringHiringCompanyAuthorizerMock{
					authorizeFn: func(
						ctx context.Context,
						id, userID uint,
					) (bool, error) {
						if id != companyID || userID != 10 {
							t.Fatal("incorrect company authorisation")
						}

						return !tt.companyDenied, nil
					},
				},
			)

			service.SetBookingPropertyAuthorizer(
				&recurringPropertyAuthorizer{
					getFn: func(
						ctx context.Context,
						requesterID, id uint,
					) (*propertyprofiles.Property, error) {
						if requesterID != 10 || id != propertyID {
							t.Fatal("injected property reached authoriser")
						}

						if tt.propertyErr != nil {
							return nil, tt.propertyErr
						}

						propertyCompany := tt.company

						if tt.crossCompany {
							foreignCompany := uint(999)
							propertyCompany = &foreignCompany
						}

						return &propertyprofiles.Property{
							ID:        propertyID,
							CompanyID: propertyCompany,
							IsActive:  !tt.inactive,
						}, nil
					},
				},
			)

			service.SetAvailabilityChecker(
				&mockRecurringAvailabilityChecker{
					bufferFn: func(
						ctx context.Context,
						id uint,
					) (int, error) {
						bufferCalls++
						return 30, nil
					},
					validateFn: func(
						ctx context.Context,
						id uint,
						startAt, endAt time.Time,
					) error {
						availabilityCalls++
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

						if params.ClientID != 10 ||
							params.CleanerID != 20 ||
							params.JobID != 30 {
							t.Fatal("incorrect persistence identity")
						}

						if !sameAttributionCompany(
							params.PropertyID,
							tt.property,
						) {
							t.Fatal("property attribution overridden")
						}

						if !sameAttributionCompany(
							params.HiringCompanyID,
							tt.company,
						) {
							t.Fatal("company attribution overridden")
						}

						if len(params.Slots) != 3 ||
							params.BufferMinutes != 30 {
							t.Fatal("incorrect schedule parameters")
						}

						if tt.persistErr != nil {
							return nil, tt.persistErr
						}

						occurrences := make(
							[]RecurringBookingOccurrence,
							0,
							len(params.Slots),
						)

						for i, slot := range params.Slots {
							occurrences = append(
								occurrences,
								RecurringBookingOccurrence{
									BookingID:      uint(101 + i),
									SeriesID:       99,
									PropertyID:     params.PropertyID,
									ScheduledAt:    slot.StartAt,
									ScheduledEndAt: slot.EndAt,
									Status:         "pending",
								},
							)
						}

						return &RecurringBookingSeriesResponse{
							Series: RecurringBookingSeries{
								ID:         99,
								ClientID:   params.ClientID,
								CleanerID:  params.CleanerID,
								JobID:      params.JobID,
								PropertyID: params.PropertyID,
								Status:     "active",
							},
							Occurrences: occurrences,
						}, nil
					},
				},
			)

			authMiddleware := func(
				next http.Handler,
			) http.Handler {
				return http.HandlerFunc(
					func(w http.ResponseWriter, r *http.Request) {
						ctx := identity.WithUser(
							r.Context(),
							identity.UserIdentity{
								UserID: 10,
								Role:   "client",
							},
						)

						next.ServeHTTP(w, r.WithContext(ctx))
					},
				)
			}

			router := chi.NewRouter()

			RegisterRoutes(
				router,
				NewHandler(service),
				authMiddleware,
			)

			req := validRecurringTestRequest()
			start := time.Now().UTC().AddDate(0, 0, 14)

			req.StartsOn = start.Format("2006-01-02")
			req.EndsOn = start.AddDate(0, 0, 14).Format("2006-01-02")

			encoded, err := json.Marshal(req)

			if err != nil {
				t.Fatal(err)
			}

			body := strings.TrimSuffix(
				string(encoded),
				"}",
			) + tt.injection + "}"

			request := httptest.NewRequest(
				http.MethodPost,
				"/bookings/recurring",
				strings.NewReader(body),
			)

			request.Header.Set(
				"Content-Type",
				"application/json",
			)

			recorder := httptest.NewRecorder()

			router.ServeHTTP(recorder, request)

			if recorder.Code != tt.wantStatus {
				t.Fatalf(
					"expected HTTP %d, got %d: %s",
					tt.wantStatus,
					recorder.Code,
					recorder.Body.String(),
				)
			}

			if tt.wantStatus != http.StatusCreated {
				if strings.Contains(
					recorder.Body.String(),
					databaseErr.Error(),
				) {
					t.Fatal("private database error exposed")
				}

				if tt.persistErr != nil {
					if persistCalls != 1 {
						t.Fatal("expected one failed persistence attempt")
					}

					if bufferCalls != 1 ||
						availabilityCalls != 3 ||
						conflictCalls != 3 {
						t.Fatal("incorrect persistence failure flow")
					}

					return
				}

				if persistCalls != 0 ||
					bufferCalls != 0 ||
					availabilityCalls != 0 ||
					conflictCalls != 0 {
					t.Fatal("denied request reached downstream operations")
				}

				return
			}

			if persistCalls != 1 ||
				bufferCalls != 1 ||
				availabilityCalls != 3 ||
				conflictCalls != 3 {
				t.Fatal("incorrect successful execution counts")
			}

			var result struct {
				Series      map[string]json.RawMessage   `json:"series"`
				Occurrences []map[string]json.RawMessage `json:"occurrences"`
			}

			if err := json.Unmarshal(
				recorder.Body.Bytes(),
				&result,
			); err != nil {
				t.Fatal(err)
			}

			assertProperty := func(
				record map[string]json.RawMessage,
			) {
				t.Helper()

				raw, exists := record["property_id"]

				if tt.property == nil {
					if exists {
						t.Fatal("legacy property must be omitted")
					}

					return
				}

				if !exists {
					t.Fatal("missing property_id")
				}

				var id uint

				if err := json.Unmarshal(raw, &id); err != nil {
					t.Fatal(err)
				}

				if id != *tt.property {
					t.Fatalf("incorrect response property: %d", id)
				}
			}

			assertProperty(result.Series)

			if len(result.Occurrences) != 3 {
				t.Fatal("expected three occurrence responses")
			}

			for _, occurrence := range result.Occurrences {
				assertProperty(occurrence)

				var seriesID uint

				if err := json.Unmarshal(
					occurrence["series_id"],
					&seriesID,
				); err != nil {
					t.Fatal(err)
				}

				if seriesID != 99 {
					t.Fatal("incorrect occurrence series ID")
				}
			}
		})
	}
}
