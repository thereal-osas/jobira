package accountclosure

import (
	"context"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/transport/http/middleware"
)

var _ middleware.AccountStatusChecker = (*ClosureAccountStatusChecker)(nil)

func TestClosureAuthenticationPolicy(t *testing.T) {
	cases := []struct {
		name    string
		state   State
		allowed bool
	}{
		{"01_active", StateActive, true},
		{"02_closing", StateClosing, true},
		{"03_closed", StateClosed, true},
		{"04_suspended", State("suspended"), false},
		{"05_empty", State(""), false},
		{"06_unknown", State("unknown"), false},
		{"07_uppercase", State("ACTIVE"), false},
		{"08_whitespace", State("active "), false},
		{"09_pending", State("pending"), false},
		{"10_deleted", State("deleted"), false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := allowsClosureAuthentication(tc.state); got != tc.allowed {
				t.Fatalf("allowed=%v expected=%v", got, tc.allowed)
			}
		})
	}

	t.Run("11_nil_checker", func(t *testing.T) {
		var checker *ClosureAccountStatusChecker

		allowed, err := checker.IsActive(
			context.Background(), 1,
		)

		if allowed || err == nil {
			t.Fatal("nil checker must fail closed")
		}
	})

	t.Run("12_missing_database", func(t *testing.T) {
		checker := NewClosureAccountStatusChecker(nil)

		allowed, err := checker.IsActive(
			context.Background(), 1,
		)

		if allowed || err == nil {
			t.Fatal("missing database must fail closed")
		}
	})
}
