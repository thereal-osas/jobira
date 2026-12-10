package users

import (
	"context"
	"errors"
	"testing"
)

type mockRepository struct {
	user *User
	err  error

	getByIDFunc      func(ctx context.Context, id uint) (*User, error)
	listForAdminFunc func(ctx context.Context, filters AdminUserFilters) ([]User, int, error)
	suspendFunc      func(ctx context.Context, userID uint, adminID uint, reason string) error
	reactivateFunc   func(ctx context.Context, userID uint, adminID uint) error
}

func (m *mockRepository) GetByID(
	ctx context.Context,
	id uint,
) (*User, error) {
	if m.getByIDFunc != nil {
		return m.getByIDFunc(ctx, id)
	}

	return m.user, m.err
}

func (m *mockRepository) ListForAdmin(
	ctx context.Context,
	filters AdminUserFilters,
) ([]User, int, error) {
	if m.listForAdminFunc != nil {
		return m.listForAdminFunc(
			ctx,
			filters,
		)
	}

	return []User{}, 0, m.err
}

func (m *mockRepository) Suspend(
	ctx context.Context,
	userID uint,
	adminID uint,
	reason string,
) error {
	if m.suspendFunc != nil {
		return m.suspendFunc(
			ctx,
			userID,
			adminID,
			reason,
		)
	}

	return m.err
}

func (m *mockRepository) Reactivate(
	ctx context.Context,
	userID uint, adminID uint,
) error {
	if m.reactivateFunc != nil {
		return m.reactivateFunc(ctx, userID, adminID)
	}

	return m.err
}

func TestService_GetCurrentUser_Success(t *testing.T) {
	expected := &User{
		ID:            1,
		FullName:      "John Cleaner",
		Email:         "john@test.com",
		Role:          "cleaner",
		AccountStatus: "active",
	}

	service := NewService(
		&mockRepository{
			user: expected,
		},
	)

	result, err := service.GetCurrentUser(
		context.Background(),
		1,
	)
	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if result.ID != expected.ID {
		t.Fatalf(
			"expected user id %d got %d",
			expected.ID,
			result.ID,
		)
	}
}

func TestService_GetCurrentUser_Error(t *testing.T) {
	service := NewService(
		&mockRepository{
			err: errors.New("database error"),
		},
	)

	_, err := service.GetCurrentUser(
		context.Background(),
		1,
	)
	if err == nil {
		t.Fatal(
			"expected error got nil",
		)
	}
}

func TestService_Suspend_Success(t *testing.T) {
	callCount := 0

	repo := &mockRepository{
		getByIDFunc: func(
			ctx context.Context,
			id uint,
		) (*User, error) {
			callCount++

			if callCount == 1 {
				return &User{
					ID:            id,
					AccountStatus: "active",
				}, nil
			}

			return &User{
				ID:               id,
				AccountStatus:    "suspended",
				SuspensionReason: "Repeated no-shows",
			}, nil
		},
		suspendFunc: func(
			ctx context.Context,
			userID uint,
			adminID uint,
			reason string,
		) error {
			if userID != 10 {
				t.Fatalf(
					"expected user id 10 got %d",
					userID,
				)
			}

			if adminID != 1 {
				t.Fatalf(
					"expected admin id 1 got %d",
					adminID,
				)
			}

			if reason != "Repeated no-shows" {
				t.Fatalf(
					"unexpected reason: %s",
					reason,
				)
			}

			return nil
		},
	}

	service := NewService(repo)

	result, err := service.Suspend(
		context.Background(),
		10,
		1,
		"  Repeated no-shows  ",
	)
	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if result.AccountStatus != "suspended" {
		t.Fatalf(
			"expected suspended got %s",
			result.AccountStatus,
		)
	}

	if result.SuspensionReason != "Repeated no-shows" {
		t.Fatalf(
			"unexpected suspension reason: %s",
			result.SuspensionReason,
		)
	}

	if callCount != 2 {
		t.Fatalf(
			"expected GetByID twice got %d",
			callCount,
		)
	}
}

func TestService_Suspend_InvalidUserID(t *testing.T) {
	service := NewService(&mockRepository{})

	_, err := service.Suspend(
		context.Background(),
		0,
		1,
		"Repeated no-shows",
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf(
			"expected ErrInvalidInput got %v",
			err,
		)
	}
}

func TestService_Suspend_InvalidAdminID(t *testing.T) {
	service := NewService(&mockRepository{})

	_, err := service.Suspend(
		context.Background(),
		10,
		0,
		"Repeated no-shows",
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf(
			"expected ErrInvalidInput got %v",
			err,
		)
	}
}

func TestService_Suspend_CannotSuspendSelf(t *testing.T) {
	service := NewService(&mockRepository{})

	_, err := service.Suspend(
		context.Background(),
		10,
		10,
		"Testing",
	)

	if !errors.Is(err, ErrCannotSuspendSelf) {
		t.Fatalf(
			"expected ErrCannotSuspendSelf got %v",
			err,
		)
	}
}

func TestService_Suspend_ReasonRequired(t *testing.T) {
	service := NewService(&mockRepository{})

	_, err := service.Suspend(
		context.Background(),
		10,
		1,
		"   ",
	)

	if !errors.Is(err, ErrSuspensionReasonRequired) {
		t.Fatalf(
			"expected ErrSuspensionReasonRequired got %v",
			err,
		)
	}
}

func TestService_Suspend_UserNotFound(t *testing.T) {
	service := NewService(
		&mockRepository{
			getByIDFunc: func(
				ctx context.Context,
				id uint,
			) (*User, error) {
				return nil, ErrUserNotFound
			},
		},
	)

	_, err := service.Suspend(
		context.Background(),
		10,
		1,
		"Repeated no-shows",
	)

	if !errors.Is(err, ErrUserNotFound) {
		t.Fatalf(
			"expected ErrUserNotFound got %v",
			err,
		)
	}
}

func TestService_Suspend_AlreadySuspended(t *testing.T) {
	service := NewService(
		&mockRepository{
			user: &User{
				ID:            10,
				AccountStatus: "suspended",
			},
		},
	)

	_, err := service.Suspend(
		context.Background(),
		10,
		1,
		"Repeated no-shows",
	)

	if !errors.Is(err, ErrUserAlreadySuspended) {
		t.Fatalf(
			"expected ErrUserAlreadySuspended got %v",
			err,
		)
	}
}

func TestService_Suspend_RepositoryError(t *testing.T) {
	expectedErr := errors.New("database failed")

	service := NewService(
		&mockRepository{
			user: &User{
				ID:            10,
				AccountStatus: "active",
			},
			suspendFunc: func(
				ctx context.Context,
				userID uint,
				adminID uint,
				reason string,
			) error {
				return expectedErr
			},
		},
	)

	_, err := service.Suspend(
		context.Background(),
		10,
		1,
		"Repeated no-shows",
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected repository error got %v",
			err,
		)
	}
}

func TestService_Suspend_RefreshError(t *testing.T) {
	expectedErr := errors.New("refresh failed")
	callCount := 0

	service := NewService(
		&mockRepository{
			getByIDFunc: func(
				ctx context.Context,
				id uint,
			) (*User, error) {
				callCount++

				if callCount == 1 {
					return &User{
						ID:            id,
						AccountStatus: "active",
					}, nil
				}

				return nil, expectedErr
			},
			suspendFunc: func(
				ctx context.Context,
				userID uint,
				adminID uint,
				reason string,
			) error {
				return nil
			},
		},
	)

	_, err := service.Suspend(
		context.Background(),
		10,
		1,
		"Repeated no-shows",
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected refresh error got %v",
			err,
		)
	}
}

func TestService_Reactivate_Success(t *testing.T) {
	callCount := 0

	repo := &mockRepository{
		getByIDFunc: func(
			ctx context.Context,
			id uint,
		) (*User, error) {
			callCount++

			if callCount == 1 {
				return &User{
					ID:            id,
					AccountStatus: "suspended",
				}, nil
			}

			return &User{
				ID:            id,
				AccountStatus: "active",
			}, nil
		},
		reactivateFunc: func(
			ctx context.Context,
			userID uint, adminID uint,
		) error {
			if userID != 10 {
				t.Fatalf(
					"expected user id 10 got %d",
					userID,
				)
			}

			return nil
		},
	}

	service := NewService(repo)

	result, err := service.Reactivate(
		context.Background(),
		10, uint(99),
	)
	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if result.AccountStatus != "active" {
		t.Fatalf(
			"expected active got %s",
			result.AccountStatus,
		)
	}

	if callCount != 2 {
		t.Fatalf(
			"expected GetByID twice got %d",
			callCount,
		)
	}
}

func TestService_Reactivate_InvalidUserID(t *testing.T) {
	service := NewService(&mockRepository{})

	_, err := service.Reactivate(
		context.Background(),
		0, uint(99),
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf(
			"expected ErrInvalidInput got %v",
			err,
		)
	}
}

func TestService_Reactivate_UserNotFound(t *testing.T) {
	service := NewService(
		&mockRepository{
			getByIDFunc: func(
				ctx context.Context,
				id uint,
			) (*User, error) {
				return nil, ErrUserNotFound
			},
		},
	)

	_, err := service.Reactivate(
		context.Background(),
		10, uint(99),
	)

	if !errors.Is(err, ErrUserNotFound) {
		t.Fatalf(
			"expected ErrUserNotFound got %v",
			err,
		)
	}
}

func TestService_Reactivate_AlreadyActive(t *testing.T) {
	service := NewService(
		&mockRepository{
			user: &User{
				ID:            10,
				AccountStatus: "active",
			},
		},
	)

	_, err := service.Reactivate(
		context.Background(),
		10, uint(99),
	)

	if !errors.Is(err, ErrUserAlreadyActive) {
		t.Fatalf(
			"expected ErrUserAlreadyActive got %v",
			err,
		)
	}
}

func TestService_Reactivate_RepositoryError(t *testing.T) {
	expectedErr := errors.New("database failed")

	service := NewService(
		&mockRepository{
			user: &User{
				ID:            10,
				AccountStatus: "suspended",
			},
			reactivateFunc: func(
				ctx context.Context,
				userID uint, adminID uint,
			) error {
				return expectedErr
			},
		},
	)

	_, err := service.Reactivate(
		context.Background(),
		10, uint(99),
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected repository error got %v",
			err,
		)
	}
}

func TestService_Reactivate_RefreshError(t *testing.T) {
	expectedErr := errors.New("refresh failed")
	callCount := 0

	service := NewService(
		&mockRepository{
			getByIDFunc: func(
				ctx context.Context,
				id uint,
			) (*User, error) {
				callCount++

				if callCount == 1 {
					return &User{
						ID:            id,
						AccountStatus: "suspended",
					}, nil
				}

				return nil, expectedErr
			},
			reactivateFunc: func(
				ctx context.Context,
				userID uint, adminID uint,
			) error {
				return nil
			},
		},
	)

	_, err := service.Reactivate(
		context.Background(),
		10, uint(99),
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected refresh error got %v",
			err,
		)
	}
}

func TestService_IsActive_Active(t *testing.T) {
	service := NewService(
		&mockRepository{
			user: &User{
				ID:            10,
				AccountStatus: "active",
			},
		},
	)

	active, err := service.IsActive(
		context.Background(),
		10,
	)
	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if !active {
		t.Fatal(
			"expected user to be active",
		)
	}
}

func TestService_IsActive_Suspended(t *testing.T) {
	service := NewService(
		&mockRepository{
			user: &User{
				ID:            10,
				AccountStatus: "suspended",
			},
		},
	)

	active, err := service.IsActive(
		context.Background(),
		10,
	)
	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if active {
		t.Fatal(
			"expected user to be suspended",
		)
	}
}

func TestService_IsActive_InvalidUserID(t *testing.T) {
	service := NewService(&mockRepository{})

	_, err := service.IsActive(
		context.Background(),
		0,
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf(
			"expected ErrInvalidInput got %v",
			err,
		)
	}
}

func TestService_IsActive_RepositoryError(t *testing.T) {
	expectedErr := errors.New("database failed")

	service := NewService(
		&mockRepository{
			err: expectedErr,
		},
	)

	_, err := service.IsActive(
		context.Background(),
		10,
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected repository error got %v",
			err,
		)
	}
}

func TestService_ListForAdmin_Success(t *testing.T) {
	repo := &mockRepository{
		listForAdminFunc: func(
			ctx context.Context,
			filters AdminUserFilters,
		) ([]User, int, error) {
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

			return []User{
				{
					ID:            10,
					FullName:      "Rodrigue Cleaner",
					Email:         "rodrigue@example.com",
					Role:          "cleaner",
					AccountStatus: "active",
				},
			}, 1, nil
		},
	}

	service := NewService(repo)

	result, err := service.ListForAdmin(
		context.Background(),
		AdminUserFilters{
			Search:        "  Rodrigue  ",
			Role:          "  CLEANER  ",
			AccountStatus: "  ACTIVE  ",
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

	if result.Limit != 25 {
		t.Fatalf("expected limit 25, got %d", result.Limit)
	}

	if result.Offset != 10 {
		t.Fatalf("expected offset 10, got %d", result.Offset)
	}

	if len(result.Users) != 1 {
		t.Fatalf("expected 1 user, got %d", len(result.Users))
	}

	if result.Users[0].ID != 10 {
		t.Fatalf("expected user ID 10, got %d", result.Users[0].ID)
	}
}

func TestService_ListForAdmin_DefaultLimit(t *testing.T) {
	repo := &mockRepository{
		listForAdminFunc: func(
			ctx context.Context,
			filters AdminUserFilters,
		) ([]User, int, error) {
			if filters.Limit != 20 {
				t.Fatalf("expected default limit 20, got %d", filters.Limit)
			}

			return []User{}, 0, nil
		},
	}

	service := NewService(repo)

	result, err := service.ListForAdmin(
		context.Background(),
		AdminUserFilters{},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Limit != 20 {
		t.Fatalf("expected response limit 20, got %d", result.Limit)
	}
}

func TestService_ListForAdmin_CapsLimitAt100(t *testing.T) {
	repo := &mockRepository{
		listForAdminFunc: func(
			ctx context.Context,
			filters AdminUserFilters,
		) ([]User, int, error) {
			if filters.Limit != 100 {
				t.Fatalf("expected capped limit 100, got %d", filters.Limit)
			}

			return []User{}, 0, nil
		},
	}

	service := NewService(repo)

	result, err := service.ListForAdmin(
		context.Background(),
		AdminUserFilters{
			Limit: 500,
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Limit != 100 {
		t.Fatalf("expected response limit 100, got %d", result.Limit)
	}
}

func TestService_ListForAdmin_InvalidOffset(t *testing.T) {
	repoCalled := false

	repo := &mockRepository{
		listForAdminFunc: func(
			ctx context.Context,
			filters AdminUserFilters,
		) ([]User, int, error) {
			repoCalled = true
			return []User{}, 0, nil
		},
	}

	service := NewService(repo)

	result, err := service.ListForAdmin(
		context.Background(),
		AdminUserFilters{
			Offset: -1,
		},
	)

	if result != nil {
		t.Fatalf("expected nil result, got %+v", result)
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}

	if repoCalled {
		t.Fatal("expected repository not to be called")
	}
}

func TestService_ListForAdmin_InvalidAccountStatus(t *testing.T) {
	repoCalled := false

	repo := &mockRepository{
		listForAdminFunc: func(
			ctx context.Context,
			filters AdminUserFilters,
		) ([]User, int, error) {
			repoCalled = true
			return []User{}, 0, nil
		},
	}

	service := NewService(repo)

	result, err := service.ListForAdmin(
		context.Background(),
		AdminUserFilters{
			AccountStatus: "deleted",
		},
	)

	if result != nil {
		t.Fatalf("expected nil result, got %+v", result)
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}

	if repoCalled {
		t.Fatal("expected repository not to be called")
	}
}

func TestService_ListForAdmin_RepositoryError(t *testing.T) {
	expectedErr := errors.New("admin user query failed")

	repo := &mockRepository{
		listForAdminFunc: func(
			ctx context.Context,
			filters AdminUserFilters,
		) ([]User, int, error) {
			return nil, 0, expectedErr
		},
	}

	service := NewService(repo)

	result, err := service.ListForAdmin(
		context.Background(),
		AdminUserFilters{},
	)

	if result != nil {
		t.Fatalf("expected nil result, got %+v", result)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected repository error, got %v", err)
	}
}
