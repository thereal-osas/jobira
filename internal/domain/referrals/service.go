package referrals

import (
	"context"
	"strings"
)

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) CreateCode(ctx context.Context, userID uint, req CreateReferralCodeRequest) (*ReferralCode, error) {
	req.Code = strings.ToLower(strings.TrimSpace(req.Code))
	req.RewardType = strings.TrimSpace(req.RewardType)

	if userID == 0 || req.Code == "" {
		return nil, ErrInvalidInput
	}

	rewardType, rewardValue, err := resolveCommercialReferralReward(
		req.RewardType,
		req.RewardValuePence,
		req.MaxUses,
	)
	if err != nil {
		return nil, err
	}

	req.RewardType = rewardType
	req.RewardValuePence = rewardValue

	code := &ReferralCode{
		UserID:           userID,
		Code:             req.Code,
		RewardType:       req.RewardType,
		RewardValuePence: req.RewardValuePence,
		MaxUses:          req.MaxUses,
		IsActive:         true,
	}

	if err := s.repo.CreateCode(ctx, code); err != nil {
		return nil, err
	}

	return code, nil
}

func (s *Service) ListMyCodes(ctx context.Context, userID uint) ([]ReferralCode, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	return s.repo.ListCodesByUserID(ctx, userID)
}

func (s *Service) Redeem(ctx context.Context, userID uint, req RedeemReferralCodeRequest) (*ReferralRedemption, error) {
	req.Code = strings.ToLower(strings.TrimSpace(req.Code))

	if userID == 0 || req.Code == "" {
		return nil, ErrInvalidInput
	}

	repository, ok := s.repo.(atomicReferralRedeemer)
	if !ok {
		return nil, ErrInvalidInput
	}

	return repository.RedeemReferralAtomically(
		ctx, userID, req.Code,
	)
}

func (s *Service) ListMyRedemption(ctx context.Context, userID uint) ([]ReferralRedemption, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	return s.repo.ListRedemptionsByReferrerID(ctx, userID)
}

func isAllowedRewardType(RewardType string) bool {
	if RewardType == "credit" {
		return true
	}

	if RewardType == "free_month" {
		return true
	}

	return false
}
