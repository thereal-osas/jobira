package billing

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

type companySeatCatalogueReader interface {
	GetCompanySeatBillingPlan(
		context.Context,
		string,
	) (*companySeatBillingPlan, error)
}

func (r *SQLRepository) GetCompanySeatBillingPlan(
	ctx context.Context,
	priceID string,
) (*companySeatBillingPlan, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if strings.TrimSpace(priceID) == "" {
		return nil, ErrInvalidInput
	}

	const query = `
        SELECT
            sp.id,
            sp.plan_type,
            sp.subscription_tier,
            sp.billing_interval,
            sp.stripe_price_id,
            COALESCE(csp.stripe_price_id, ''),
            COALESCE(csp.amount_pence, 0),
            COALESCE(csp.currency, ''),
            COALESCE(csp.is_active, false)
        FROM subscription_plans sp
        LEFT JOIN company_seat_prices csp
          ON csp.billing_interval = sp.billing_interval
         AND sp.plan_type = 'company'
         AND sp.subscription_tier IN ('standard', 'premium')
        WHERE sp.stripe_price_id = $1
          AND sp.is_active = true
    `

	rows, err := r.db.QueryContext(
		ctx,
		query,
		priceID,
	)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}

		return nil, ErrPlanNotFound
	}

	var plan companySeatBillingPlan

	if err := rows.Scan(
		&plan.PlanID,
		&plan.Family,
		&plan.Tier,
		&plan.Interval,
		&plan.BasePriceID,
		&plan.SeatPriceID,
		&plan.SeatAmountPence,
		&plan.SeatCurrency,
		&plan.SeatPriceActive,
	); err != nil {
		return nil, err
	}

	if rows.Next() {
		return nil, ErrInvalidCompanySeatItems
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	if plan.PlanID == 0 ||
		plan.BasePriceID != priceID {
		return nil, ErrInvalidCompanySeatItems
	}

	return &plan, nil
}

func companySeatCatalogueLookup(
	repo interface{},
) (companySeatPlanLookup, error) {
	reader, ok := repo.(companySeatCatalogueReader)

	if !ok {
		return nil, ErrInvalidCompanySeatItems
	}

	return func(
		ctx context.Context,
		priceID string,
	) (*companySeatBillingPlan, error) {
		plan, err := reader.GetCompanySeatBillingPlan(
			ctx, priceID,
		)

		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrPlanNotFound
		}

		return plan, err
	}, nil
}

var _ companySeatCatalogueReader = (*SQLRepository)(nil)
