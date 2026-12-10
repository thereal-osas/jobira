package recruitment

import (
	"context"
	"errors"
	"strings"

	companyaccounts "github.com/rodrigueghenda/jobira/internal/domain/companyaccounts"
)

var (
	ErrHiringForbidden = errors.New("not authorised to confirm recruitment hire")
	ErrCompanyNotFound = errors.New("hiring company not found")
)

type CompanyAuthorisationRepository interface {
	GetByID(ctx context.Context, companyID uint) (*companyaccounts.Company, error)
	GetMember(ctx context.Context, companyID uint, userID uint) (*companyaccounts.CompanyMember, error)
}

type HiringAuthoriser struct {
	companies CompanyAuthorisationRepository
}

func NewHiringAuthoriser(companies CompanyAuthorisationRepository,
) *HiringAuthoriser {
	return &HiringAuthoriser{
		companies: companies,
	}
}

func (a *HiringAuthoriser) CanConfirmHire(ctx context.Context, companyID uint, userID uint) error {
	if companyID == 0 || userID == 0 {
		return ErrHiringForbidden
	}

	if a == nil || a.companies == nil {
		return ErrHiringForbidden
	}

	company, err := a.companies.GetByID(ctx, companyID)
	if err != nil {
		return err
	}

	if company == nil {
		return ErrCompanyNotFound
	}

	if company.ID != companyID {
		return ErrHiringForbidden
	}

	if company.OwnerID == userID {
		return nil
	}

	member, err := a.companies.GetMember(
		ctx,
		companyID,
		userID,
	)
	if err != nil {
		return err
	}

	if member == nil {
		return ErrHiringForbidden
	}

	if member.CompanyID != companyID ||
		member.UserID != userID {
		return ErrHiringForbidden
	}

	role := strings.ToLower(strings.TrimSpace(member.Role))
	status := strings.ToLower(strings.TrimSpace(member.Status))

	if status != "active" {
		return ErrHiringForbidden
	}

	if role != "owner" && role != "admin" {
		return ErrHiringForbidden
	}

	return nil
}
