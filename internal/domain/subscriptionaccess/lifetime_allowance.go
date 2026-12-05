package subscriptionaccess

// LifetimeAllowanceAvailable evaluates permanent free usage
// independently of paid activity and daily analytics.
func LifetimeAllowanceAvailable(used, limit int) bool {
	return used >= 0 && limit > 0 && used < limit
}

// ConsumesLifetimeAllowance identifies successful activity
// that must consume a permanent free allowance.
func ConsumesLifetimeAllowance(
	paid bool,
	trial bool,
	launchPromotion bool,
	payg bool,
) bool {
	return !paid && !trial && !launchPromotion && !payg
}

func RemainingLifetimeAllowance(used, limit int) int {
	if used < 0 || limit <= 0 || used >= limit {
		return 0
	}

	return limit - used
}
