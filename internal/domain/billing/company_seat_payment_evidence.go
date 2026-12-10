package billing

import (
	"errors"
	"strings"
	"time"
)

var ErrInvalidCompanySeatPayment = errors.New(
	"invalid company seat payment evidence",
)

type companySeatPaymentEvidence struct {
	InvoiceID       string
	CustomerID      string
	SubscriptionID  string
	Status          string
	Currency        string
	AmountRemaining int64
	PaidAt          time.Time
	LinesComplete   bool
	Lines           []companySeatInvoiceLine
}

type companySeatInvoiceLine struct {
	SubscriptionItemID string
	PriceID            string
	Quantity           int64
	Amount             int64
	PeriodStart        time.Time
	PeriodEnd          time.Time
	Proration          bool
}

type companySeatPaymentExpectation struct {
	UserID         uint
	PlanID         uint
	CustomerID     string
	SubscriptionID string
	PeriodStart    time.Time
	PeriodEnd      time.Time
	Items          resolvedCompanySeatItems
}

type verifiedCompanySeatPayment struct {
	UserID             uint
	PlanID             uint
	SubscriptionID     string
	SubscriptionItemID string
	PriceID            string
	InvoiceID          string
	BillingInterval    string
	Quantity           int64
	PaidPeriodEnd      time.Time
}

func verifyCompanySeatPayment(
	evidence companySeatPaymentEvidence,
	expected companySeatPaymentExpectation,
	now time.Time,
) (*verifiedCompanySeatPayment, error) {
	if expected.UserID == 0 ||
		expected.PlanID == 0 ||
		expected.Items.PlanID != expected.PlanID ||
		expected.Items.Quantity <= 0 ||
		expected.Items.Quantity > 2147483643 ||
		strings.TrimSpace(expected.CustomerID) == "" ||
		strings.TrimSpace(expected.SubscriptionID) == "" ||
		strings.TrimSpace(expected.Items.SeatItemID) == "" ||
		strings.TrimSpace(expected.Items.SeatPriceID) == "" ||
		strings.TrimSpace(expected.Items.BasePriceID) == "" ||
		expected.Items.BasePriceID == expected.Items.SeatPriceID {
		return nil, ErrInvalidCompanySeatPayment
	}

	if _, valid := companySeatPricePence(
		expected.Items.Interval,
	); !valid {
		return nil, ErrInvalidCompanySeatPayment
	}

	if strings.TrimSpace(evidence.InvoiceID) == "" ||
		evidence.CustomerID != expected.CustomerID ||
		evidence.SubscriptionID != expected.SubscriptionID ||
		evidence.Status != "paid" ||
		evidence.Currency != "gbp" ||
		evidence.AmountRemaining != 0 ||
		!evidence.LinesComplete ||
		evidence.PaidAt.IsZero() ||
		evidence.PaidAt.After(now) ||
		expected.PeriodStart.IsZero() ||
		!expected.PeriodEnd.After(expected.PeriodStart) ||
		!expected.PeriodEnd.After(now) ||
		expected.PeriodStart.After(now) ||
		evidence.PaidAt.Before(expected.PeriodStart) ||
		!evidence.PaidAt.Before(expected.PeriodEnd) {
		return nil, ErrInvalidCompanySeatPayment
	}

	matched := false

	for _, line := range evidence.Lines {
		sameItem := line.SubscriptionItemID ==
			expected.Items.SeatItemID

		samePrice := line.PriceID ==
			expected.Items.SeatPriceID

		if !sameItem && !samePrice {
			continue
		}

		if !sameItem ||
			!samePrice ||
			matched ||
			line.Quantity != expected.Items.Quantity ||
			line.Amount <= 0 ||
			line.Proration ||
			!line.PeriodStart.Equal(expected.PeriodStart) ||
			!line.PeriodEnd.Equal(expected.PeriodEnd) {
			return nil, ErrInvalidCompanySeatPayment
		}

		matched = true
	}

	if !matched {
		return nil, ErrInvalidCompanySeatPayment
	}

	return &verifiedCompanySeatPayment{
		UserID:             expected.UserID,
		PlanID:             expected.PlanID,
		SubscriptionID:     expected.SubscriptionID,
		SubscriptionItemID: expected.Items.SeatItemID,
		PriceID:            expected.Items.SeatPriceID,
		InvoiceID:          evidence.InvoiceID,
		BillingInterval:    expected.Items.Interval,
		Quantity:           expected.Items.Quantity,
		PaidPeriodEnd:      expected.PeriodEnd,
	}, nil
}
