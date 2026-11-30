package applications

import (
	"errors"

	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
	"github.com/rodrigueghenda/jobira/internal/domain/subscriptions/usage"
)

func applicationAllowanceMessage(err error) (string, bool) {
	switch {
	case errors.Is(err, subscriptionaccess.ErrDailyApplicationLimit):
		return "You have reached today's application limit.", true

	case errors.Is(err, subscriptionaccess.ErrApplicationLimitReached):
		return "You have reached your available application allowance.", true

	case errors.Is(err, usage.ErrApplicationLimitReached):
		return "You have reached your available application allowance.", true

	default:
		return "", false
	}
}
