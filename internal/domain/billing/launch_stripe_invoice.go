package billing

import (
	"encoding/json"
	"time"

	"github.com/stripe/stripe-go/v86"
)

type launchStripeInvoiceDetails struct {
	InvoiceID           string
	CustomerID          string
	SubscriptionID      string
	PriceID             string
	CouponID            string
	PeriodStart         time.Time
	PeriodEnd           time.Time
	CreatedAt           time.Time
	PaidAt              time.Time
	BaseAmountPence     int64
	DiscountAmountPence int64
	PayableAmountPence  int64
}

func extractLaunchStripeInvoice(
	invoice *stripe.Invoice,
	subscription *stripe.Subscription,
) (launchStripeInvoiceDetails, error) {
	return extractLaunchStripeInvoiceForReason(
		invoice, subscription, "subscription_create",
	)
}

func extractLaunchStripeInvoiceForReason(
	invoice *stripe.Invoice,
	subscription *stripe.Subscription,
	billingReason string,
) (launchStripeInvoiceDetails, error) {
	var result launchStripeInvoiceDetails

	if invoice == nil ||
		subscription == nil ||
		invoice.Customer == nil ||
		subscription.Customer == nil ||
		invoice.Customer.ID == "" ||
		invoice.Customer.ID != subscription.Customer.ID ||
		subscription.ID == "" ||
		string(subscription.Status) != "active" ||
		invoice.Parent == nil ||
		invoice.Parent.SubscriptionDetails == nil ||
		invoice.Parent.SubscriptionDetails.Subscription == nil ||
		invoice.Parent.SubscriptionDetails.Subscription.ID != subscription.ID ||
		invoice.ID == "" ||
		string(invoice.Status) != "paid" ||
		string(invoice.Currency) != "gbp" ||
		string(invoice.BillingReason) != billingReason ||
		invoice.AmountRemaining != 0 ||
		invoice.AmountOverpaid != 0 ||
		invoice.AmountPaidOffStripe != 0 ||
		invoice.StartingBalance != 0 ||
		invoice.EndingBalance != 0 ||
		invoice.AmountShipping != 0 ||
		invoice.PrePaymentCreditNotesAmount != 0 ||
		invoice.PostPaymentCreditNotesAmount != 0 ||
		invoice.Lines == nil ||
		invoice.Lines.HasMore ||
		len(invoice.Lines.Data) != 1 ||
		subscription.Items == nil ||
		subscription.Items.HasMore ||
		len(subscription.Items.Data) != 1 {
		return result, ErrWebhookInvalid
	}

	line := invoice.Lines.Data[0]
	item := subscription.Items.Data[0]

	if line == nil ||
		item == nil ||
		item.Price == nil ||
		item.Price.ID == "" ||
		item.Quantity != 1 ||
		line.Quantity != 1 ||
		line.Invoice != invoice.ID ||
		string(line.Currency) != "gbp" ||
		line.Period == nil ||
		line.Amount <= 0 ||
		line.Subtotal != line.Amount ||
		invoice.Subtotal != line.Amount {
		return result, ErrWebhookInvalid
	}

	periodStart, periodEnd, err :=
		subscriptionPeriod(subscription)

	if err != nil {
		return result, err
	}

	if line.Period.Start != periodStart.Unix() ||
		line.Period.End != periodEnd.Unix() {
		return result, ErrWebhookInvalid
	}

	raw, err := json.Marshal(line)
	if err != nil {
		return result, err
	}

	var wire struct {
		Pricing *struct {
			Type         string `json:"type"`
			PriceDetails *struct {
				Price json.RawMessage `json:"price"`
			} `json:"price_details"`
		} `json:"pricing"`
		Parent *struct {
			Type                    string `json:"type"`
			SubscriptionItemDetails *struct {
				Subscription     string `json:"subscription"`
				SubscriptionItem string `json:"subscription_item"`
				Proration        bool   `json:"proration"`
			} `json:"subscription_item_details"`
		} `json:"parent"`
	}

	if err := json.Unmarshal(raw, &wire); err != nil {
		return result, err
	}

	if wire.Pricing == nil ||
		wire.Pricing.Type != "price_details" ||
		wire.Pricing.PriceDetails == nil ||
		launchStripeReferenceID(wire.Pricing.PriceDetails.Price) != item.Price.ID ||
		wire.Parent == nil ||
		wire.Parent.Type != "subscription_item_details" ||
		wire.Parent.SubscriptionItemDetails == nil ||
		wire.Parent.SubscriptionItemDetails.Proration ||
		wire.Parent.SubscriptionItemDetails.Subscription != subscription.ID ||
		item.ID == "" ||
		wire.Parent.SubscriptionItemDetails.SubscriptionItem != item.ID {
		return result, ErrWebhookInvalid
	}

	for _, tax := range invoice.TotalTaxes {
		if tax == nil || tax.Amount != 0 {
			return result, ErrWebhookInvalid
		}
	}

	if len(invoice.TotalDiscountAmounts) != 1 ||
		len(invoice.Discounts) != 1 ||
		len(line.DiscountAmounts) != 1 {
		return result, ErrWebhookInvalid
	}

	totalDiscount := invoice.TotalDiscountAmounts[0]
	lineDiscount := line.DiscountAmounts[0]
	discount := invoice.Discounts[0]

	if totalDiscount == nil ||
		lineDiscount == nil ||
		discount == nil ||
		totalDiscount.Discount == nil ||
		lineDiscount.Discount == nil ||
		discount.ID == "" ||
		totalDiscount.Discount.ID != discount.ID ||
		lineDiscount.Discount.ID != discount.ID ||
		discount.Source == nil ||
		string(discount.Source.Type) != "coupon" ||
		discount.Source.Coupon == nil ||
		discount.Source.Coupon.ID == "" ||
		discount.PromotionCode != nil ||
		discount.Deleted ||
		totalDiscount.Amount <= 0 ||
		lineDiscount.Amount != totalDiscount.Amount {
		return result, ErrWebhookInvalid
	}

	if err := verifyLaunchDiscountPretaxCredits(
		invoice.TotalPretaxCreditAmounts,
		discount.ID,
		totalDiscount.Amount,
	); err != nil {
		return result, err
	}

	if err := verifyLaunchDiscountPretaxCredits(
		line.PretaxCreditAmounts,
		discount.ID,
		lineDiscount.Amount,
	); err != nil {
		return result, err
	}

	payable := line.Amount - totalDiscount.Amount

	if payable <= 0 ||
		invoice.Total != payable ||
		invoice.AmountDue != payable ||
		invoice.AmountPaid != payable ||
		invoice.Created <= 0 ||
		invoice.StatusTransitions == nil ||
		invoice.StatusTransitions.PaidAt < invoice.Created {
		return result, ErrWebhookInvalid
	}

	result = launchStripeInvoiceDetails{
		InvoiceID:      invoice.ID,
		CustomerID:     invoice.Customer.ID,
		SubscriptionID: subscription.ID,
		PriceID:        item.Price.ID,
		CouponID:       discount.Source.Coupon.ID,
		PeriodStart:    periodStart,
		PeriodEnd:      periodEnd,
		CreatedAt:      time.Unix(invoice.Created, 0).UTC(),
		PaidAt: time.Unix(
			invoice.StatusTransitions.PaidAt, 0,
		).UTC(),
		BaseAmountPence:     line.Amount,
		DiscountAmountPence: totalDiscount.Amount,
		PayableAmountPence:  payable,
	}

	return result, nil
}

func launchStripeReferenceID(raw json.RawMessage) string {
	var id string

	if err := json.Unmarshal(raw, &id); err == nil {
		return id
	}

	var object struct {
		ID string `json:"id"`
	}

	if err := json.Unmarshal(raw, &object); err != nil {
		return ""
	}

	return object.ID
}

func verifyLaunchDiscountPretaxCredits(
	credits any,
	discountID string,
	discountAmount int64,
) error {
	if discountID == "" || discountAmount <= 0 {
		return ErrWebhookInvalid
	}

	raw, err := json.Marshal(credits)
	if err != nil {
		return err
	}

	var entries []*struct {
		Type                     string          `json:"type"`
		Amount                   int64           `json:"amount"`
		Discount                 json.RawMessage `json:"discount"`
		CreditBalanceTransaction json.RawMessage `json:"credit_balance_transaction"`
	}

	if err := json.Unmarshal(raw, &entries); err != nil {
		return ErrWebhookInvalid
	}

	// Older Stripe representations may omit these entries.
	// The invoice and line discount totals are validated separately.
	if len(entries) == 0 {
		return nil
	}

	// Only the already-validated single discount is permitted.
	if len(entries) != 1 {
		return ErrWebhookInvalid
	}

	entry := entries[0]

	if entry == nil ||
		entry.Type != "discount" ||
		entry.Amount != discountAmount ||
		launchStripeReferenceID(entry.Discount) != discountID {
		return ErrWebhookInvalid
	}

	// Never accept an additional credit balance transaction.
	if len(entry.CreditBalanceTransaction) != 0 &&
		string(entry.CreditBalanceTransaction) != "null" {
		return ErrWebhookInvalid
	}

	return nil
}
