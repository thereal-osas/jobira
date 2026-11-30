package jobpulse

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/domain/subscriptions"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func TestPremiumJobPulseRouteSecurity(t *testing.T) {
	cases := []struct {
		name    string
		userID  uint
		active  bool
		trial   bool
		enabled bool
		want    int
	}{
		{"anonymous", 0, false, false, false, 401},
		{"free_account", 42, false, false, false, 403},
		{"paid_enabled", 42, true, false, true, 200},
		{"paid_disabled", 42, true, false, false, 403},
		{"eligible_trial", 42, false, true, true, 200},
		{"ineligible_trial", 42, false, true, false, 403},
		{"stale_entitlement", 42, false, false, true, 403},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repositoryCalls := 0

			repo := &mockRepository{
				getSnapshotFn: func(
					ctx context.Context,
					jobID uint,
				) (*JobPulseSnapshot, error) {
					repositoryCalls++

					if jobID != 10 {
						t.Fatalf("unexpected job ID: %d", jobID)
					}

					return &JobPulseSnapshot{
						JobID:                  jobID,
						JobStatus:              "open",
						CreatedAt:              time.Now().UTC().Add(-time.Hour),
						ApplicationCount:       4,
						RecentApplicationCount: 2,
					}, nil
				},
			}

			reader := &pulseEntitlementReader{
				result: &subscriptions.Entitlements{
					IsActive:        tc.active,
					IsTrial:         tc.trial,
					JobPulseEnabled: tc.enabled,
				},
			}

			router := chi.NewRouter()

			router.Group(func(r chi.Router) {
				r.Use(RequireJobPulse(reader))
				RegisterRoutes(r, NewHandler(NewService(repo)))
			})

			req := httptest.NewRequest(
				http.MethodGet,
				"/job-pulse/jobs/10?user_id=999",
				nil,
			)

			if tc.userID != 0 {
				req = req.WithContext(identity.WithUser(
					req.Context(),
					identity.UserIdentity{UserID: tc.userID},
				))
			}

			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, req)

			if recorder.Code != tc.want {
				t.Fatalf(
					"expected %d, got %d: %s",
					tc.want,
					recorder.Code,
					recorder.Body.String(),
				)
			}

			expectedCalls := 0
			if tc.want == http.StatusOK {
				expectedCalls = 1
			}

			if repositoryCalls != expectedCalls {
				t.Fatalf(
					"unexpected repository calls: %d",
					repositoryCalls,
				)
			}

			if tc.userID != 0 && reader.userID != tc.userID {
				t.Fatal("authenticated identity was not enforced")
			}
		})
	}
}
