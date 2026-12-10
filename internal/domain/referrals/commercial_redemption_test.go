package referrals

import (
	"errors"
	"testing"
)

func TestCommercialReferralRedemption(t *testing.T) {
	type input struct {
		userID          uint
		code            *ReferralCode
		referredActive  bool
		referrerActive  bool
		alreadyRedeemed bool
	}

	cases := []struct {
		name     string
		mutate   func(*input)
		expected error
	}{
		{"valid_referral", nil, nil},

		{"missing_user", func(i *input) {
			i.userID = 0
		}, ErrInvalidInput},

		{"missing_code", func(i *input) {
			i.code = nil
		}, ErrReferralNotFound},

		{"missing_code_id", func(i *input) {
			i.code.ID = 0
		}, ErrInvalidInput},

		{"missing_referrer", func(i *input) {
			i.code.UserID = 0
		}, ErrInvalidInput},

		{"inactive_code", func(i *input) {
			i.code.IsActive = false
		}, ErrReferralInactive},

		{"inactive_referred_user", func(i *input) {
			i.referredActive = false
		}, ErrReferralInactive},

		{"inactive_referrer", func(i *input) {
			i.referrerActive = false
		}, ErrReferralInactive},

		{"both_accounts_inactive", func(i *input) {
			i.referredActive = false
			i.referrerActive = false
		}, ErrReferralInactive},

		{"self_referral", func(i *input) {
			i.code.UserID = i.userID
		}, ErrCannotReferSelf},

		{"already_redeemed", func(i *input) {
			i.alreadyRedeemed = true
		}, ErrAlreadyRedeemed},

		{"unlimited_code", func(i *input) {
			i.code.MaxUses = 0
			i.code.TimesUsed = 10000
		}, nil},

		{"first_use", func(i *input) {
			i.code.TimesUsed = 0
		}, nil},

		{"last_available_use", func(i *input) {
			i.code.MaxUses = 5
			i.code.TimesUsed = 4
		}, nil},

		{"exact_usage_limit", func(i *input) {
			i.code.MaxUses = 5
			i.code.TimesUsed = 5
		}, ErrReferralLimitReached},

		{"exceeded_usage_limit", func(i *input) {
			i.code.MaxUses = 5
			i.code.TimesUsed = 6
		}, ErrReferralLimitReached},

		{"negative_max_uses", func(i *input) {
			i.code.MaxUses = -1
		}, ErrInvalidInput},

		{"negative_usage_count", func(i *input) {
			i.code.TimesUsed = -1
		}, ErrInvalidInput},

		{"single_use_available", func(i *input) {
			i.code.MaxUses = 1
			i.code.TimesUsed = 0
		}, nil},

		{"single_use_exhausted", func(i *input) {
			i.code.MaxUses = 1
			i.code.TimesUsed = 1
		}, ErrReferralLimitReached},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			i := input{
				userID: 2,
				code: &ReferralCode{
					ID:        1,
					UserID:    1,
					IsActive:  true,
					MaxUses:   10,
					TimesUsed: 2,
				},
				referredActive: true,
				referrerActive: true,
			}

			if tc.mutate != nil {
				tc.mutate(&i)
			}

			err := validateCommercialRedemption(
				i.userID,
				i.code,
				i.referredActive,
				i.referrerActive,
				i.alreadyRedeemed,
			)

			if !errors.Is(err, tc.expected) {
				t.Fatalf(
					"expected %v, got %v",
					tc.expected, err,
				)
			}
		})
	}
}
