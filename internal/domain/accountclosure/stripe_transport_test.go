package accountclosure

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	stripe "github.com/stripe/stripe-go/v86"
)

func TestClosureStripeHTTPTransport(t *testing.T) {
	cases := []struct {
		name           string
		mode           string
		expectedWrites int32
		success        bool
	}{
		{"01_schedule_cancellation", "normal", 1, true},
		{"02_already_scheduled", "scheduled", 0, true},
		{"03_already_cancelled", "cancelled", 0, true},
		{"04_existing_deadline", "deadline", 0, true},
		{"05_foreign_customer", "foreign_customer", 0, false},
		{"06_foreign_subscription", "foreign_subscription", 0, false},
		{"07_provider_read_failure", "read_failure", 0, false},
		{"08_provider_write_failure", "write_failure", 1, false},
		{"09_unconfirmed_write", "unconfirmed", 1, false},
		{"10_foreign_write_customer", "foreign_write_customer", 1, false},
		{"11_foreign_write_subscription", "foreign_write_subscription", 1, false},
		{"12_unknown_provider_status", "unknown", 1, false},
	}

	originalBackend := stripe.GetBackend(stripe.APIBackend)
	originalKey := stripe.Key

	defer func() {
		stripe.SetBackend(stripe.APIBackend, originalBackend)
		stripe.Key = originalKey
	}()

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var reads atomic.Int32
			var writes atomic.Int32

			server := httptest.NewServer(
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set(
						"Content-Type", "application/json",
					)

					if r.URL.Path != "/v1/subscriptions/sub_closure_test" {
						t.Errorf("unexpected path: %s", r.URL.Path)
						w.WriteHeader(http.StatusNotFound)
						return
					}

					if r.Header.Get("Authorization") !=
						"Bearer sk_test_local_closure_fixture" {
						t.Error("unexpected mock authorization")
						w.WriteHeader(http.StatusUnauthorized)
						return
					}

					id := "sub_closure_test"
					customer := "cus_closure_test"
					status := "active"
					scheduled := false
					var deadline int64

					switch r.Method {
					case http.MethodGet:
						reads.Add(1)

						switch tc.mode {
						case "scheduled":
							scheduled = true
						case "cancelled":
							status = "canceled"
						case "deadline":
							deadline = 1800000000
						case "foreign_customer":
							customer = "cus_foreign"
						case "foreign_subscription":
							id = "sub_foreign"
						case "read_failure":
							w.WriteHeader(http.StatusBadRequest)
							fmt.Fprint(w, `{"error":{"type":"invalid_request_error","message":"controlled read failure"}}`)
							return
						}

					case http.MethodPost:
						writes.Add(1)

						if err := r.ParseForm(); err != nil {
							t.Error(err)
							w.WriteHeader(http.StatusBadRequest)
							return
						}

						if r.Form.Get("cancel_at_period_end") != "true" {
							t.Error("period-end cancellation not requested")
						}

						if r.Header.Get("Idempotency-Key") !=
							"jobira-closure-sub_closure_test" {
							t.Error("incorrect idempotency key")
						}

						scheduled = true

						switch tc.mode {
						case "write_failure":
							w.WriteHeader(http.StatusBadRequest)
							fmt.Fprint(w, `{"error":{"type":"invalid_request_error","message":"controlled write failure"}}`)
							return
						case "unconfirmed":
							scheduled = false
						case "foreign_write_customer":
							customer = "cus_foreign"
						case "foreign_write_subscription":
							id = "sub_foreign"
						case "unknown":
							status = "unexpected_status"
						}

					default:
						t.Errorf("unexpected method: %s", r.Method)
						w.WriteHeader(http.StatusMethodNotAllowed)
						return
					}

					fmt.Fprintf(w,
						`{"id":%q,"object":"subscription","customer":%q,"status":%q,"cancel_at_period_end":%t,"cancel_at":%d}`,
						id, customer, status, scheduled, deadline,
					)
				}),
			)

			defer server.Close()

			stripe.Key = "sk_test_local_closure_fixture"

			stripe.SetBackend(
				stripe.APIBackend,
				stripe.GetBackendWithConfig(
					stripe.APIBackend,
					&stripe.BackendConfig{
						URL:               stripe.String(server.URL),
						HTTPClient:        server.Client(),
						MaxNetworkRetries: stripe.Int64(0),
					},
				),
			)

			provider := NewStripeCancellationProvider()

			service := NewSubscriptionCancellationService(
				provider,
			)

			evidence, err := service.Resolve(
				context.Background(),
				"sub_closure_test",
				"cus_closure_test",
			)

			if (err == nil) != tc.success {
				t.Fatalf("unexpected resolution result: %v", err)
			}

			if reads.Load() != 1 ||
				writes.Load() != tc.expectedWrites {
				t.Fatalf(
					"unexpected HTTP operations: reads=%d writes=%d",
					reads.Load(), writes.Load(),
				)
			}

			if tc.success && !cancellationConfirmed(evidence) {
				t.Fatal("successful response was not confirmed")
			}

			if !tc.success &&
				evidence != (SubscriptionCancellationEvidence{}) {
				t.Fatal("failed request returned success evidence")
			}
		})
	}
}
