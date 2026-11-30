package admin

import (
	"context"
	"errors"
	jobsdomain "github.com/rodrigueghenda/jobira/internal/domain/jobs"
	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
	usersdomain "github.com/rodrigueghenda/jobira/internal/domain/users"
	"testing"
)

type mockReputationService struct {
	listLeaderboardFn func(
		ctx context.Context,
		filters reputationdomain.LeaderboardFilters,
	) (*reputationdomain.LeaderboardResponse, error)
}

func (m *mockReputationService) ListLeaderboard(
	ctx context.Context,
	filters reputationdomain.LeaderboardFilters,
) (*reputationdomain.LeaderboardResponse, error) {
	if m.listLeaderboardFn != nil {
		return m.listLeaderboardFn(
			ctx,
			filters,
		)
	}

	return &reputationdomain.LeaderboardResponse{
		Items: []reputationdomain.LeaderboardEntry{},
	}, nil
}

type mockUserService struct {
	listForAdminFn func(
		ctx context.Context,
		filters usersdomain.AdminUserFilters,
	) (*usersdomain.AdminUserListResponse, error)

	suspendFn func(
		ctx context.Context,
		userID uint,
		adminID uint,
		reason string,
	) (*usersdomain.User, error)

	reactivateFn func(
		ctx context.Context,
		userID uint, adminID uint,
	) (*usersdomain.User, error)
}

func (m *mockUserService) ListForAdmin(
	ctx context.Context,
	filters usersdomain.AdminUserFilters,
) (*usersdomain.AdminUserListResponse, error) {
	if m.listForAdminFn != nil {
		return m.listForAdminFn(
			ctx,
			filters,
		)
	}

	return &usersdomain.AdminUserListResponse{
		Users:  []usersdomain.User{},
		Total:  0,
		Limit:  filters.Limit,
		Offset: filters.Offset,
	}, nil
}

func (m *mockUserService) Suspend(
	ctx context.Context,
	userID uint,
	adminID uint,
	reason string,
) (*usersdomain.User, error) {
	if m.suspendFn != nil {
		return m.suspendFn(
			ctx,
			userID,
			adminID,
			reason,
		)
	}

	return &usersdomain.User{
		ID:            userID,
		AccountStatus: "suspended",
	}, nil
}

func (m *mockUserService) Reactivate(
	ctx context.Context,
	userID uint, adminID uint,
) (*usersdomain.User, error) {
	if m.reactivateFn != nil {
		return m.reactivateFn(
			ctx,
			userID, adminID,
		)
	}

	return &usersdomain.User{
		ID:            userID,
		AccountStatus: "active",
	}, nil
}

type mockJobService struct {
	listForAdminFn func(
		ctx context.Context,
		filters jobsdomain.AdminJobFilters,
	) (*jobsdomain.AdminJobListResponse, error)
}

func (m *mockJobService) ListForAdmin(
	ctx context.Context,
	filters jobsdomain.AdminJobFilters,
) (*jobsdomain.AdminJobListResponse, error) {
	if m.listForAdminFn != nil {
		return m.listForAdminFn(
			ctx,
			filters,
		)
	}

	return &jobsdomain.AdminJobListResponse{
		Jobs:   []jobsdomain.Job{},
		Total:  0,
		Limit:  filters.Limit,
		Offset: filters.Offset,
	}, nil
}

func TestNewService(t *testing.T) {
	reputationService := &mockReputationService{}
	userService := &mockUserService{}

	service := NewService(
		reputationService,
		userService,
		&mockJobService{},
	)

	if service == nil {
		t.Fatal("expected service")
	}
}

func TestService_DashboardMessage(t *testing.T) {
	reputationService := &mockReputationService{}
	userService := &mockUserService{}

	service := NewService(
		reputationService,
		userService,
		&mockJobService{},
	)

	message := service.DashboardMessage()

	expected := "Admin dashboard ready"

	if message != expected {
		t.Fatalf(
			"expected %q, got %q",
			expected,
			message,
		)
	}
}

func TestService_ReputationLeaderboard_Success(
	t *testing.T,
) {
	reputationService := &mockReputationService{
		listLeaderboardFn: func(
			ctx context.Context,
			filters reputationdomain.LeaderboardFilters,
		) (*reputationdomain.LeaderboardResponse, error) {
			if filters.Search != "rodrigue" {
				t.Fatalf(
					"expected search %q, got %q",
					"rodrigue",
					filters.Search,
				)
			}

			if filters.Location != "London" {
				t.Fatalf(
					"expected location %q, got %q",
					"London",
					filters.Location,
				)
			}

			return &reputationdomain.LeaderboardResponse{
				Items: []reputationdomain.LeaderboardEntry{
					{
						Rank:          1,
						CleanerID:     10,
						FullName:      "Rodrigue Cleaner",
						Location:      "London",
						CompletedJobs: 25,
					},
				},
				Total:  1,
				Limit:  50,
				Offset: 0,
			}, nil
		},
	}

	service := NewService(
		reputationService,
		&mockUserService{},
		&mockJobService{},
	)

	result, err := service.ReputationLeaderboard(
		context.Background(),
		reputationdomain.LeaderboardFilters{
			Search:   "rodrigue",
			Location: "London",
		},
	)
	if err != nil {
		t.Fatalf(
			"expected no error, got %v",
			err,
		)
	}

	if result == nil {
		t.Fatal(
			"expected leaderboard response, got nil",
		)
	}

	if result.Total != 1 {
		t.Fatalf(
			"expected total 1, got %d",
			result.Total,
		)
	}

	if len(result.Items) != 1 {
		t.Fatalf(
			"expected 1 item, got %d",
			len(result.Items),
		)
	}

	if result.Items[0].CleanerID != 10 {
		t.Fatalf(
			"expected cleaner ID 10, got %d",
			result.Items[0].CleanerID,
		)
	}

	if result.Items[0].Rank != 1 {
		t.Fatalf(
			"expected rank 1, got %d",
			result.Items[0].Rank,
		)
	}
}

func TestService_ReputationLeaderboard_Error(
	t *testing.T,
) {
	expectedErr := errors.New(
		"leaderboard failed",
	)

	reputationService := &mockReputationService{
		listLeaderboardFn: func(
			ctx context.Context,
			filters reputationdomain.LeaderboardFilters,
		) (*reputationdomain.LeaderboardResponse, error) {
			return nil, expectedErr
		},
	}

	service := NewService(
		reputationService,
		&mockUserService{},
		&mockJobService{},
	)

	result, err := service.ReputationLeaderboard(
		context.Background(),
		reputationdomain.LeaderboardFilters{},
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected leaderboard error, got %v",
			err,
		)
	}

	if result != nil {
		t.Fatalf(
			"expected nil result, got %+v",
			result,
		)
	}
}

func TestService_SuspendUser_Success(t *testing.T) {
	userService := &mockUserService{
		suspendFn: func(
			ctx context.Context,
			userID uint,
			adminID uint,
			reason string,
		) (*usersdomain.User, error) {
			if userID != 16 {
				t.Fatalf(
					"expected user ID 16, got %d",
					userID,
				)
			}

			if adminID != 14 {
				t.Fatalf(
					"expected admin ID 14, got %d",
					adminID,
				)
			}

			if reason != "Repeated no-shows" {
				t.Fatalf(
					"unexpected reason: %s",
					reason,
				)
			}

			return &usersdomain.User{
				ID:               16,
				AccountStatus:    "suspended",
				SuspensionReason: reason,
			}, nil
		},
	}

	service := NewService(
		&mockReputationService{},
		userService,
		&mockJobService{},
	)

	result, err := service.SuspendUser(
		context.Background(),
		16,
		14,
		"Repeated no-shows",
	)
	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if result.ID != 16 {
		t.Fatalf(
			"expected user ID 16, got %d",
			result.ID,
		)
	}

	if result.AccountStatus != "suspended" {
		t.Fatalf(
			"expected suspended, got %s",
			result.AccountStatus,
		)
	}
}

func TestService_SuspendUser_Error(t *testing.T) {
	expectedErr := usersdomain.ErrUserAlreadySuspended

	userService := &mockUserService{
		suspendFn: func(
			ctx context.Context,
			userID uint,
			adminID uint,
			reason string,
		) (*usersdomain.User, error) {
			return nil, expectedErr
		},
	}

	service := NewService(
		&mockReputationService{},
		userService,
		&mockJobService{},
	)

	result, err := service.SuspendUser(
		context.Background(),
		16,
		14,
		"Repeated no-shows",
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected ErrUserAlreadySuspended, got %v",
			err,
		)
	}

	if result != nil {
		t.Fatalf(
			"expected nil result, got %+v",
			result,
		)
	}
}

func TestService_ReactivateUser_Success(t *testing.T) {
	userService := &mockUserService{
		reactivateFn: func(
			ctx context.Context,
			userID uint, adminID uint,
		) (*usersdomain.User, error) {
			if userID != 16 {
				t.Fatalf(
					"expected user ID 16, got %d",
					userID,
				)
			}

			return &usersdomain.User{
				ID:            16,
				AccountStatus: "active",
			}, nil
		},
	}

	service := NewService(
		&mockReputationService{},
		userService,
		&mockJobService{},
	)

	result, err := service.ReactivateUser(
		context.Background(),
		16, uint(99),
	)
	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if result.ID != 16 {
		t.Fatalf(
			"expected user ID 16, got %d",
			result.ID,
		)
	}

	if result.AccountStatus != "active" {
		t.Fatalf(
			"expected active, got %s",
			result.AccountStatus,
		)
	}
}

func TestService_ReactivateUser_Error(t *testing.T) {
	expectedErr := usersdomain.ErrUserAlreadyActive

	userService := &mockUserService{
		reactivateFn: func(
			ctx context.Context,
			userID uint, adminID uint,
		) (*usersdomain.User, error) {
			return nil, expectedErr
		},
	}

	service := NewService(
		&mockReputationService{},
		userService,
		&mockJobService{},
	)

	result, err := service.ReactivateUser(
		context.Background(),
		16, uint(99),
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected ErrUserAlreadyActive, got %v",
			err,
		)
	}

	if result != nil {
		t.Fatalf(
			"expected nil result, got %+v",
			result,
		)
	}
}

func TestService_ListUsers_Success(t *testing.T) {
	userService := &mockUserService{
		listForAdminFn: func(
			ctx context.Context,
			filters usersdomain.AdminUserFilters,
		) (*usersdomain.AdminUserListResponse, error) {
			if filters.Search != "Rodrigue" {
				t.Fatalf("expected search Rodrigue, got %q", filters.Search)
			}

			if filters.Role != "cleaner" {
				t.Fatalf("expected role cleaner, got %q", filters.Role)
			}

			if filters.AccountStatus != "active" {
				t.Fatalf(
					"expected account status active, got %q",
					filters.AccountStatus,
				)
			}

			if filters.Limit != 25 {
				t.Fatalf("expected limit 25, got %d", filters.Limit)
			}

			if filters.Offset != 10 {
				t.Fatalf("expected offset 10, got %d", filters.Offset)
			}

			return &usersdomain.AdminUserListResponse{
				Users: []usersdomain.User{
					{
						ID:            16,
						FullName:      "Rodrigue Cleaner",
						Role:          "cleaner",
						AccountStatus: "active",
					},
				},
				Total:  1,
				Limit:  25,
				Offset: 10,
			}, nil
		},
	}

	service := NewService(
		&mockReputationService{},
		userService,
		&mockJobService{},
	)

	result, err := service.ListUsers(
		context.Background(),
		usersdomain.AdminUserFilters{
			Search:        "Rodrigue",
			Role:          "cleaner",
			AccountStatus: "active",
			Limit:         25,
			Offset:        10,
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result == nil {
		t.Fatal("expected response")
	}

	if result.Total != 1 {
		t.Fatalf("expected total 1, got %d", result.Total)
	}

	if len(result.Users) != 1 {
		t.Fatalf("expected 1 user, got %d", len(result.Users))
	}

	if result.Users[0].ID != 16 {
		t.Fatalf("expected user ID 16, got %d", result.Users[0].ID)
	}
}

func TestService_ListUsers_Error(t *testing.T) {
	expectedErr := errors.New("user list failed")

	userService := &mockUserService{
		listForAdminFn: func(
			ctx context.Context,
			filters usersdomain.AdminUserFilters,
		) (*usersdomain.AdminUserListResponse, error) {
			return nil, expectedErr
		},
	}

	service := NewService(
		&mockReputationService{},
		userService,
		&mockJobService{},
	)

	result, err := service.ListUsers(
		context.Background(),
		usersdomain.AdminUserFilters{},
	)

	if result != nil {
		t.Fatalf("expected nil result, got %+v", result)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected user list error, got %v", err)
	}
}

func TestService_ListJobs_Success(t *testing.T) {
	jobService := &mockJobService{
		listForAdminFn: func(
			ctx context.Context,
			filters jobsdomain.AdminJobFilters,
		) (*jobsdomain.AdminJobListResponse, error) {
			if filters.Search != "Cleaner" {
				t.Fatalf("expected search Cleaner, got %q", filters.Search)
			}

			if filters.Status != "paused" {
				t.Fatalf("expected status paused, got %q", filters.Status)
			}

			if filters.JobType != "domestic" {
				t.Fatalf("expected job type domestic, got %q", filters.JobType)
			}

			if filters.ListingType != "shift" {
				t.Fatalf(
					"expected listing type shift, got %q",
					filters.ListingType,
				)
			}

			if filters.ClientID != 5 {
				t.Fatalf("expected client ID 5, got %d", filters.ClientID)
			}

			if filters.Limit != 25 {
				t.Fatalf("expected limit 25, got %d", filters.Limit)
			}

			if filters.Offset != 10 {
				t.Fatalf("expected offset 10, got %d", filters.Offset)
			}

			return &jobsdomain.AdminJobListResponse{
				Jobs: []jobsdomain.Job{
					{
						ID:          12,
						ClientID:    5,
						Title:       "Cleaner needed",
						JobType:     "domestic",
						ListingType: "shift",
						Status:      "paused",
					},
				},
				Total:  1,
				Limit:  25,
				Offset: 10,
			}, nil
		},
	}

	service := NewService(
		&mockReputationService{},
		&mockUserService{},
		jobService,
	)

	result, err := service.ListJobs(
		context.Background(),
		jobsdomain.AdminJobFilters{
			Search:      "Cleaner",
			Status:      "paused",
			JobType:     "domestic",
			ListingType: "shift",
			ClientID:    5,
			Limit:       25,
			Offset:      10,
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result == nil {
		t.Fatal("expected response")
	}

	if result.Total != 1 {
		t.Fatalf("expected total 1, got %d", result.Total)
	}

	if len(result.Jobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(result.Jobs))
	}

	if result.Jobs[0].ID != 12 {
		t.Fatalf("expected job ID 12, got %d", result.Jobs[0].ID)
	}
}

func TestService_ListJobs_Error(t *testing.T) {
	expectedErr := errors.New("job list failed")

	jobService := &mockJobService{
		listForAdminFn: func(
			ctx context.Context,
			filters jobsdomain.AdminJobFilters,
		) (*jobsdomain.AdminJobListResponse, error) {
			return nil, expectedErr
		},
	}

	service := NewService(
		&mockReputationService{},
		&mockUserService{},
		jobService,
	)

	result, err := service.ListJobs(
		context.Background(),
		jobsdomain.AdminJobFilters{},
	)

	if result != nil {
		t.Fatalf("expected nil result, got %+v", result)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected job list error, got %v", err)
	}
}
