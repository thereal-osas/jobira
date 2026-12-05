package billing

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/stripe/stripe-go/v86"
)

type companySeatRenewalWriter interface {
	RenewUserSubscriptionWithSeats(
		context.Context,
		string,
		string,
		time.Time,
		time.Time,
		uint,
		string,
		companySeatPaymentEvidence,
		resolvedCompanySeatItems,
	) error
}

func companySeatEvidenceFromInvoice(
	invoice *stripe.Invoice,
) (companySeatPaymentEvidence, error) {
	var evidence companySeatPaymentEvidence

	if invoice == nil ||
		invoice.Customer == nil ||
		invoice.Parent == nil ||
		invoice.Parent.SubscriptionDetails == nil ||
		invoice.Parent.SubscriptionDetails.Subscription == nil {
		return evidence, ErrInvalidCompanySeatPayment
	}

	raw, err := json.Marshal(invoice)
	if err != nil {
		return evidence, err
	}

	var wire struct {
		ID                string `json:"id"`
		Status            string `json:"status"`
		Currency          string `json:"currency"`
		AmountRemaining   int64  `json:"amount_remaining"`
		StatusTransitions *struct {
			PaidAt int64 `json:"paid_at"`
		} `json:"status_transitions"`
		Lines *struct {
			HasMore bool `json:"has_more"`
			Data    []struct {
				Quantity int64 `json:"quantity"`
				Amount   int64 `json:"amount"`
				Period   *struct {
					Start int64 `json:"start"`
					End   int64 `json:"end"`
				} `json:"period"`
				Parent *struct {
					SubscriptionItemDetails *struct {
						Subscription     string `json:"subscription"`
						SubscriptionItem string `json:"subscription_item"`
						Proration        bool   `json:"proration"`
					} `json:"subscription_item_details"`
				} `json:"parent"`
				Pricing *struct {
					PriceDetails *struct {
						Price json.RawMessage `json:"price"`
					} `json:"price_details"`
				} `json:"pricing"`
			} `json:"data"`
		} `json:"lines"`
	}

	if err := json.Unmarshal(raw, &wire); err != nil {
		return evidence, err
	}

	if wire.Lines == nil ||
		wire.Lines.HasMore ||
		wire.StatusTransitions == nil ||
		wire.StatusTransitions.PaidAt <= 0 {
		return evidence, ErrInvalidCompanySeatPayment
	}

	evidence = companySeatPaymentEvidence{
		InvoiceID:       wire.ID,
		CustomerID:      invoice.Customer.ID,
		SubscriptionID:  invoice.Parent.SubscriptionDetails.Subscription.ID,
		Status:          wire.Status,
		Currency:        wire.Currency,
		AmountRemaining: wire.AmountRemaining,
		PaidAt:          time.Unix(wire.StatusTransitions.PaidAt, 0).UTC(),
		LinesComplete:   true,
	}

	for _, line := range wire.Lines.Data {
		if line.Parent == nil ||
			line.Parent.SubscriptionItemDetails == nil {
			continue
		}

		details := line.Parent.SubscriptionItemDetails

		if details.Subscription != evidence.SubscriptionID ||
			line.Period == nil ||
			line.Pricing == nil ||
			line.Pricing.PriceDetails == nil {
			return evidence, ErrInvalidCompanySeatPayment
		}

		var priceID string

		price := line.Pricing.PriceDetails.Price

		if err := json.Unmarshal(price, &priceID); err != nil {
			var expanded struct {
				ID string `json:"id"`
			}

			if err := json.Unmarshal(price, &expanded); err != nil {
				return evidence, ErrInvalidCompanySeatPayment
			}

			priceID = expanded.ID
		}

		if priceID == "" ||
			details.SubscriptionItem == "" ||
			line.Period.Start <= 0 ||
			line.Period.End <= line.Period.Start {
			return evidence, ErrInvalidCompanySeatPayment
		}

		evidence.Lines = append(
			evidence.Lines,
			companySeatInvoiceLine{
				SubscriptionItemID: details.SubscriptionItem,
				PriceID:            priceID,
				Quantity:           line.Quantity,
				Amount:             line.Amount,
				PeriodStart:        time.Unix(line.Period.Start, 0).UTC(),
				PeriodEnd:          time.Unix(line.Period.End, 0).UTC(),
				Proration:          details.Proration,
			},
		)
	}

	return evidence, nil
}

func (r *SQLRepository) RenewUserSubscriptionWithSeats(
	ctx context.Context,
	customerID string,
	subscriptionID string,
	periodStart time.Time,
	periodEnd time.Time,
	planID uint,
	priceID string,
	evidence companySeatPaymentEvidence,
	items resolvedCompanySeatItems,
) error {
	return r.renewUserSubscriptionWithSeatEvidence(
		ctx,
		customerID,
		subscriptionID,
		periodStart,
		periodEnd,
		planID,
		priceID,
		&evidence,
		&items,
	)
}

func persistVerifiedCompanySeats(
	ctx context.Context,
	tx *sql.Tx,
	payment *verifiedCompanySeatPayment,
	basePriceID string,
) error {
	if payment == nil {
		return ErrInvalidCompanySeatPayment
	}

	amount, valid := companySeatPricePence(
		payment.BillingInterval,
	)
	if !valid {
		return ErrInvalidCompanySeatPayment
	}

	var planID uint

	err := tx.QueryRowContext(ctx, `
        SELECT sp.id
        FROM subscription_plans sp
        JOIN company_seat_prices csp
          ON csp.billing_interval = sp.billing_interval
        WHERE sp.id = $1
          AND sp.stripe_price_id = $2
          AND sp.plan_type = 'company'
          AND sp.subscription_tier IN ('standard', 'premium')
          AND sp.is_active = true
          AND csp.billing_interval = $3
          AND csp.stripe_price_id = $4
          AND csp.amount_pence = $5
          AND csp.currency = 'gbp'
          AND csp.is_active = true
        FOR SHARE OF sp, csp
    `,
		payment.PlanID,
		basePriceID,
		payment.BillingInterval,
		payment.PriceID,
		amount,
	).Scan(&planID)

	if err == sql.ErrNoRows {
		return ErrInvalidCompanySeatPayment
	}
	if err != nil {
		return err
	}

	result, err := tx.ExecContext(ctx, `
        INSERT INTO company_paid_seat_entitlements (
            user_id,
            plan_id,
            stripe_subscription_id,
            stripe_subscription_item_id,
            stripe_price_id,
            stripe_invoice_id,
            billing_interval,
            quantity,
            paid_period_end,
            verified_at
        )
        VALUES (
            $1, $2, $3, $4, $5,
            $6, $7, $8, $9, NOW()
        )
        ON CONFLICT (user_id) DO UPDATE
        SET plan_id = EXCLUDED.plan_id,
            stripe_subscription_id =
                EXCLUDED.stripe_subscription_id,
            stripe_subscription_item_id =
                EXCLUDED.stripe_subscription_item_id,
            stripe_price_id = EXCLUDED.stripe_price_id,
            stripe_invoice_id = EXCLUDED.stripe_invoice_id,
            billing_interval = EXCLUDED.billing_interval,
            quantity = EXCLUDED.quantity,
            paid_period_end = EXCLUDED.paid_period_end,
            verified_at = NOW()
        WHERE
            company_paid_seat_entitlements.stripe_subscription_id
                <> EXCLUDED.stripe_subscription_id
            OR company_paid_seat_entitlements.paid_period_end
                < EXCLUDED.paid_period_end
            OR (
                company_paid_seat_entitlements.paid_period_end
                    = EXCLUDED.paid_period_end
                AND company_paid_seat_entitlements.plan_id
                    = EXCLUDED.plan_id
                AND company_paid_seat_entitlements.quantity
                    <= EXCLUDED.quantity
                AND company_paid_seat_entitlements.stripe_subscription_item_id
                    = EXCLUDED.stripe_subscription_item_id
                AND company_paid_seat_entitlements.stripe_price_id
                    = EXCLUDED.stripe_price_id
            )
    `,
		payment.UserID,
		payment.PlanID,
		payment.SubscriptionID,
		payment.SubscriptionItemID,
		payment.PriceID,
		payment.InvoiceID,
		payment.BillingInterval,
		payment.Quantity,
		payment.PaidPeriodEnd,
	)

	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected != 1 {
		return ErrInvalidCompanySeatPayment
	}

	return nil
}

var _ companySeatRenewalWriter = (*SQLRepository)(nil)
