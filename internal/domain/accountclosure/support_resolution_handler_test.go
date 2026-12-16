package accountclosure

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

type supportResolutionTestDouble struct {
	calls          int
	userID         uint
	adminID        uint
	subscriptionID string
	reason         string
	err            error
}

func (r *supportResolutionTestDouble) ResolveByAdmin(
	ctx context.Context,
	userID uint,
	subscriptionID string,
	adminID uint,
	reason string,
) (SubscriptionCancellationEvidence, error) {
	r.calls++
	r.userID = userID
	r.adminID = adminID
	r.subscriptionID = subscriptionID
	r.reason = reason

	if r.err != nil {
		return SubscriptionCancellationEvidence{}, r.err
	}

	return SubscriptionCancellationEvidence{
		SubscriptionID:    subscriptionID,
		CustomerID:        "cus_private_fixture",
		Status:            "active",
		CancelAtPeriodEnd: true,
	}, nil
}

func TestSupportResolutionHTTPAcceptance(t *testing.T) {
	valid := `{"subscription_id":"sub_fixture","reason":"closure request"}`

	cases := []struct {
		name   string
		role   string
		actor  uint
		target string
		body   string
		err    error
		status int
		calls  int
	}{
		{
			"01_unauthenticated", "", 0, "42",
			valid, nil, 401, 0,
		},
		{
			"02_non_admin", "client", 7, "42",
			valid, nil, 403, 0,
		},
		{
			"03_self_resolution", "admin", 42, "42",
			valid, nil, 403, 0,
		},
		{
			"04_invalid_target", "admin", 7, "0",
			valid, nil, 400, 0,
		},
		{
			"05_invalid_subscription", "admin", 7, "42",
			`{"subscription_id":"cus_fixture","reason":"closure"}`,
			nil, 400, 0,
		},
		{
			"06_missing_reason", "admin", 7, "42",
			`{"subscription_id":"sub_fixture"}`,
			nil, 400, 0,
		},
		{
			"07_unknown_field", "admin", 7, "42",
			`{"subscription_id":"sub_fixture","reason":"closure","override":true}`,
			nil, 400, 0,
		},
		{
			"08_database_authorization_denied",
			"admin", 7, "42",
			valid, ErrClosureSupportForbidden, 403, 1,
		},
		{
			"09_foreign_subscription_denied",
			"admin", 7, "42",
			valid, ErrInvalidSubscription, 404, 1,
		},
		{
			"10_concurrent_resolution",
			"admin", 7, "42",
			valid, ErrResolutionBusy, 409, 1,
		},
		{
			"11_resolution_unavailable",
			"admin", 7, "42",
			valid, ErrResolutionUnavailable, 503, 1,
		},
		{
			"12_authorized_resolution",
			"admin", 7, "42",
			valid, nil, 200, 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resolver := &supportResolutionTestDouble{
				err: tc.err,
			}

			handler := NewSupportResolutionHandler(resolver)
			router := chi.NewRouter()

			router.Post(
				"/admin/users/{userID}/closure/subscriptions/resolve",
				handler.ResolveSubscription,
			)

			req := httptest.NewRequest(
				http.MethodPost,
				"/admin/users/"+tc.target+
					"/closure/subscriptions/resolve",
				strings.NewReader(tc.body),
			)

			if tc.actor != 0 {
				req = req.WithContext(
					identity.WithUser(
						req.Context(),
						identity.UserIdentity{
							UserID: tc.actor,
							Role:   tc.role,
						},
					),
				)
			}

			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, req)

			if recorder.Code != tc.status {
				t.Fatalf(
					"expected HTTP %d, got %d: %s",
					tc.status,
					recorder.Code,
					recorder.Body.String(),
				)
			}

			if resolver.calls != tc.calls {
				t.Fatalf(
					"expected %d calls, got %d",
					tc.calls,
					resolver.calls,
				)
			}

			if tc.status == 200 {
				if resolver.userID != 42 ||
					resolver.adminID != 7 ||
					resolver.subscriptionID != "sub_fixture" ||
					resolver.reason != "closure request" {
					t.Fatal("incorrect resolution identity")
				}

				body := recorder.Body.String()

				if !strings.Contains(
					body, `"cancel_at_period_end":true`,
				) {
					t.Fatal("missing cancellation evidence")
				}

				if strings.Contains(body, "cus_private_fixture") {
					t.Fatal("private customer identity exposed")
				}
			}
		})
	}
}
