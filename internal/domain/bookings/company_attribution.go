package bookings

import (
	"context"

	companyaccounts "github.com/rodrigueghenda/jobira/internal/domain/companyaccounts"
	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
)

type CompanyAttributionAdapter struct {
	jobs      jobs.Repository
	companies companyaccounts.Repository
}

func NewCompanyAttributionAdapter(
	jobRepo jobs.Repository,
	companyRepo companyaccounts.Repository,
) *CompanyAttributionAdapter {
	return &CompanyAttributionAdapter{
		jobs:      jobRepo,
		companies: companyRepo,
	}
}

var _ BookingCompanyAttribution = (*CompanyAttributionAdapter)(nil)

func (a *CompanyAttributionAdapter) GetHiringCompanyID(
	ctx context.Context,
	jobID uint,
	clientID uint,
) (*uint, error) {
	if jobID == 0 || clientID == 0 {
		return nil, ErrInvalidInput
	}

	job, err := a.jobs.GetByID(ctx, jobID)
	if err != nil {
		return nil, err
	}

	if job == nil {
		return nil, ErrInvalidInput
	}

	if job.ClientID != clientID {
		return nil, ErrForbidden
	}

	if job.CompanyID == nil {
		return nil, nil
	}

	if *job.CompanyID == 0 {
		return nil, ErrInvalidInput
	}

	companyID := *job.CompanyID
	return &companyID, nil
}

func (a *CompanyAttributionAdapter) ValidateProviderCompany(
	ctx context.Context,
	companyID uint,
	cleanerID uint,
) error {
	if companyID == 0 || cleanerID == 0 {
		return ErrInvalidInput
	}

	company, err := a.companies.GetByID(ctx, companyID)
	if err != nil {
		return err
	}

	if company == nil {
		return ErrInvalidInput
	}

	// Company owners can provide cleaning services
	// through their own company.
	if company.OwnerID == cleanerID {
		return nil
	}

	member, err := a.companies.GetMember(
		ctx,
		companyID,
		cleanerID,
	)
	if err != nil {
		return err
	}

	if member == nil || member.UserID != cleanerID {
		return ErrForbidden
	}

	if member.CompanyID != companyID {
		return ErrForbidden
	}

	if member.Status != "active" {
		return ErrForbidden
	}

	return nil
}
