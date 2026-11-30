package users

import "context"

type Repository interface {
	GetByID(ctx context.Context, id uint) (*User, error)
	ListForAdmin(ctx context.Context, filters AdminUserFilters) ([]User, int, error)
	Suspend(ctx context.Context, userID uint, adminID uint, reason string) error
	Reactivate(ctx context.Context, userID uint, adminID uint) error
}
