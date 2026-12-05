package referrals

import (
	"context"
	"errors"
	"testing"
)

func TestCommercialReferralRewardPolicy(t *testing.T) {
	cases := []struct {
		name        string
		rewardType  string
		rewardValue int
		maxUses     int
		expected    error
	}{
		{"default_reward", "", 0, 0, nil},
		{"legacy_zero_credit", "credit", 0, 0, nil},
		{"limited_code", "", 0, 10, nil},
		{"single_use_code", "", 0, 1, nil},
		{"unlimited_code", "", 0, 0, nil},
		{"trimmed_reward_type", " credit ", 0, 0, nil},
		{"blank_reward_type", "   ", 0, 0, nil},

		{"positive_credit", "credit", 100, 0,
			ErrInvalidInput},

		{"large_credit", "credit", 1000000, 0,
			ErrInvalidInput},

		{"negative_credit", "credit", -100, 0,
			ErrInvalidInput},

		{"implicit_credit", "", 500, 0,
			ErrInvalidInput},

		{"free_month", "free_month", 0, 0,
			ErrInvalidRewardType},

		{"free_month_with_value", "free_month", 100, 0,
			ErrInvalidInput},

		{"custom_discount", "discount", 0, 0,
			ErrInvalidRewardType},

		{"custom_percentage", "percentage", 0, 0,
			ErrInvalidRewardType},

		{"custom_cash", "cash", 0, 0,
			ErrInvalidRewardType},

		{"custom_premium", "premium", 0, 0,
			ErrInvalidRewardType},

		{"unknown_reward", "other", 0, 0,
			ErrInvalidRewardType},

		{"negative_usage_limit", "", 0, -1,
			ErrInvalidInput},

		{"uppercase_reward_type", "CREDIT", 0, 0,
			ErrInvalidRewardType},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rewardType, value, err :=
				resolveCommercialReferralReward(
					tc.rewardType,
					tc.rewardValue,
					tc.maxUses,
				)

			if !errors.Is(err, tc.expected) {
				t.Fatalf(
					"expected %v, got %v",
					tc.expected, err,
				)
			}

			if tc.expected == nil {
				if rewardType != commercialReferralRewardType ||
					value != 0 {
					t.Fatal("unexpected reward configuration")
				}
			} else if rewardType != "" || value != 0 {
				t.Fatal("rejected reward returned benefits")
			}
		})
	}
}

type commercialRewardTestRepository struct {
	Repository
	calls int
	saved *ReferralCode
}

func (r *commercialRewardTestRepository) CreateCode(
	ctx context.Context,
	code *ReferralCode,
) error {
	r.calls++

	copy := *code
	r.saved = &copy

	code.ID = 100

	return nil
}

func TestCommercialReferralRewardService(t *testing.T) {
	cases := []struct {
		name     string
		userID   uint
		request  CreateReferralCodeRequest
		expected error
	}{
		{
			"valid_server_reward",
			1,
			CreateReferralCodeRequest{
				Code:    " MYCODE ",
				MaxUses: 10,
			},
			nil,
		},
		{
			"valid_legacy_zero_reward",
			1,
			CreateReferralCodeRequest{
				Code:       "mycode",
				RewardType: "credit",
			},
			nil,
		},
		{
			"reject_monetary_reward",
			1,
			CreateReferralCodeRequest{
				Code:             "mycode",
				RewardType:       "credit",
				RewardValuePence: 99999,
			},
			ErrInvalidInput,
		},
		{
			"reject_free_month",
			1,
			CreateReferralCodeRequest{
				Code:       "mycode",
				RewardType: "free_month",
			},
			ErrInvalidRewardType,
		},
		{
			"reject_missing_user",
			0,
			CreateReferralCodeRequest{
				Code: "mycode",
			},
			ErrInvalidInput,
		},
		{
			"reject_missing_code",
			1,
			CreateReferralCodeRequest{
				Code: " ",
			},
			ErrInvalidInput,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &commercialRewardTestRepository{}
			service := NewService(repo)

			result, err := service.CreateCode(
				context.Background(),
				tc.userID,
				tc.request,
			)

			if !errors.Is(err, tc.expected) {
				t.Fatalf(
					"expected %v, got %v",
					tc.expected, err,
				)
			}

			if tc.expected != nil {
				if repo.calls != 0 || result != nil {
					t.Fatal("invalid reward reached repository")
				}

				return
			}

			if repo.calls != 1 ||
				repo.saved == nil ||
				result == nil {
				t.Fatal("valid code was not persisted")
			}

			if repo.saved.RewardValuePence != 0 ||
				repo.saved.RewardType != commercialReferralRewardType ||
				repo.saved.UserID != tc.userID ||
				repo.saved.Code != "mycode" ||
				repo.saved.MaxUses != tc.request.MaxUses ||
				!repo.saved.IsActive {
				t.Fatal("incorrect persisted reward policy")
			}
		})
	}
}
