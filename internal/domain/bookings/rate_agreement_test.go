package bookings

import (
	"errors"
	"testing"
	"time"
)

func TestRateAgreementRequestValid(t *testing.T) {
	req := UpsertRateAgreementRequest{
		AmountPence:   1400,
		Currency:      "gbp",
		RateType:      "hourly",
		PaymentMethod: "bank_transfer",
	}

	if err := req.NormalizeAndValidate(); err != nil {
		t.Fatalf("expected valid agreement, got %v", err)
	}

	if req.Currency != CurrencyGBP {
		t.Fatalf("expected GBP, got %s", req.Currency)
	}
}

func TestRateAgreementRequestInvalid(t *testing.T) {
	cases := []UpsertRateAgreementRequest{
		{AmountPence: 0, RateType: "hourly", PaymentMethod: "cash"},
		{AmountPence: -100, RateType: "fixed", PaymentMethod: "cash"},
		{AmountPence: 1400, Currency: "USD", RateType: "hourly", PaymentMethod: "cash"},
		{AmountPence: 1400, RateType: "daily", PaymentMethod: "cash"},
		{AmountPence: 1400, RateType: "fixed", PaymentMethod: "stripe"},
	}

	for _, req := range cases {
		err := req.NormalizeAndValidate()

		if !errors.Is(err, ErrInvalidRateAgreement) {
			t.Fatalf("expected invalid agreement error for %+v, got %v", req, err)
		}
	}
}

func TestRateAgreementRequiresBothApprovals(t *testing.T) {
	now := time.Now()

	agreement := RateAgreement{}

	if agreement.IsFullyApproved() {
		t.Fatal("agreement without approvals must not be approved")
	}

	agreement.ClientApprovedAt = &now

	if agreement.IsFullyApproved() {
		t.Fatal("client approval alone must not be enough")
	}

	agreement.CleanerApprovedAt = &now

	if !agreement.IsFullyApproved() {
		t.Fatal("both approvals should complete agreement")
	}
}
