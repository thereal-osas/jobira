package admin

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
)

type commandCentreReaderFunc func(
	context.Context,
) (*CommandCentreOverview, error)

func (f commandCentreReaderFunc) Overview(
	ctx context.Context,
) (*CommandCentreOverview, error) {
	return f(ctx)
}

func TestCommandCentreHTTP(t *testing.T) {
	calls := 0

	result := &CommandCentreOverview{
		GeneratedAt: time.Now().UTC(),
		Accounts: CommandCentreAccounts{
			Total:   12,
			Enabled: 12,
			ByFamily: map[string]int64{
				"solo":         3,
				"unclassified": 9,
			},
		},
		Revenue: CommandCentreRevenue{
			Currency:                          "GBP",
			RecordedSubscriptionPaymentsPence: 899,
		},
	}

	handler := NewCommandCentreHandler(
		commandCentreReaderFunc(func(
			ctx context.Context,
		) (*CommandCentreOverview, error) {
			calls++

			if _, ok := ctx.Deadline(); !ok {
				t.Error("Missing repository deadline")
			}

			return result, nil
		}),
	)

	// Test doubles for the existing authentication and role
	// middleware. Production route wiring is checked separately.
	auth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.Header.Get("X-Test-Role") == "" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}

			next.ServeHTTP(w, r)
		})
	}

	adminOnly := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			if r.Header.Get("X-Test-Role") != "admin" {
				w.WriteHeader(http.StatusForbidden)
				return
			}

			next.ServeHTTP(w, r)
		})
	}

	router := chi.NewRouter()

	router.With(auth, adminOnly).
		Get("/admin/command-centre", handler.Overview)

	request := func(method, role string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(
			method, "/admin/command-centre", nil,
		)

		if role != "" {
			req.Header.Set("X-Test-Role", role)
		}

		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		return rec
	}

	t.Run("01_unauthenticated_denied", func(t *testing.T) {
		before := calls
		rec := request(http.MethodGet, "")

		if rec.Code != http.StatusUnauthorized || calls != before {
			t.Fatal("Unauthenticated request reached repository")
		}
	})

	t.Run("02_cleaner_denied", func(t *testing.T) {
		before := calls
		rec := request(http.MethodGet, "cleaner")

		if rec.Code != http.StatusForbidden || calls != before {
			t.Fatal("Cleaner request reached repository")
		}
	})

	t.Run("03_client_denied", func(t *testing.T) {
		before := calls
		rec := request(http.MethodGet, "client")

		if rec.Code != http.StatusForbidden || calls != before {
			t.Fatal("Client request reached repository")
		}
	})

	t.Run("04_company_and_recruiter_denied", func(t *testing.T) {
		before := calls

		for _, role := range []string{"company", "recruiter"} {
			rec := request(http.MethodGet, role)

			if rec.Code != http.StatusForbidden {
				t.Fatal("Non-admin workspace gained access")
			}
		}

		if calls != before {
			t.Fatal("Unauthorized repository access")
		}
	})

	t.Run("05_admin_success", func(t *testing.T) {
		before := calls
		rec := request(http.MethodGet, "admin")

		if rec.Code != http.StatusOK || calls != before+1 {
			t.Fatal("Admin request failed")
		}
	})

	t.Run("06_response_contract", func(t *testing.T) {
		rec := request(http.MethodGet, "admin")

		var body map[string]json.RawMessage

		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}

		for _, key := range []string{
			"generated_at", "accounts", "marketplace",
			"revenue", "activity", "moderation",
		} {
			if _, ok := body[key]; !ok {
				t.Fatalf("Missing response section: %s", key)
			}
		}
	})

	t.Run("07_private_cache_and_content_type", func(t *testing.T) {
		rec := request(http.MethodGet, "admin")

		if rec.Header().Get("Cache-Control") != "no-store" ||
			rec.Header().Get("Content-Type") != "application/json" {
			t.Fatal("Incorrect admin response headers")
		}
	})

	t.Run("08_repository_error_redacted", func(t *testing.T) {
		failing := NewCommandCentreHandler(
			commandCentreReaderFunc(func(
				context.Context,
			) (*CommandCentreOverview, error) {
				return nil, errors.New("private SQL diagnostic")
			}),
		)

		rec := httptest.NewRecorder()

		failing.Overview(rec, httptest.NewRequest(
			http.MethodGet, "/admin/command-centre", nil,
		))

		if rec.Code != http.StatusInternalServerError ||
			strings.Contains(rec.Body.String(), "private SQL diagnostic") ||
			rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("Repository error not safely handled")
		}
	})

	t.Run("09_nil_repository_result", func(t *testing.T) {
		empty := NewCommandCentreHandler(
			commandCentreReaderFunc(func(
				context.Context,
			) (*CommandCentreOverview, error) {
				return nil, nil
			}),
		)

		rec := httptest.NewRecorder()

		empty.Overview(rec, httptest.NewRequest(
			http.MethodGet, "/admin/command-centre", nil,
		))

		if rec.Code != http.StatusInternalServerError {
			t.Fatal("Nil repository result was accepted")
		}
	})

	t.Run("10_mutation_method_denied", func(t *testing.T) {
		before := calls
		rec := request(http.MethodPost, "admin")

		if rec.Code != http.StatusMethodNotAllowed ||
			calls != before {
			t.Fatal("Unexpected mutation access")
		}
	})
}
