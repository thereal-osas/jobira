package billing

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
)

// PriceKey identifies a plan independently of its database ID, which
// differs between environments.
type PriceKey struct {
	PlanType        string
	Tier            string
	BillingInterval string
}

func (k PriceKey) String() string {
	return k.PlanType + ":" + k.Tier + ":" + k.BillingInterval
}

// ParseStripePriceIDs parses a mapping such as
// "household:standard:monthly=price_123,household:premium:annual=price_456".
func ParseStripePriceIDs(raw string) (map[PriceKey]string, error) {
	prices := map[PriceKey]string{}

	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}

		key, priceID, ok := strings.Cut(entry, "=")
		if !ok {
			return nil, fmt.Errorf("invalid entry %q: expected plan_type:tier:interval=price_id", entry)
		}

		parts := strings.Split(key, ":")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		priceID = strings.TrimSpace(priceID)

		if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" || priceID == "" {
			return nil, fmt.Errorf("invalid entry %q: expected plan_type:tier:interval=price_id", entry)
		}

		if !strings.HasPrefix(priceID, "price_") {
			return nil, fmt.Errorf("invalid entry %q: Stripe price IDs start with price_", entry)
		}

		priceKey := PriceKey{PlanType: parts[0], Tier: parts[1], BillingInterval: parts[2]}

		if _, exists := prices[priceKey]; exists {
			return nil, fmt.Errorf("duplicate entry for %s", priceKey)
		}

		prices[priceKey] = priceID
	}

	if len(prices) == 0 {
		return nil, fmt.Errorf("no price IDs given")
	}

	return prices, nil
}

// SyncStripePriceIDs writes each price ID to the active plan with the
// matching plan type, tier and billing interval. It fails without writing
// anything if any key matches no active plan.
func SyncStripePriceIDs(
	ctx context.Context,
	db *sql.DB,
	prices map[PriceKey]string,
) (int64, error) {
	keys := make([]PriceKey, 0, len(prices))
	for key := range prices {
		keys = append(keys, key)
	}

	sort.Slice(keys, func(i, j int) bool {
		return keys[i].String() < keys[j].String()
	})

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	query := `
		UPDATE subscription_plans
		SET
			stripe_price_id = $1,
			updated_at = NOW()
		WHERE plan_type = $2
		AND subscription_tier = $3
		AND billing_interval = $4
		AND is_active = true
	`

	var total int64

	for _, key := range keys {
		result, err := tx.ExecContext(
			ctx,
			query,
			prices[key],
			key.PlanType,
			key.Tier,
			key.BillingInterval,
		)
		if err != nil {
			return 0, err
		}

		affected, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}

		if affected == 0 {
			return 0, fmt.Errorf("no active plan for %s", key)
		}

		total += affected
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}

	return total, nil
}
