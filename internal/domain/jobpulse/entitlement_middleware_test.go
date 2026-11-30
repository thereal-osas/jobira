package jobpulse

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/subscriptions"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

type pulseEntitlementReader struct {
	result *subscriptions.Entitlements
	err    error
	calls  int
	userID uint
}

func (m *pulseEntitlementReader) GetEntitlements(
	ctx context.Context, userID uint,
) (*subscriptions.Entitlements, error) {
	m.calls++
	m.userID = userID
	return m.result, m.err
}

func TestJobPulseEntitlementSecurity(t *testing.T) {
	cases := []struct {
		name          string
		authenticated bool
		userID        uint
		entitlement   *subscriptions.Entitlements
		err           error
		missingReader bool
		want          int
	}{
		{
			name: "unauthenticated",
			want: http.StatusUnauthorized,
		},
		{
			name:          "invalid_identity",
			authenticated: true,
			want:          http.StatusUnauthorized,
		},
		{
			name:          "paid_feature_enabled",
			authenticated: true, userID: 42,
			entitlement: &subscriptions.Entitlements{
				IsActive: true, JobPulseEnabled: true,
			},
			want: http.StatusOK,
		},
		{
			name:          "eligible_trial",
			authenticated: true, userID: 42,
			entitlement: &subscriptions.Entitlements{
				IsTrial: true, JobPulseEnabled: true,
			},
			want: http.StatusOK,
		},
		{
			name:          "paid_feature_disabled",
			authenticated: true, userID: 42,
			entitlement: &subscriptions.Entitlements{
				IsActive: true,
			},
			want: http.StatusForbidden,
		},
		{
			name:          "free_account",
			authenticated: true, userID: 42,
			entitlement: &subscriptions.Entitlements{},
			want:        http.StatusForbidden,
		},
		{
			name:          "stale_feature_flag",
			authenticated: true, userID: 42,
			entitlement: &subscriptions.Entitlements{
				JobPulseEnabled: true,
			},
			want: http.StatusForbidden,
		},
		{
			name:          "missing_entitlement",
			authenticated: true, userID: 42,
			want: http.StatusForbidden,
		},
		{
			name:          "repository_failure",
			authenticated: true, userID: 42,
			err:  errors.New("database unavailable"),
			want: http.StatusForbidden,
		},
		{
			name:          "missing_dependency",
			authenticated: true, userID: 42,
			missingReader: true,
			want:          http.StatusServiceUnavailable,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reader := &pulseEntitlementReader{
				result: tc.entitlement,
				err:    tc.err,
			}

			var dependency EntitlementReader = reader
			if tc.missingReader {
				dependency = nil
			}

			reached := false

			handler := RequireJobPulse(dependency)(
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					reached = true
					w.WriteHeader(http.StatusOK)
				}),
			)

			req := httptest.NewRequest(
				http.MethodGet,
				"/job-pulse/jobs/10?user_id=999",
				nil,
			)

			if tc.authenticated {
				req = req.WithContext(identity.WithUser(
					req.Context(),
					identity.UserIdentity{UserID: tc.userID},
				))
			}

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, req)

			if recorder.Code != tc.want {
				t.Fatalf("expected %d, got %d", tc.want, recorder.Code)
			}

			if reached != (tc.want == http.StatusOK) {
				t.Fatal("unexpected downstream handler access")
			}

			if !tc.authenticated || tc.userID == 0 || tc.missingReader {
				if reader.calls != 0 {
					t.Fatal("unexpected entitlement lookup")
				}
			} else {
				if reader.calls != 1 || reader.userID != tc.userID {
					t.Fatal("authenticated identity not enforced")
				}
			}
		})
	}
}
