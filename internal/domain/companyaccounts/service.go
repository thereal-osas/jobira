package companyaccounts

import (
	"context"
	"errors"
	"strings"
)

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) CreateCompany(ctx context.Context, ownerID uint, req CreateCompanyRequest) (*Company, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)
	req.AccountType = strings.ToLower(strings.TrimSpace(req.AccountType))

	switch req.AccountType {
	case "duo", "small_team", "company", "recruiter":
		// Supported account types.
	default:
		return nil, ErrInvalidInput
	}

	if ownerID == 0 || req.Name == "" {
		return nil, ErrInvalidInput
	}

	company := &Company{
		OwnerID:     ownerID,
		AccountType: req.AccountType,
		Name:        req.Name,
		Description: req.Description,
	}

	if err := s.repo.CreateCompanyWithOwner(ctx, company); err != nil {
		return nil, err
	}

	return company, nil
}

func (s *Service) AddMember(ctx context.Context, companyID uint, requesterID uint, req AddMemberRequest) error {
	if companyID == 0 || requesterID == 0 || req.UserID == 0 {
		return ErrInvalidInput
	}

	req.Role = strings.ToLower(strings.TrimSpace(req.Role))

	if req.Role == "" {
		req.Role = "cleaner"
	}

	if !validCompanyRole(req.Role) {
		return ErrInvalidInput
	}

	if req.Role == "owner" {
		return ErrForbidden
	}

	requester, err := s.requireCompanyManager(
		ctx,
		companyID,
		requesterID,
	)
	if err != nil {
		return err
	}

	if req.Role == "admin" && requester.Role != "owner" {
		return ErrForbidden
	}

	if req.Role == "admin" {
		access, err := s.repo.GetCompanySubscriptionAccess(
			ctx,
			companyID,
		)
		if err != nil {
			return err
		}

		if access == nil {
			return ErrSeatPlanNotFound
		}

		if access.PlanType == "duo" {
			return ErrForbidden
		}

		if access.PlanType == "company" {
			if err := s.ensureCleanerSeatAvailable(ctx, companyID); err != nil {
				return err
			}
		}
	}

	if req.Role == "cleaner" {
		if err := s.ensureCleanerSeatAvailable(
			ctx,
			companyID,
		); err != nil {
			return err
		}
	}

	return s.repo.AddMember(ctx, companyID, req.UserID, req.Role)
}

func (s *Service) RemoveMember(ctx context.Context, companyID uint, requesterID uint, userID uint) error {
	if companyID == 0 || requesterID == 0 || userID == 0 {
		return ErrInvalidInput
	}

	requester, err := s.requireCompanyManager(
		ctx,
		companyID,
		requesterID,
	)
	if err != nil {
		return err
	}

	company, err := s.repo.GetByID(
		ctx,
		companyID,
	)
	if err != nil {
		return err
	}

	if company.OwnerID == userID {
		return ErrForbidden
	}

	member, err := s.repo.GetMember(
		ctx,
		companyID,
		userID,
	)
	if err != nil {
		return err
	}

	if member.Role == "owner" {
		return ErrForbidden
	}

	// Admins may manage cleaners, but not other admins
	if requester.Role == "admin" && member.Role != "cleaner" {
		return ErrForbidden
	}

	return s.repo.RemoveMember(ctx, companyID, userID)
}

func (s *Service) ListMembers(ctx context.Context, companyID uint, requesterID uint) ([]CompanyMember, error) {
	if companyID == 0 ||
		requesterID == 0 {
		return nil,
			ErrInvalidInput
	}

	if err :=
		s.requireCompanyMember(
			ctx,
			companyID,
			requesterID,
		); err != nil {
		return nil, err
	}

	return s.repo.ListMembers(
		ctx,
		companyID,
	)
}
func (s *Service) UpdateMemberStatus(ctx context.Context, companyID uint, requesterID uint, userID uint, req UpdateMemberStatusRequest) error {
	if companyID == 0 || requesterID == 0 || userID == 0 {
		return ErrInvalidInput
	}

	req.Status =
		strings.ToLower(
			strings.TrimSpace(
				req.Status,
			),
		)

	if req.Status != "active" &&
		req.Status != "inactive" {
		return ErrInvalidInput
	}

	requester, err := s.requireCompanyManager(
		ctx,
		companyID,
		requesterID,
	)
	if err != nil {
		return err
	}

	company, err :=
		s.repo.GetByID(
			ctx,
			companyID,
		)
	if err != nil {
		return err
	}

	if company.OwnerID == userID {
		return ErrForbidden
	}

	member, err :=
		s.repo.GetMember(
			ctx,
			companyID,
			userID,
		)
	if err != nil {
		return err
	}

	if member.Role == "owner" {
		return ErrForbidden
	}

	//Admins may change cleaner status, but not another admin's status
	if requester.Role == "admin" && member.Role != "cleaner" {
		return ErrForbidden
	}

	if req.Status == "active" && member.Status != "active" {
		access, err := s.repo.GetCompanySubscriptionAccess(ctx, companyID)
		if err != nil {
			return err
		}

		if access == nil {
			return ErrSeatPlanNotFound
		}

		if commercialMemberConsumesSeat(
			access.PlanType, member.Role, "active",
		) {
			if err := s.ensureCleanerSeatAvailable(ctx, companyID); err != nil {
				return err
			}
		}
	}
	return s.repo.UpdateMemberStatus(
		ctx,
		companyID,
		userID,
		req.Status,
	)
}

func (s *Service) UpdateMemberRole(ctx context.Context, companyID uint, requesterID uint, userID uint, req UpdateMemberRolesRequest) error {
	if companyID == 0 || requesterID == 0 || userID == 0 {
		return ErrInvalidInput
	}

	req.Role = strings.ToLower(strings.TrimSpace(req.Role))

	if req.Role != "admin" &&
		req.Role != "cleaner" {
		return ErrInvalidInput
	}

	requester, err := s.requireCompanyManager(
		ctx,
		companyID,
		requesterID,
	)
	if err != nil {
		return err
	}

	//Only the owner may promote or demote company members.
	if requester.Role != "owner" {
		return ErrForbidden
	}

	company, err := s.repo.GetByID(
		ctx,
		companyID,
	)
	if err != nil {
		return err
	}

	if company.OwnerID == userID {
		return ErrForbidden
	}

	member, err := s.repo.GetMember(
		ctx,
		companyID,
		userID,
	)

	if err != nil {
		return err
	}

	if member.Role == "owner" {
		return ErrForbidden
	}

	if req.Role == "admin" {
		access, err := s.repo.GetCompanySubscriptionAccess(
			ctx,
			companyID,
		)
		if err != nil {
			return err
		}

		if access == nil {
			return ErrSeatPlanNotFound
		}

		if access.PlanType == "duo" {
			return ErrForbidden
		}
	}

	if req.Role != member.Role && member.Status == "active" {
		access, err := s.repo.GetCompanySubscriptionAccess(ctx, companyID)
		if err != nil {
			return err
		}

		if access == nil {
			return ErrSeatPlanNotFound
		}

		if commercialMemberNeedsSeat(
			access.PlanType,
			member.Role,
			member.Status,
			req.Role,
			member.Status,
		) {
			if err := s.ensureCleanerSeatAvailable(ctx, companyID); err != nil {
				return err
			}
		}
	}
	return s.repo.UpdateMemberRole(
		ctx,
		companyID,
		userID,
		req.Role,
	)
}

func (s *Service) GetDashboard(ctx context.Context, companyID uint, requesterID uint) (*CompanyDashboard, error) {
	if companyID == 0 || requesterID == 0 {
		return nil, ErrInvalidInput
	}

	if _, err := s.requireCompanyManager(
		ctx,
		companyID,
		requesterID,
	); err != nil {
		return nil, err
	}

	company, err :=
		s.repo.GetByID(
			ctx,
			companyID,
		)
	if err != nil {
		return nil, err
	}

	members, err :=
		s.repo.ListMembers(
			ctx,
			companyID,
		)
	if err != nil {
		return nil, err
	}

	seatLimit, err :=
		s.repo.GetCleanerSeatLimit(
			ctx,
			companyID,
		)
	if err != nil {
		return nil, err
	}

	activeCleaners, err :=
		s.repo.CountMembersByRolesAndStatus(
			ctx,
			companyID,
			"cleaner",
			"active",
		)
	if err != nil {
		return nil, err
	}

	inactiveCleaners, err :=
		s.repo.CountMembersByRolesAndStatus(
			ctx,
			companyID,
			"cleaner",
			"inactive",
		)
	if err != nil {
		return nil, err
	}

	adminCount, err :=
		s.repo.CountMembersByRolesAndStatus(
			ctx,
			companyID,
			"admin",
			"",
		)
	if err != nil {
		return nil, err
	}

	seatsUsed := activeCleaners

	access, err := s.repo.GetCompanySubscriptionAccess(ctx, companyID)
	if err != nil {
		return nil, err
	}

	if access != nil && access.PlanType == "company" {
		seatsUsed, err = s.repo.CountActiveCleanerSeats(ctx, companyID)
		if err != nil {
			return nil, err
		}
	}

	seatsRemaining := commercialSeatRemaining(seatLimit, seatsUsed)

	return &CompanyDashboard{
		Company: *company,

		TotalMembers: len(members),

		ActiveCleaners: activeCleaners,

		InactiveCleaners: inactiveCleaners,

		AdminCount: adminCount,

		SeatUsage: CompanySeatUsage{
			CompanyID: companyID,

			SeatLimit: seatLimit,

			SeatsUsed: seatsUsed,

			SeatsRemaining: seatsRemaining,
		},
	}, nil
}

func (s *Service) requireCompanyMember(ctx context.Context, companyID uint, userID uint,
) error {
	if companyID == 0 ||
		userID == 0 {
		return ErrInvalidInput
	}

	_, err := s.repo.GetMember(
		ctx,
		companyID,
		userID,
	)

	if errors.Is(
		err,
		ErrMemberNotFound,
	) {
		return ErrForbidden
	}

	if err != nil {
		return err
	}

	return nil
}

func (s *Service) CanManageCompany(ctx context.Context, companyID uint, userID uint) (bool, error) {
	if companyID == 0 || userID == 0 {
		return false, nil
	}

	_, err := s.requireCompanyManager(ctx, companyID, userID)
	if err != nil {
		if errors.Is(err, ErrForbidden) || errors.Is(err, ErrMemberNotFound) {
			return false, nil
		}

		return false, err
	}
	return true, nil
}

func (s *Service) requireCompanyManager(ctx context.Context, companyID uint, userID uint) (*CompanyMember, error) {
	member, err := s.repo.GetMember(
		ctx,
		companyID,
		userID,
	)

	if err != nil {
		if err == ErrMemberNotFound {
			return nil, ErrForbidden
		}

		return nil, err
	}

	if member.Role != "owner" &&
		member.Role != "admin" {
		return nil, ErrForbidden
	}

	if member.Status != "active" {
		return nil, ErrForbidden
	}

	return member, nil
}

func (s *Service) ensureCleanerSeatAvailable(ctx context.Context, companyID uint) error {
	access, err := s.repo.GetCompanySubscriptionAccess(
		ctx,
		companyID,
	)
	if err != nil {
		return err
	}

	if access == nil {
		return ErrSeatPlanNotFound
	}

	var seatsUsed int

	if access.PlanType == "duo" {
		seatsUsed, err = s.repo.CountActiveDuoSeats(
			ctx,
			companyID,
		)
	} else {
		seatsUsed, err = s.repo.CountActiveCleanerSeats(
			ctx,
			companyID,
		)
	}

	if err != nil {
		return err
	}

	if access.CleanerSeatLimit <= 0 ||
		seatsUsed >= access.CleanerSeatLimit {
		return ErrSeatLimitReached
	}

	return nil
}

func validCompanyRole(
	role string,
) bool {
	switch role {
	case "owner",
		"admin",
		"cleaner":
		return true

	default:
		return false
	}
}

// ListMine returns the companies the user belongs to.
func (s *Service) ListMine(ctx context.Context, userID uint) ([]CompanyMembership, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	memberships, err := s.repo.ListCompaniesForUser(ctx, userID)
	if err != nil {
		return nil, err
	}

	if memberships == nil {
		memberships = []CompanyMembership{}
	}

	return memberships, nil
}
