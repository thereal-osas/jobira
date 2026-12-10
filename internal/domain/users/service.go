package users

import (
	"context"
	"strings"
)

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{
		repo: repo,
	}
}

func (s *Service) GetCurrentUser(ctx context.Context, userID uint) (*User, error) {
	return s.repo.GetByID(ctx, userID)
}

func (s *Service) Suspend(ctx context.Context, userID uint, adminID uint, reason string) (*User, error) {
	if userID == 0 || adminID == 0 {
		return nil, ErrInvalidInput
	}

	if userID == adminID {
		return nil, ErrCannotSuspendSelf
	}

	reason = strings.TrimSpace(reason)
	if reason == "" {
		return nil, ErrSuspensionReasonRequired
	}

	user, err := s.repo.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	if user.AccountStatus == "suspended" {
		return nil, ErrUserAlreadySuspended
	}

	if err := s.repo.Suspend(
		ctx,
		userID,
		adminID,
		reason,
	); err != nil {
		return nil, err
	}

	return s.repo.GetByID(ctx, userID)
}

func (s *Service) Reactivate(ctx context.Context, userID uint, adminID uint) (*User, error) {
	if userID == 0 || adminID == 0 {
		return nil, ErrInvalidInput
	}

	user, err := s.repo.GetByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	if user.AccountStatus == "active" {
		return nil, ErrUserAlreadyActive
	}

	if err := s.repo.Reactivate(ctx, userID, adminID); err != nil {
		return nil, err
	}

	return s.repo.GetByID(ctx, userID)
}

func (s *Service) IsActive(ctx context.Context, userID uint) (bool, error) {
	if userID == 0 {
		return false, ErrInvalidInput
	}

	user, err := s.repo.GetByID(ctx, userID)
	if err != nil {
		return false, err
	}

	return user.AccountStatus == "active", nil
}

func (s *Service) ListForAdmin(ctx context.Context, filters AdminUserFilters) (*AdminUserListResponse, error) {
	filters.Search = strings.TrimSpace(filters.Search)
	filters.Role = strings.ToLower(strings.TrimSpace(filters.Role))
	filters.AccountStatus = strings.ToLower(strings.TrimSpace(filters.AccountStatus))

	if filters.Limit <= 0 {
		filters.Limit = 20
	}

	if filters.Limit > 100 {
		filters.Limit = 100
	}

	if filters.Offset < 0 {
		return nil, ErrInvalidInput
	}

	if filters.AccountStatus != "" &&
		filters.AccountStatus != "active" &&
		filters.AccountStatus != "suspended" {
		return nil, ErrInvalidInput
	}

	users, total, err := s.repo.ListForAdmin(
		ctx,
		filters,
	)
	if err != nil {
		return nil, err
	}

	return &AdminUserListResponse{
		Users:  users,
		Total:  total,
		Limit:  filters.Limit,
		Offset: filters.Offset,
	}, nil
}
