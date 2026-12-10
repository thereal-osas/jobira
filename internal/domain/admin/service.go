package admin

import (
	"context"
	"errors"

	jobsdomain "github.com/rodrigueghenda/jobira/internal/domain/jobs"
	profilemediadomain "github.com/rodrigueghenda/jobira/internal/domain/profilemedia"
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
	Reactivate(ctx context.Context, userID uint, adminID uint) (*usersdomain.User, error)
}

type JobService interface {
	ListForAdmin(ctx context.Context, filters jobsdomain.AdminJobFilters) (*jobsdomain.AdminJobListResponse, error)
}

type Service struct {
	reputationService   ReputationService
	userService         UserService
	JobService          JobService
	mediaModerationRepo MediaModerationRepository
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

type MediaModerationRepository interface {
	ApplyModerationDecision(
		ctx context.Context,
		mediaID uint,
		expectedStatus profilemediadomain.ModerationStatus,
		decision profilemediadomain.ModerationDecision,
		reviewerID *uint,
	) error

	ListModerationEvents(
		ctx context.Context,
		mediaID uint,
	) ([]profilemediadomain.ModerationEvent, error)
}

func (s *Service) SetMediaModerationRepository(repo MediaModerationRepository) {
	s.mediaModerationRepo = repo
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

func (s *Service) ReactivateUser(ctx context.Context, userID uint, adminID uint) (*usersdomain.User, error) {
	if userID == 0 || adminID == 0 {
		return nil, usersdomain.ErrInvalidInput
	}

	return s.userService.Reactivate(ctx, userID, adminID)
}

func (s *Service) ListJobs(ctx context.Context, filters jobsdomain.AdminJobFilters) (*jobsdomain.AdminJobListResponse, error) {
	return s.JobService.ListForAdmin(
		ctx,
		filters,
	)
}

func (s *Service) ModerateMedia(ctx context.Context, mediaID uint, adminID uint, status profilemediadomain.ModerationStatus, reason string) error {
	if mediaID == 0 || adminID == 0 {
		return profilemediadomain.ErrInvalidInput
	}

	if status != profilemediadomain.ModerationApproved &&
		status != profilemediadomain.ModerationRejected {
		return profilemediadomain.ErrInvalidModerationDecision
	}

	if s.mediaModerationRepo == nil {
		return errors.New("media moderation repository not configured")
	}

	decision := profilemediadomain.ModerationDecision{
		Status:   status,
		Provider: "admin",
		Reason:   reason,
	}

	return s.mediaModerationRepo.ApplyModerationDecision(
		ctx,
		mediaID,
		profilemediadomain.ModerationPending,
		decision,
		&adminID,
	)
}
