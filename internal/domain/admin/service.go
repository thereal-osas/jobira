package admin

import (
	"context"

	jobsdomain "github.com/rodrigueghenda/jobira/internal/domain/jobs"
	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
	usersdomain "github.com/rodrigueghenda/jobira/internal/domain/users"
)

type ReputationService interface {
	ListLeaderboard(
		ctx context.Context,
		filters reputationdomain.LeaderboardFilters,
	) (*reputationdomain.LeaderboardResponse, error)
}

type UserService interface {
	ListForAdmin(ctx context.Context, filters usersdomain.AdminUserFilters) (*usersdomain.AdminUserListResponse, error)
	Suspend(ctx context.Context, userID uint, adminID uint, reason string) (*usersdomain.User, error)
	Reactivate(ctx context.Context, userID uint) (*usersdomain.User, error)
}

type JobService interface {
	ListForAdmin(ctx context.Context, filters jobsdomain.AdminJobFilters) (*jobsdomain.AdminJobListResponse, error)
}

type Service struct {
	reputationService ReputationService
	userService       UserService
	JobService        JobService
}

func NewService(
	reputationService ReputationService,
	usersServie UserService,
	jobService JobService,
) *Service {
	return &Service{
		reputationService: reputationService,
		userService:       usersServie,
		JobService:        jobService,
	}
}

func (s *Service) DashboardMessage() string {
	return "Admin dashboard ready"
}

func (s *Service) ReputationLeaderboard(
	ctx context.Context,
	filters reputationdomain.LeaderboardFilters,
) (*reputationdomain.LeaderboardResponse, error) {
	return s.reputationService.ListLeaderboard(
		ctx,
		filters,
	)
}

func (s *Service) ListUsers(ctx context.Context, filters usersdomain.AdminUserFilters) (*usersdomain.AdminUserListResponse, error) {
	return s.userService.ListForAdmin(
		ctx,
		filters,
	)
}

func (s *Service) SuspendUser(ctx context.Context, userID uint, adminID uint, reason string) (*usersdomain.User, error) {
	return s.userService.Suspend(
		ctx,
		userID,
		adminID,
		reason,
	)
}

func (s *Service) ReactivateUser(ctx context.Context, userID uint) (*usersdomain.User, error) {
	return s.userService.Reactivate(
		ctx,
		userID,
	)
}

func (s *Service) ListJobs(ctx context.Context, filters jobsdomain.AdminJobFilters) (*jobsdomain.AdminJobListResponse, error) {
	return s.JobService.ListForAdmin(
		ctx,
		filters,
	)
}
