package companyaccounts

import (
	"context"
	"errors"
	"testing"
	"time"
)

type mockRepository struct {
	listCompaniesForUserFn func(
		context.Context,
		uint,
	) ([]CompanyMembership, error)

	createCompanyFn func(
		context.Context,
		*Company,
	) error

	addMemberFn func(
		context.Context,
		uint,
		uint,
		string,
	) error

	getByIDFn func(
		context.Context,
		uint,
	) (*Company, error)

	getMemberFn func(
		context.Context,
		uint,
		uint,
	) (*CompanyMember, error)

	removeMemberFn func(
		context.Context,
		uint,
		uint,
	) error

	listMembersFn func(
		context.Context,
		uint,
	) ([]CompanyMember, error)

	countActiveCleanerSeatsFn func(
		context.Context,
		uint,
	) (int, error)

	getCleanerSeatLimitFn func(
		context.Context,
		uint,
	) (int, error)

	updateMemberStatusFn func(
		context.Context,
		uint,
		uint,
		string,
	) error

	updateMemberRoleFn func(
		context.Context,
		uint,
		uint,
		string,
	) error

	countMembersByRolesAndStatusFn func(
		context.Context,
		uint,
		string,
		string,
	) (int, error)

	getCompanySubscriptionAccessFn func(
		context.Context,
		uint,
	) (*CompanySubscriptionAccess, error)

	countActiveDuoSeatsFn func(
		context.Context,
		uint,
	) (int, error)
}

func (m *mockRepository) GetCompanySubscriptionAccess(
	ctx context.Context,
	companyID uint,
) (*CompanySubscriptionAccess, error) {
	if m.getCompanySubscriptionAccessFn != nil {
		return m.getCompanySubscriptionAccessFn(ctx, companyID)
	}

	return &CompanySubscriptionAccess{
		PlanType:         "company",
		CleanerSeatLimit: 3,
	}, nil
}

func (m *mockRepository) CountActiveDuoSeats(
	ctx context.Context,
	companyID uint,
) (int, error) {
	if m.countActiveDuoSeatsFn != nil {
		return m.countActiveDuoSeatsFn(ctx, companyID)
	}

	return 0, nil
}

func (m *mockRepository) CreateCompany(
	ctx context.Context,
	company *Company,
) error {
	if m.createCompanyFn != nil {
		return m.createCompanyFn(
			ctx,
			company,
		)
	}

	return nil
}

func (m *mockRepository) CreateCompanyWithOwner(
	ctx context.Context,
	company *Company,
) error {
	if err := m.CreateCompany(ctx, company); err != nil {
		return err
	}

	return m.AddMember(
		ctx,
		company.ID,
		company.OwnerID,
		"owner",
	)
}
func (m *mockRepository) AddMember(
	ctx context.Context,
	companyID uint,
	userID uint,
	role string,
) error {
	if m.addMemberFn != nil {
		return m.addMemberFn(
			ctx,
			companyID,
			userID,
			role,
		)
	}

	return nil
}

func (m *mockRepository) GetByID(
	ctx context.Context,
	companyID uint,
) (*Company, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(
			ctx,
			companyID,
		)
	}

	return nil,
		ErrCompanyNotFound
}

func (m *mockRepository) GetMember(
	ctx context.Context,
	companyID uint,
	userID uint,
) (*CompanyMember, error) {
	if m.getMemberFn != nil {
		return m.getMemberFn(
			ctx,
			companyID,
			userID,
		)
	}

	return nil,
		ErrMemberNotFound
}

func (m *mockRepository) RemoveMember(
	ctx context.Context,
	companyID uint,
	userID uint,
) error {
	if m.removeMemberFn != nil {
		return m.removeMemberFn(
			ctx,
			companyID,
			userID,
		)
	}

	return nil
}

func (m *mockRepository) ListMembers(
	ctx context.Context,
	companyID uint,
) ([]CompanyMember, error) {
	if m.listMembersFn != nil {
		return m.listMembersFn(
			ctx,
			companyID,
		)
	}

	return []CompanyMember{},
		nil
}

func (m *mockRepository) CountActiveCleanerSeats(
	ctx context.Context,
	companyID uint,
) (int, error) {
	if m.countActiveCleanerSeatsFn != nil {
		return m.countActiveCleanerSeatsFn(
			ctx,
			companyID,
		)
	}

	return 0, nil
}

func (m *mockRepository) GetCleanerSeatLimit(
	ctx context.Context,
	companyID uint,
) (int, error) {
	if m.getCleanerSeatLimitFn != nil {
		return m.getCleanerSeatLimitFn(
			ctx,
			companyID,
		)
	}

	return 3, nil
}

func (m *mockRepository) UpdateMemberStatus(
	ctx context.Context,
	companyID uint,
	userID uint,
	status string,
) error {
	if m.updateMemberStatusFn != nil {
		return m.updateMemberStatusFn(
			ctx,
			companyID,
			userID,
			status,
		)
	}

	return nil
}

func (m *mockRepository) UpdateMemberRole(
	ctx context.Context,
	companyID uint,
	userID uint,
	role string,
) error {
	if m.updateMemberRoleFn != nil {
		return m.updateMemberRoleFn(
			ctx,
			companyID,
			userID,
			role,
		)
	}

	return nil
}

func (m *mockRepository) CountMembersByRolesAndStatus(
	ctx context.Context,
	companyID uint,
	role string,
	status string,
) (int, error) {
	if m.countMembersByRolesAndStatusFn != nil {
		return m.countMembersByRolesAndStatusFn(
			ctx,
			companyID,
			role,
			status,
		)
	}

	return 0, nil
}

func TestService_CreateCompany_Success(
	t *testing.T,
) {
	ownerAdded := false

	repo := &mockRepository{
		createCompanyFn: func(
			ctx context.Context,
			company *Company,
		) error {
			company.ID = 10
			company.CreatedAt =
				time.Now().UTC()
			company.UpdatedAt =
				company.CreatedAt

			return nil
		},

		addMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
			role string,
		) error {
			if companyID != 10 {
				t.Fatalf(
					"expected company ID 10, got %d",
					companyID,
				)
			}

			if userID != 5 {
				t.Fatalf(
					"expected owner ID 5, got %d",
					userID,
				)
			}

			if role != "owner" {
				t.Fatalf(
					"expected owner role, got %q",
					role,
				)
			}

			ownerAdded = true

			return nil
		},
	}

	service := NewService(repo)

	result, err :=
		service.CreateCompany(
			context.Background(),
			5,
			CreateCompanyRequest{
				Name:        " Wembi Cleaning Ltd ",
				Description: " East London cleaning company ",
				AccountType: "company",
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
			"expected company",
		)
	}

	if result.ID != 10 {
		t.Fatalf(
			"expected company ID 10, got %d",
			result.ID,
		)
	}

	if result.Name !=
		"Wembi Cleaning Ltd" {
		t.Fatalf(
			"unexpected company name %q",
			result.Name,
		)
	}

	if !ownerAdded {
		t.Fatal(
			"expected owner membership to be created",
		)
	}
}

func TestService_AddMember_CleanerSuccess(
	t *testing.T,
) {
	repo := &mockRepository{
		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			return &CompanyMember{
				CompanyID: companyID,

				UserID: userID,

				Role: "owner",

				Status: "active",
			}, nil
		},

		getCleanerSeatLimitFn: func(
			ctx context.Context,
			companyID uint,
		) (int, error) {
			return 3, nil
		},

		countActiveCleanerSeatsFn: func(
			ctx context.Context,
			companyID uint,
		) (int, error) {
			return 2, nil
		},

		addMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
			role string,
		) error {
			if userID != 8 {
				t.Fatalf(
					"expected user 8, got %d",
					userID,
				)
			}

			if role != "cleaner" {
				t.Fatalf(
					"expected cleaner role, got %q",
					role,
				)
			}

			return nil
		},
	}

	service := NewService(repo)

	err :=
		service.AddMember(
			context.Background(),
			10,
			5,
			AddMemberRequest{
				UserID: 8,
				Role:   "cleaner",
			},
		)

	if err != nil {
		t.Fatalf(
			"expected no error, got %v",
			err,
		)
	}
}

func TestService_AddMember_SeatLimitReached(
	t *testing.T,
) {
	repo := &mockRepository{
		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			return &CompanyMember{
				CompanyID: companyID,

				UserID: userID,

				Role: "owner",

				Status: "active",
			}, nil
		},

		getCleanerSeatLimitFn: func(
			ctx context.Context,
			companyID uint,
		) (int, error) {
			return 3, nil
		},

		countActiveCleanerSeatsFn: func(
			ctx context.Context,
			companyID uint,
		) (int, error) {
			return 3, nil
		},
	}

	service := NewService(repo)

	err :=
		service.AddMember(
			context.Background(),
			10,
			5,
			AddMemberRequest{
				UserID: 8,
				Role:   "cleaner",
			},
		)

	if !errors.Is(
		err,
		ErrSeatLimitReached,
	) {
		t.Fatalf(
			"expected ErrSeatLimitReached, got %v",
			err,
		)
	}
}

func TestService_AddMember_AdminDoesNotUseCleanerSeat(
	t *testing.T,
) {
	seatCheckCalled := false

	repo := &mockRepository{
		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			return &CompanyMember{
				CompanyID: companyID,

				UserID: userID,

				Role: "owner",

				Status: "active",
			}, nil
		},

		getCleanerSeatLimitFn: func(
			ctx context.Context,
			companyID uint,
		) (int, error) {
			seatCheckCalled = true

			return 3, nil
		},

		addMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
			role string,
		) error {
			if role != "admin" {
				t.Fatalf(
					"expected admin, got %q",
					role,
				)
			}

			return nil
		},
	}

	service := NewService(repo)

	err :=
		service.AddMember(
			context.Background(),
			10,
			5,
			AddMemberRequest{
				UserID: 9,
				Role:   "admin",
			},
		)

	if err != nil {
		t.Fatalf(
			"expected no error, got %v",
			err,
		)
	}

	if seatCheckCalled {
		t.Fatal(
			"admin should not consume cleaner seat",
		)
	}
}

func TestService_AddMember_ForbiddenCleanerManager(
	t *testing.T,
) {
	repo := &mockRepository{
		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			return &CompanyMember{
				CompanyID: companyID,

				UserID: userID,

				Role: "cleaner",

				Status: "active",
			}, nil
		},
	}

	service := NewService(repo)

	err :=
		service.AddMember(
			context.Background(),
			10,
			8,
			AddMemberRequest{
				UserID: 9,
				Role:   "cleaner",
			},
		)

	if !errors.Is(
		err,
		ErrForbidden,
	) {
		t.Fatalf(
			"expected ErrForbidden, got %v",
			err,
		)
	}
}

func TestService_RemoveMember_Success(
	t *testing.T,
) {
	removeCalled := false

	repo := &mockRepository{
		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			if userID == 5 {
				return &CompanyMember{
					CompanyID: companyID,

					UserID: 5,

					Role: "owner",

					Status: "active",
				}, nil
			}

			return &CompanyMember{
				CompanyID: companyID,

				UserID: userID,

				Role: "cleaner",

				Status: "active",
			}, nil
		},

		getByIDFn: func(
			ctx context.Context,
			companyID uint,
		) (*Company, error) {
			return &Company{
				ID: companyID,

				OwnerID: 5,
			}, nil
		},

		removeMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) error {
			removeCalled = true
			return nil
		},
	}

	service := NewService(repo)

	err :=
		service.RemoveMember(
			context.Background(),
			10,
			5,
			8,
		)

	if err != nil {
		t.Fatalf(
			"expected no error, got %v",
			err,
		)
	}

	if !removeCalled {
		t.Fatal(
			"expected member removal",
		)
	}
}

func TestService_RemoveMember_CannotRemoveOwner(
	t *testing.T,
) {
	repo := &mockRepository{
		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			return &CompanyMember{
				CompanyID: companyID,

				UserID: userID,

				Role: "owner",

				Status: "active",
			}, nil
		},

		getByIDFn: func(
			ctx context.Context,
			companyID uint,
		) (*Company, error) {
			return &Company{
				ID:      companyID,
				OwnerID: 5,
			}, nil
		},
	}

	service := NewService(repo)

	err :=
		service.RemoveMember(
			context.Background(),
			10,
			5,
			5,
		)

	if !errors.Is(
		err,
		ErrForbidden,
	) {
		t.Fatalf(
			"expected ErrForbidden, got %v",
			err,
		)
	}
}

func TestService_ListMembers_Success(
	t *testing.T,
) {
	repo := &mockRepository{
		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			return &CompanyMember{
				CompanyID: companyID,
				UserID:    userID,
				Role:      "cleaner",
				Status:    "active",
			}, nil
		},

		listMembersFn: func(
			ctx context.Context,
			companyID uint,
		) ([]CompanyMember, error) {
			return []CompanyMember{
				{
					ID:        1,
					CompanyID: companyID,
					UserID:    5,
					FullName:  "Company Owner",
					Role:      "owner",
					Status:    "active",
				},
				{
					ID:        2,
					CompanyID: companyID,
					UserID:    8,
					FullName:  "Cleaner One",
					Role:      "cleaner",
					Status:    "active",
				},
			}, nil
		},
	}

	service := NewService(repo)

	result, err :=
		service.ListMembers(
			context.Background(),
			10,
			8,
		)

	if err != nil {
		t.Fatalf(
			"expected no error, got %v",
			err,
		)
	}

	if len(result) != 2 {
		t.Fatalf(
			"expected 2 members, got %d",
			len(result),
		)
	}
}

func TestService_UpdateMemberStatus_DeactivateCleaner(
	t *testing.T,
) {
	statusUpdated := false

	repo := &mockRepository{
		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			if userID == 5 {
				return &CompanyMember{
					CompanyID: companyID,

					UserID: 5,

					Role: "owner",

					Status: "active",
				}, nil
			}

			return &CompanyMember{
				CompanyID: companyID,

				UserID: userID,

				Role: "cleaner",

				Status: "active",
			}, nil
		},

		getByIDFn: func(
			ctx context.Context,
			companyID uint,
		) (*Company, error) {
			return &Company{
				ID:      companyID,
				OwnerID: 5,
			}, nil
		},

		updateMemberStatusFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
			status string,
		) error {
			if status != "inactive" {
				t.Fatalf(
					"expected inactive, got %q",
					status,
				)
			}

			statusUpdated = true

			return nil
		},
	}

	service := NewService(repo)

	err :=
		service.UpdateMemberStatus(
			context.Background(),
			10,
			5,
			8,
			UpdateMemberStatusRequest{
				Status: "inactive",
			},
		)

	if err != nil {
		t.Fatalf(
			"expected no error, got %v",
			err,
		)
	}

	if !statusUpdated {
		t.Fatal(
			"expected status update",
		)
	}
}

func TestService_UpdateMemberStatus_ReactivationSeatLimit(
	t *testing.T,
) {
	repo := &mockRepository{
		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			if userID == 5 {
				return &CompanyMember{
					CompanyID: companyID,

					UserID: 5,

					Role: "owner",

					Status: "active",
				}, nil
			}

			return &CompanyMember{
				CompanyID: companyID,

				UserID: userID,

				Role: "cleaner",

				Status: "inactive",
			}, nil
		},

		getByIDFn: func(
			ctx context.Context,
			companyID uint,
		) (*Company, error) {
			return &Company{
				ID:      companyID,
				OwnerID: 5,
			}, nil
		},

		getCleanerSeatLimitFn: func(
			ctx context.Context,
			companyID uint,
		) (int, error) {
			return 3, nil
		},

		countActiveCleanerSeatsFn: func(
			ctx context.Context,
			companyID uint,
		) (int, error) {
			return 3, nil
		},
	}

	service := NewService(repo)

	err :=
		service.UpdateMemberStatus(
			context.Background(),
			10,
			5,
			8,
			UpdateMemberStatusRequest{
				Status: "active",
			},
		)

	if !errors.Is(
		err,
		ErrSeatLimitReached,
	) {
		t.Fatalf(
			"expected ErrSeatLimitReached, got %v",
			err,
		)
	}
}

func TestService_GetDashboard_Success(
	t *testing.T,
) {
	repo := &mockRepository{
		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			return &CompanyMember{
				CompanyID: companyID,

				UserID: userID,

				Role: "owner",

				Status: "active",
			}, nil
		},

		getByIDFn: func(
			ctx context.Context,
			companyID uint,
		) (*Company, error) {
			return &Company{
				ID: companyID,

				OwnerID:     5,
				AccountType: "company",

				Name: "Wembi Cleaning Ltd",
			}, nil
		},

		listMembersFn: func(
			ctx context.Context,
			companyID uint,
		) ([]CompanyMember, error) {
			return []CompanyMember{
				{
					UserID: 5,
					Role:   "owner",
					Status: "active",
				},
				{
					UserID: 8,
					Role:   "cleaner",
					Status: "active",
				},
				{
					UserID: 9,
					Role:   "cleaner",
					Status: "inactive",
				},
			}, nil
		},

		countActiveCleanerSeatsFn: func(
			ctx context.Context,
			companyID uint,
		) (int, error) {
			return 1, nil
		},
		getCleanerSeatLimitFn: func(
			ctx context.Context,
			companyID uint,
		) (int, error) {
			return 3, nil
		},

		countMembersByRolesAndStatusFn: func(
			ctx context.Context,
			companyID uint,
			role string,
			status string,
		) (int, error) {
			switch {
			case role == "cleaner" &&
				status == "active":
				return 1, nil

			case role == "cleaner" &&
				status == "inactive":
				return 1, nil

			case role == "admin":
				return 0, nil

			default:
				return 0, nil
			}
		},
	}

	service := NewService(repo)

	result, err :=
		service.GetDashboard(
			context.Background(),
			10,
			5,
		)

	if err != nil {
		t.Fatalf(
			"expected no error, got %v",
			err,
		)
	}

	if result.TotalMembers != 3 {
		t.Fatalf(
			"expected 3 members, got %d",
			result.TotalMembers,
		)
	}

	if result.ActiveCleaners != 1 {
		t.Fatalf(
			"expected 1 active cleaner, got %d",
			result.ActiveCleaners,
		)
	}

	if result.SeatUsage.SeatLimit != 3 {
		t.Fatalf(
			"expected seat limit 3, got %d",
			result.SeatUsage.SeatLimit,
		)
	}

	if result.SeatUsage.SeatsUsed != 1 {
		t.Fatalf(
			"expected 1 used seat, got %d",
			result.SeatUsage.SeatsUsed,
		)
	}

	if result.SeatUsage.SeatsRemaining != 2 {
		t.Fatalf(
			"expected 2 remaining seats, got %d",
			result.SeatUsage.SeatsRemaining,
		)
	}
}

func TestService_AddMember_AdminCanAddCleaner(t *testing.T) {
	addCalled := false

	repo := &mockRepository{
		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			return &CompanyMember{
				CompanyID: companyID,
				UserID:    userID,
				Role:      "admin",
				Status:    "active",
			}, nil
		},
		getCleanerSeatLimitFn: func(
			ctx context.Context,
			companyID uint,
		) (int, error) {
			return 3, nil
		},
		countActiveCleanerSeatsFn: func(
			ctx context.Context,
			companyID uint,
		) (int, error) {
			return 1, nil
		},
		addMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
			role string,
		) error {
			if role != "cleaner" {
				t.Fatalf("expected cleaner, got %q", role)
			}

			addCalled = true
			return nil
		},
	}

	service := NewService(repo)

	err := service.AddMember(
		context.Background(),
		10,
		6,
		AddMemberRequest{
			UserID: 8,
			Role:   "cleaner",
		},
	)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if !addCalled {
		t.Fatal("expected cleaner to be added")
	}
}

func TestService_AddMember_AdminCannotAddAdmin(t *testing.T) {
	repo := &mockRepository{
		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			return &CompanyMember{
				CompanyID: companyID,
				UserID:    userID,
				Role:      "admin",
				Status:    "active",
			}, nil
		},
	}

	service := NewService(repo)

	err := service.AddMember(
		context.Background(),
		10,
		6,
		AddMemberRequest{
			UserID: 9,
			Role:   "admin",
		},
	)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

func TestService_RemoveMember_AdminCannotRemoveAdmin(t *testing.T) {
	removeCalled := false

	repo := &mockRepository{
		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			if userID == 6 {
				return &CompanyMember{
					CompanyID: companyID,
					UserID:    6,
					Role:      "admin",
					Status:    "active",
				}, nil
			}

			return &CompanyMember{
				CompanyID: companyID,
				UserID:    userID,
				Role:      "admin",
				Status:    "active",
			}, nil
		},
		getByIDFn: func(
			ctx context.Context,
			companyID uint,
		) (*Company, error) {
			return &Company{
				ID:      companyID,
				OwnerID: 5,
			}, nil
		},
		removeMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) error {
			removeCalled = true
			return nil
		},
	}

	service := NewService(repo)

	err := service.RemoveMember(
		context.Background(),
		10,
		6,
		7,
	)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}

	if removeCalled {
		t.Fatal("admin must not remove another admin")
	}
}

func TestService_RemoveMember_AdminCanRemoveCleaner(t *testing.T) {
	removeCalled := false

	repo := &mockRepository{
		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			if userID == 6 {
				return &CompanyMember{
					CompanyID: companyID,
					UserID:    6,
					Role:      "admin",
					Status:    "active",
				}, nil
			}

			return &CompanyMember{
				CompanyID: companyID,
				UserID:    userID,
				Role:      "cleaner",
				Status:    "active",
			}, nil
		},
		getByIDFn: func(
			ctx context.Context,
			companyID uint,
		) (*Company, error) {
			return &Company{
				ID:      companyID,
				OwnerID: 5,
			}, nil
		},
		removeMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) error {
			removeCalled = true
			return nil
		},
	}

	service := NewService(repo)

	err := service.RemoveMember(
		context.Background(),
		10,
		6,
		8,
	)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if !removeCalled {
		t.Fatal("expected cleaner removal")
	}
}

func TestService_UpdateMemberStatus_AdminCannotChangeAdmin(t *testing.T) {
	updateCalled := false

	repo := &mockRepository{
		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			if userID == 6 {
				return &CompanyMember{
					CompanyID: companyID,
					UserID:    6,
					Role:      "admin",
					Status:    "active",
				}, nil
			}

			return &CompanyMember{
				CompanyID: companyID,
				UserID:    userID,
				Role:      "admin",
				Status:    "active",
			}, nil
		},
		getByIDFn: func(
			ctx context.Context,
			companyID uint,
		) (*Company, error) {
			return &Company{
				ID:      companyID,
				OwnerID: 5,
			}, nil
		},
		updateMemberStatusFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
			status string,
		) error {
			updateCalled = true
			return nil
		},
	}

	service := NewService(repo)

	err := service.UpdateMemberStatus(
		context.Background(),
		10,
		6,
		7,
		UpdateMemberStatusRequest{
			Status: "inactive",
		},
	)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}

	if updateCalled {
		t.Fatal("admin must not change another admin's status")
	}
}

func TestService_UpdateMemberRole_AdminForbidden(t *testing.T) {
	updateCalled := false

	repo := &mockRepository{
		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			return &CompanyMember{
				CompanyID: companyID,
				UserID:    userID,
				Role:      "admin",
				Status:    "active",
			}, nil
		},
		updateMemberRoleFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
			role string,
		) error {
			updateCalled = true
			return nil
		},
	}

	service := NewService(repo)

	err := service.UpdateMemberRole(
		context.Background(),
		10,
		6,
		8,
		UpdateMemberRolesRequest{
			Role: "admin",
		},
	)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}

	if updateCalled {
		t.Fatal("admin must not change company member roles")
	}
}

func TestService_UpdateMemberRole_OwnerCanPromoteCleaner(t *testing.T) {
	updateCalled := false

	repo := &mockRepository{
		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			if userID == 5 {
				return &CompanyMember{
					CompanyID: companyID,
					UserID:    5,
					Role:      "owner",
					Status:    "active",
				}, nil
			}

			return &CompanyMember{
				CompanyID: companyID,
				UserID:    userID,
				Role:      "cleaner",
				Status:    "active",
			}, nil
		},
		getByIDFn: func(
			ctx context.Context,
			companyID uint,
		) (*Company, error) {
			return &Company{
				ID:      companyID,
				OwnerID: 5,
			}, nil
		},
		updateMemberRoleFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
			role string,
		) error {
			if role != "admin" {
				t.Fatalf("expected admin, got %q", role)
			}

			updateCalled = true
			return nil
		},
	}

	service := NewService(repo)

	err := service.UpdateMemberRole(
		context.Background(),
		10,
		5,
		8,
		UpdateMemberRolesRequest{
			Role: "admin",
		},
	)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if !updateCalled {
		t.Fatal("expected owner to promote cleaner")
	}
}

func TestService_UpdateMemberRole_DemoteAdminChecksCleanerSeatLimit(t *testing.T) {
	repo := &mockRepository{
		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			if userID == 5 {
				return &CompanyMember{
					CompanyID: companyID,
					UserID:    5,
					Role:      "owner",
					Status:    "active",
				}, nil
			}

			return &CompanyMember{
				CompanyID: companyID,
				UserID:    userID,
				Role:      "admin",
				Status:    "active",
			}, nil
		},
		getByIDFn: func(
			ctx context.Context,
			companyID uint,
		) (*Company, error) {
			return &Company{
				ID:          companyID,
				OwnerID:     5,
				AccountType: "small_team",
			}, nil
		},
		getCompanySubscriptionAccessFn: func(
			ctx context.Context,
			companyID uint,
		) (*CompanySubscriptionAccess, error) {
			return &CompanySubscriptionAccess{
				PlanType:         "small_team",
				CleanerSeatLimit: 3,
			}, nil
		},
		getCleanerSeatLimitFn: func(
			ctx context.Context,
			companyID uint,
		) (int, error) {
			return 3, nil
		},
		countActiveCleanerSeatsFn: func(
			ctx context.Context,
			companyID uint,
		) (int, error) {
			return 3, nil
		},
	}

	service := NewService(repo)

	err := service.UpdateMemberRole(
		context.Background(),
		10,
		5,
		7,
		UpdateMemberRolesRequest{
			Role: "cleaner",
		},
	)

	if !errors.Is(err, ErrSeatLimitReached) {
		t.Fatalf(
			"expected ErrSeatLimitReached, got %v",
			err,
		)
	}
}

func TestService_EnsureCleanerSeatAvailable(t *testing.T) {
	tests := []struct {
		name       string
		planType   string
		seatLimit  int
		duoSeats   int
		cleanSeats int
		wantErr    error
	}{
		{
			name:      "Duo full with owner and cleaner",
			planType:  "duo",
			seatLimit: 2,
			duoSeats:  2,
			wantErr:   ErrSeatLimitReached,
		},
		{
			name:      "Duo owner only",
			planType:  "duo",
			seatLimit: 2,
			duoSeats:  1,
		},
		{
			name:       "Company has available seat",
			planType:   "company",
			seatLimit:  3,
			cleanSeats: 2,
		},
		{
			name:       "Company full",
			planType:   "company",
			seatLimit:  3,
			cleanSeats: 3,
			wantErr:    ErrSeatLimitReached,
		},
		{
			name:      "Zero seat limit rejected",
			planType:  "duo",
			seatLimit: 0,
			wantErr:   ErrSeatLimitReached,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &mockRepository{
				getCompanySubscriptionAccessFn: func(
					ctx context.Context,
					companyID uint,
				) (*CompanySubscriptionAccess, error) {
					return &CompanySubscriptionAccess{
						PlanType:         tt.planType,
						CleanerSeatLimit: tt.seatLimit,
					}, nil
				},
				countActiveDuoSeatsFn: func(
					ctx context.Context,
					companyID uint,
				) (int, error) {
					return tt.duoSeats, nil
				},
				countActiveCleanerSeatsFn: func(
					ctx context.Context,
					companyID uint,
				) (int, error) {
					return tt.cleanSeats, nil
				},
			}

			service := NewService(repo)

			err := service.ensureCleanerSeatAvailable(
				context.Background(),
				10,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected error %v, got %v",
					tt.wantErr,
					err,
				)
			}
		})
	}
}

func TestService_AddMember_DuoRejectsThirdCleaner(t *testing.T) {
	addMemberCalled := false

	repo := &mockRepository{
		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			return &CompanyMember{
				Role:   "owner",
				Status: "active",
			}, nil
		},
		getCompanySubscriptionAccessFn: func(
			ctx context.Context,
			companyID uint,
		) (*CompanySubscriptionAccess, error) {
			return &CompanySubscriptionAccess{
				PlanType:         "duo",
				CleanerSeatLimit: 2,
			}, nil
		},
		countActiveDuoSeatsFn: func(
			ctx context.Context,
			companyID uint,
		) (int, error) {
			return 2, nil
		},
		addMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
			role string,
		) error {
			addMemberCalled = true
			return nil
		},
	}

	service := NewService(repo)

	err := service.AddMember(
		context.Background(),
		10,
		1,
		AddMemberRequest{
			UserID: 3,
			Role:   "cleaner",
		},
	)

	if !errors.Is(err, ErrSeatLimitReached) {
		t.Fatalf(
			"expected ErrSeatLimitReached, got %v",
			err,
		)
	}

	if addMemberCalled {
		t.Fatal("third cleaner must not be added to a full Duo")
	}
}

func TestService_UpdateMemberStatus_DuoRejectsReactivation(t *testing.T) {
	updateCalled := false

	repo := &mockRepository{
		getByIDFn: func(
			ctx context.Context,
			companyID uint,
		) (*Company, error) {
			return &Company{
				ID:      companyID,
				OwnerID: 1,
			}, nil
		},
		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			if userID == 1 {
				return &CompanyMember{
					Role:   "owner",
					Status: "active",
				}, nil
			}

			return &CompanyMember{
				Role:   "cleaner",
				Status: "inactive",
			}, nil
		},
		getCompanySubscriptionAccessFn: func(
			ctx context.Context,
			companyID uint,
		) (*CompanySubscriptionAccess, error) {
			return &CompanySubscriptionAccess{
				PlanType:         "duo",
				CleanerSeatLimit: 2,
			}, nil
		},
		countActiveDuoSeatsFn: func(
			ctx context.Context,
			companyID uint,
		) (int, error) {
			return 2, nil
		},
		updateMemberStatusFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
			status string,
		) error {
			updateCalled = true
			return nil
		},
	}

	service := NewService(repo)

	err := service.UpdateMemberStatus(
		context.Background(),
		10,
		1,
		3,
		UpdateMemberStatusRequest{
			Status: "active",
		},
	)

	if !errors.Is(err, ErrSeatLimitReached) {
		t.Fatalf(
			"expected ErrSeatLimitReached, got %v",
			err,
		)
	}

	if updateCalled {
		t.Fatal("inactive cleaner must not be reactivated when Duo is full")
	}
}

func TestService_UpdateMemberRole_DuoRejectsThirdCleaner(t *testing.T) {
	updateCalled := false

	repo := &mockRepository{
		getByIDFn: func(
			ctx context.Context,
			companyID uint,
		) (*Company, error) {
			return &Company{
				ID:      companyID,
				OwnerID: 1,
			}, nil
		},
		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			if userID == 1 {
				return &CompanyMember{
					Role:   "owner",
					Status: "active",
				}, nil
			}

			return &CompanyMember{
				Role:   "admin",
				Status: "active",
			}, nil
		},
		getCompanySubscriptionAccessFn: func(
			ctx context.Context,
			companyID uint,
		) (*CompanySubscriptionAccess, error) {
			return &CompanySubscriptionAccess{
				PlanType:         "duo",
				CleanerSeatLimit: 2,
			}, nil
		},
		countActiveDuoSeatsFn: func(
			ctx context.Context,
			companyID uint,
		) (int, error) {
			return 2, nil
		},
		updateMemberRoleFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
			role string,
		) error {
			updateCalled = true
			return nil
		},
	}

	service := NewService(repo)

	err := service.UpdateMemberRole(
		context.Background(),
		10,
		1,
		3,
		UpdateMemberRolesRequest{
			Role: "cleaner",
		},
	)

	if !errors.Is(err, ErrSeatLimitReached) {
		t.Fatalf(
			"expected ErrSeatLimitReached, got %v",
			err,
		)
	}

	if updateCalled {
		t.Fatal("third cleaner must not be promoted when Duo is full")
	}
}

func TestService_AddMember_DuoRejectsAdmin(t *testing.T) {
	addMemberCalled := false

	repo := &mockRepository{
		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			return &CompanyMember{
				CompanyID: companyID,
				UserID:    userID,
				Role:      "owner",
				Status:    "active",
			}, nil
		},
		getCompanySubscriptionAccessFn: func(
			ctx context.Context,
			companyID uint,
		) (*CompanySubscriptionAccess, error) {
			return &CompanySubscriptionAccess{
				PlanType:         "duo",
				CleanerSeatLimit: 2,
			}, nil
		},
		addMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
			role string,
		) error {
			addMemberCalled = true
			return nil
		},
	}

	service := NewService(repo)

	err := service.AddMember(
		context.Background(),
		10,
		1,
		AddMemberRequest{
			UserID: 3,
			Role:   "admin",
		},
	)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf(
			"expected ErrForbidden, got %v",
			err,
		)
	}

	if addMemberCalled {
		t.Fatal("Duo must not allow administrator membership")
	}
}

func TestService_UpdateMemberRole_DuoRejectsAdminPromotion(t *testing.T) {
	updateCalled := false

	repo := &mockRepository{
		getByIDFn: func(
			ctx context.Context,
			companyID uint,
		) (*Company, error) {
			return &Company{
				ID:      companyID,
				OwnerID: 1,
			}, nil
		},

		getMemberFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (*CompanyMember, error) {
			if userID == 1 {
				return &CompanyMember{
					Role:   "owner",
					Status: "active",
				}, nil
			}

			return &CompanyMember{
				Role:   "cleaner",
				Status: "active",
			}, nil
		},
		getCompanySubscriptionAccessFn: func(
			ctx context.Context,
			companyID uint,
		) (*CompanySubscriptionAccess, error) {
			return &CompanySubscriptionAccess{
				PlanType:         "duo",
				CleanerSeatLimit: 2,
			}, nil
		},
		updateMemberRoleFn: func(
			ctx context.Context,
			companyID uint,
			userID uint,
			role string,
		) error {
			updateCalled = true
			return nil
		},
	}

	service := NewService(repo)

	err := service.UpdateMemberRole(
		context.Background(),
		10,
		1,
		3,
		UpdateMemberRolesRequest{
			Role: "admin",
		},
	)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf(
			"expected ErrForbidden, got %v",
			err,
		)
	}

	if updateCalled {
		t.Fatal("Duo cleaner must not be promoted to administrator")
	}
}

func TestService_CreateCompany_AccountTypes(t *testing.T) {
	tests := []struct {
		name        string
		accountType string
		wantType    string
		wantErr     bool
	}{
		{
			name:        "duo account",
			accountType: "duo",
			wantType:    "duo",
		},
		{
			name:        "small team account",
			accountType: "small_team",
			wantType:    "small_team",
		},
		{
			name:        "cleaning company account",
			accountType: "company",
			wantType:    "company",
		},
		{
			name:        "cleaning company account",
			accountType: "recruiter",
			wantType:    "recruiter",
		},
		{
			name:        "normalizes uppercase and spaces",
			accountType: " COMPANY ",
			wantType:    "company",
		},
		{
			name:        "rejects invalid account type",
			accountType: "unsupported_workspace",
			wantErr:     true,
		},
		{
			name:    "rejects missing account type",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			createCalled := false

			repo := &mockRepository{
				createCompanyFn: func(
					ctx context.Context,
					company *Company,
				) error {
					createCalled = true

					if company.AccountType != tt.wantType {
						t.Fatalf(
							"expected account type %q, got %q",
							tt.wantType,
							company.AccountType,
						)
					}

					company.ID = 10
					return nil
				},
			}

			service := NewService(repo)

			result, err := service.CreateCompany(
				context.Background(),
				5,
				CreateCompanyRequest{
					Name:        "Jobira Test Account",
					AccountType: tt.accountType,
				},
			)

			if tt.wantErr {
				if !errors.Is(err, ErrInvalidInput) {
					t.Fatalf(
						"expected ErrInvalidInput, got %v",
						err,
					)
				}

				if createCalled {
					t.Fatal("repository called for invalid account type")
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !createCalled {
				t.Fatal("expected repository to be called")
			}

			if result == nil || result.AccountType != tt.wantType {
				t.Fatalf("unexpected company result: %+v", result)
			}
		})
	}
}

func (m *mockRepository) ListCompaniesForUser(ctx context.Context, userID uint) ([]CompanyMembership, error) {
	if m.listCompaniesForUserFn != nil {
		return m.listCompaniesForUserFn(ctx, userID)
	}
	return []CompanyMembership{}, nil
}
