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
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func TestRecurringCreationHTTPFlow(t *testing.T) {
	tests := []struct {
		name       string
		userID     uint
		ownership  error
		conflict   bool
		persistErr error
		wantStatus int
	}{
		{
			name:       "successful client creation",
			userID:     10,
			wantStatus: http.StatusCreated,
		},
		{
			name:       "unauthorised job access",
			userID:     99,
			ownership:  ErrForbidden,
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "schedule conflict",
			userID:     10,
			conflict:   true,
			wantStatus: http.StatusConflict,
		},
		{
			name:       "persistence failure",
			userID:     10,
			persistErr: errors.New("database unavailable"),
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			persistCalls := 0
			availabilityChecks := 0
			conflictChecks := 0

			repo := &mockRepository{
				hasScheduleConflictFn: func(
					ctx context.Context,
					cleanerID uint,
					startAt, endAt time.Time,
					excludeID uint,
				) (bool, error) {
					conflictChecks++

					if cleanerID != 20 || excludeID != 0 {
						t.Fatal("incorrect conflict-check arguments")
					}

					return tc.conflict, nil
				},
			}

			service := NewService(repo, nil, nil, nil, nil, nil, nil)

			service.SetCompanyAttribution(
				&mockBookingCompanyAttribution{
					getHiringCompanyIDFn: func(
						ctx context.Context,
						jobID, clientID uint,
					) (*uint, error) {
						if jobID != 30 || clientID != tc.userID {
							t.Fatal("incorrect job ownership arguments")
						}

						return nil, tc.ownership
					},
				},
			)

			service.SetAvailabilityChecker(
				&mockRecurringAvailabilityChecker{
					validateFn: func(
						ctx context.Context,
						cleanerID uint,
						startAt, endAt time.Time,
					) error {
						availabilityChecks++

						if cleanerID != 20 {
							t.Fatal("incorrect cleaner ID")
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

						if params.ClientID != tc.userID ||
							params.CleanerID != 20 ||
							params.JobID != 30 {
							t.Fatalf("incorrect persistence identifiers: %+v", params)
						}

						if tc.persistErr != nil {
							return nil, tc.persistErr
						}

						occurrences := make([]RecurringBookingOccurrence, 0, len(params.Slots))

						for i, slot := range params.Slots {
							occurrences = append(occurrences, RecurringBookingOccurrence{
								BookingID:      uint(101 + i),
								SeriesID:       99,
								ScheduledAt:    slot.StartAt,
								ScheduledEndAt: slot.EndAt,
								Status:         "pending",
							})
						}

						return &RecurringBookingSeriesResponse{
							Series: RecurringBookingSeries{
								ID:        99,
								ClientID:  params.ClientID,
								CleanerID: params.CleanerID,
								JobID:     params.JobID,
								Status:    "active",
							},
							Occurrences: occurrences,
						}, nil
					},
				},
			)

			authMiddleware := func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					ctx := identity.WithUser(
						r.Context(),
						identity.UserIdentity{
							UserID: tc.userID,
							Role:   "client",
						},
					)

					next.ServeHTTP(w, r.WithContext(ctx))
				})
			}

			router := chi.NewRouter()
			RegisterRoutes(router, NewHandler(service), authMiddleware)

			body := `{
"job_id":30,
"cleaner_id":20,
"frequency":"weekly",
"timezone":"Europe/London",
"local_start_time":"09:00",
"duration_minutes":120,
"starts_on":"2027-03-22",
"ends_on":"2027-04-05"
}`

			request := httptest.NewRequest(
				http.MethodPost,
				"/bookings/recurring",
				strings.NewReader(body),
			)

			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			if recorder.Code != tc.wantStatus {
				t.Fatalf(
					"expected HTTP %d, got %d: %s",
					tc.wantStatus,
					recorder.Code,
					recorder.Body.String(),
				)
			}

			if tc.wantStatus != http.StatusCreated {
				if persistCalls != 0 && tc.persistErr == nil {
					t.Fatal("unexpected persistence attempt")
				}
				return
			}

			if persistCalls != 1 || availabilityChecks != 3 || conflictChecks != 3 {
				t.Fatalf(
					"unexpected calls: persistence=%d availability=%d conflicts=%d",
					persistCalls,
					availabilityChecks,
					conflictChecks,
				)
			}

			var result RecurringBookingSeriesResponse

			if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
				t.Fatalf("invalid JSON response: %v", err)
			}

			if result.Series.ID != 99 ||
				result.Series.ClientID != tc.userID ||
				len(result.Occurrences) != 3 {
				t.Fatalf("unexpected creation response: %+v", result)
			}
		})
	}
}
