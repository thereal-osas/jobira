package billing

import (
	"encoding/json"
	"testing"
)

func TestLaunchDiscountPretaxCredits(t *testing.T) {
	cases := []struct {
		name    string
		credits string
		valid   bool
	}{
		{
			"01_absent_credits",
			`null`,
			true,
		},
		{
			"02_empty_credits",
			`[]`,
			true,
		},
		{
			"03_actual_stripe_discount",
			`[{"type":"discount","amount":180,"discount":"di_expected"}]`,
			true,
		},
		{
			"04_expanded_discount_reference",
			`[{"type":"discount","amount":180,"discount":{"id":"di_expected"}}]`,
			true,
		},
		{
			"05_wrong_discount_identity",
			`[{"type":"discount","amount":180,"discount":"di_other"}]`,
			false,
		},
		{
			"06_wrong_discount_amount",
			`[{"type":"discount","amount":181,"discount":"di_expected"}]`,
			false,
		},
		{
			"07_credit_balance_transaction",
			`[{"type":"credit_balance_transaction","amount":180,"credit_balance_transaction":"cbtxn_other"}]`,
			false,
		},
		{
			"08_multiple_discount_entries",
			`[{"type":"discount","amount":180,"discount":"di_expected"},{"type":"discount","amount":180,"discount":"di_expected"}]`,
			false,
		},
		{
			"09_null_credit_entry",
			`[null]`,
			false,
		},
		{
			"10_discount_with_unrelated_credit",
			`[{"type":"discount","amount":180,"discount":"di_expected","credit_balance_transaction":"cbtxn_other"}]`,
			false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := verifyLaunchDiscountPretaxCredits(
				json.RawMessage(tc.credits),
				"di_expected",
				180,
			)

			if (err == nil) != tc.valid {
				t.Fatalf(
					"valid=%v error=%v",
					tc.valid,
					err,
				)
			}
		})
	}
}
