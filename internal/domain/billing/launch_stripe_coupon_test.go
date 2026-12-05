package billing

import (
	"strings"
	"testing"
	"time"
)

func TestCommercialLaunchStripeCoupon(t *testing.T) {
	now := time.Date(
		2027, time.June, 1,
		12, 0, 0, 0, time.UTC,
	)

	expiry := now.AddDate(0, 1, 0)

	type scenario struct {
		name    string
		product string
		key     string
		at      time.Time
		mutate  func(*launchInvoiceAuthorization)
		allowed bool
	}

	cases := []scenario{
		{"valid_coupon", "prod_jobira", "request1", now, nil, true},
		{"before_expiry", "prod_jobira", "request2", expiry.Add(-time.Second), nil, true},
		{"exact_expiry", "prod_jobira", "request3", expiry, nil, false},
		{"after_expiry", "prod_jobira", "request4", expiry.Add(time.Second), nil, false},
		{"missing_date", "prod_jobira", "request5", time.Time{}, nil, false},
		{"missing_product", "", "request6", now, nil, false},
		{"invalid_product_prefix", "price_jobira", "request7", now, nil, false},
		{"empty_product_suffix", "prod_", "request8", now, nil, false},
		{"product_whitespace", "prod_job ira", "request9", now, nil, false},
		{"missing_key", "prod_jobira", "", now, nil, false},
		{"whitespace_key", "prod_jobira", " request", now, nil, false},
		{"oversized_key", "prod_jobira", strings.Repeat("x", 201), now, nil, false},
		{
			"zero_base", "prod_jobira", "request13", now,
			func(a *launchInvoiceAuthorization) {
				a.BaseAmountPence = 0
			}, false,
		},
		{
			"negative_base", "prod_jobira", "request14", now,
			func(a *launchInvoiceAuthorization) {
				a.BaseAmountPence = -899
			}, false,
		},
		{
			"oversized_base", "prod_jobira", "request15", now,
			func(a *launchInvoiceAuthorization) {
				a.BaseAmountPence = 2147483648
			}, false,
		},
		{
			"zero_discount", "prod_jobira", "request16", now,
			func(a *launchInvoiceAuthorization) {
				a.DiscountAmountPence = 0
			}, false,
		},
		{
			"incorrect_discount", "prod_jobira", "request17", now,
			func(a *launchInvoiceAuthorization) {
				a.DiscountAmountPence = 181
			}, false,
		},
		{
			"incorrect_payable", "prod_jobira", "request18", now,
			func(a *launchInvoiceAuthorization) {
				a.PayableAmountPence = 718
			}, false,
		},
		{
			"missing_expiry", "prod_jobira", "request19", now,
			func(a *launchInvoiceAuthorization) {
				a.DiscountEndsAt = nil
			}, false,
		},
		{
			"subsecond_expiry", "prod_jobira", "request20", now,
			func(a *launchInvoiceAuthorization) {
				end := now.Add(time.Nanosecond)
				a.DiscountEndsAt = &end
			}, false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			authorization := launchInvoiceAuthorization{
				BaseAmountPence:     899,
				DiscountAmountPence: 180,
				PayableAmountPence:  719,
				DiscountEndsAt:      &expiry,
			}

			if tc.mutate != nil {
				tc.mutate(&authorization)
			}

			params, err := buildLaunchStripeCoupon(
				authorization,
				tc.product,
				tc.key,
				tc.at,
			)

			if !tc.allowed {
				if err == nil || params != nil {
					t.Fatal("invalid coupon authorized")
				}
				return
			}

			if err != nil || params == nil {
				t.Fatalf("valid coupon rejected: %v", err)
			}

			if params.AmountOff == nil ||
				*params.AmountOff != 180 ||
				params.Currency == nil ||
				*params.Currency != "gbp" ||
				params.Duration == nil ||
				*params.Duration != "once" ||
				params.MaxRedemptions == nil ||
				*params.MaxRedemptions != 1 ||
				params.RedeemBy == nil ||
				*params.RedeemBy != expiry.Unix() ||
				params.PercentOff != nil ||
				params.DurationInMonths != nil {
				t.Fatal("incorrect coupon payment parameters")
			}

			if params.AppliesTo == nil ||
				len(params.AppliesTo.Products) != 1 ||
				params.AppliesTo.Products[0] == nil ||
				*params.AppliesTo.Products[0] != tc.product {
				t.Fatal("coupon product restriction missing")
			}

			if params.IdempotencyKey == nil ||
				*params.IdempotencyKey !=
					"jobira-launch-coupon-"+tc.key {
				t.Fatal("incorrect idempotency key")
			}
		})
	}
}
