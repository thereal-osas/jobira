package billing

import (
	"strings"
	"time"
)

type launchPaidInvoiceEvidence struct {
	RequestID      string
	CustomerID     string
	SubscriptionID string
	InvoiceID      string
	PriceID        string
	CouponID       string

	Currency      string
	Paid          bool
	CompleteLines bool
	Quantity      int64

	SubtotalPence        int64
	DiscountPence        int64
	TotalPence           int64
	AmountPaidPence      int64
	AmountRemainingPence int64
	TaxPence             int64

	InvoiceCreatedAt time.Time
	PaidAt           time.Time
}

type launchStoredInvoiceAuthorization struct {
	RequestID      string
	CustomerID     string
	SubscriptionID string
	InvoiceID      string
	PriceID        string
	CouponID       string

	BaseAmountPence     int64
	DiscountAmountPence int64
	PayableAmountPence  int64

	AuthorizedAt     time.Time
	DiscountStartsAt time.Time
	DiscountEndsAt   time.Time
	Status           string
}

func validLaunchStripeIdentifier(
	value string,
	prefix string,
) bool {
	return strings.HasPrefix(value, prefix) &&
		len(value) > len(prefix) &&
		!strings.ContainsAny(value, " \t\r\n")
}

func verifyLaunchPaidInvoice(
	stored launchStoredInvoiceAuthorization,
	evidence launchPaidInvoiceEvidence,
) error {
	if stored.Status != "submitted" &&
		stored.Status != "paid" {
		return ErrWebhookInvalid
	}

	if stored.RequestID == "" ||
		evidence.RequestID != stored.RequestID ||
		!validLaunchStripeIdentifier(
			evidence.CustomerID, "cus_",
		) ||
		evidence.CustomerID != stored.CustomerID ||
		!validLaunchStripeIdentifier(
			evidence.SubscriptionID, "sub_",
		) ||
		!validLaunchStripeIdentifier(
			evidence.InvoiceID, "in_",
		) ||
		!validLaunchStripeIdentifier(
			evidence.PriceID, "price_",
		) ||
		evidence.PriceID != stored.PriceID ||
		stored.CouponID == "" ||
		evidence.CouponID != stored.CouponID {
		return ErrWebhookInvalid
	}

	if stored.SubscriptionID != "" &&
		evidence.SubscriptionID != stored.SubscriptionID {
		return ErrWebhookInvalid
	}

	if stored.InvoiceID != "" &&
		evidence.InvoiceID != stored.InvoiceID {
		return ErrWebhookInvalid
	}

	if stored.Status == "paid" &&
		(stored.SubscriptionID == "" ||
			stored.InvoiceID == "") {
		return ErrWebhookInvalid
	}

	if !evidence.Paid ||
		!evidence.CompleteLines ||
		evidence.Quantity != 1 ||
		evidence.Currency != "gbp" ||
		evidence.AmountRemainingPence != 0 ||
		evidence.TaxPence != 0 {
		return ErrWebhookInvalid
	}

	if stored.BaseAmountPence <= 0 ||
		stored.BaseAmountPence > 2147483647 ||
		stored.DiscountAmountPence <= 0 ||
		stored.PayableAmountPence <= 0 ||
		stored.DiscountAmountPence !=
			(stored.BaseAmountPence*20+50)/100 ||
		stored.PayableAmountPence !=
			stored.BaseAmountPence-
				stored.DiscountAmountPence {
		return ErrWebhookInvalid
	}

	if evidence.SubtotalPence != stored.BaseAmountPence ||
		evidence.DiscountPence != stored.DiscountAmountPence ||
		evidence.TotalPence != stored.PayableAmountPence ||
		evidence.AmountPaidPence != stored.PayableAmountPence {
		return ErrWebhookInvalid
	}

	if stored.AuthorizedAt.IsZero() ||
		stored.DiscountStartsAt.IsZero() ||
		stored.DiscountEndsAt.IsZero() ||
		evidence.InvoiceCreatedAt.IsZero() ||
		evidence.PaidAt.IsZero() ||
		stored.AuthorizedAt.Before(
			stored.DiscountStartsAt,
		) ||
		!stored.AuthorizedAt.Before(
			stored.DiscountEndsAt,
		) ||
		evidence.InvoiceCreatedAt.Before(
			stored.AuthorizedAt,
		) ||
		!evidence.InvoiceCreatedAt.Before(
			stored.DiscountEndsAt,
		) ||
		evidence.PaidAt.Before(
			evidence.InvoiceCreatedAt,
		) ||
		!evidence.PaidAt.Before(
			stored.DiscountEndsAt,
		) {
		return ErrWebhookInvalid
	}

	return nil
}
