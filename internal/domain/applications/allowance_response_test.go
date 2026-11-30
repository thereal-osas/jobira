package applications

import (
	"errors"
	"fmt"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
	"github.com/rodrigueghenda/jobira/internal/domain/subscriptions/usage"
)

func TestAllowanceErrorSecurityHTTPMapping(t *testing.T) {
	daily := "You have reached today's application limit."
	total := "You have reached your available application allowance."

	cases := []struct {
		err     error
		message string
		mapped  bool
	}{
		{
			subscriptionaccess.ErrDailyApplicationLimit,
			daily, true,
		},
		{
			subscriptionaccess.ErrApplicationLimitReached,
			total, true,
		},
		{
			usage.ErrApplicationLimitReached,
			total, true,
		},
		{
			fmt.Errorf("wrapped: %w",
				subscriptionaccess.ErrDailyApplicationLimit),
			daily, true,
		},
		{
			fmt.Errorf("wrapped: %w",
				usage.ErrApplicationLimitReached),
			total, true,
		},
		{
			subscriptionaccess.ErrAccessNotFound,
			"", false,
		},
		{
			errors.New("database failure"),
			"", false,
		},
		{
			nil,
			"", false,
		},
	}

	for i, tc := range cases {
		message, mapped := applicationAllowanceMessage(tc.err)

		if message != tc.message || mapped != tc.mapped {
			t.Fatalf("case %d: message=%q mapped=%v",
				i, message, mapped)
		}
	}
}
