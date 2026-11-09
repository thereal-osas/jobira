package recruitment

import (
	"context"
	"errors"
	"strings"

	applicationsdomain "github.com/rodrigueghenda/jobira/internal/domain/applications"
	jobsdomain "github.com/rodrigueghenda/jobira/internal/domain/jobs"
)

var (
	ErrInvalidRecruitmentListing = errors.New("job is not a recruitment listing")
	ErrApplicationNotAccepted    = errors.New("application must be accepted")
	ErrRecruitmentMismatch       = errors.New("recruitment application and vacany do not match")
)

type RecruitmentApplicationReader interface {
	GetByID(ctx context.Context, id uint) (*applicationsdomain.Application, error)
}

type RecruitmentJobReader interface {
	GetByID(ctx context.Context, id uint) (*jobsdomain.Job, error)
}

type HireAuthoriser interface {
	CanConfirmHire(ctx context.Context, companyID uint, userID uint) error
}

type Service struct {
	applications RecruitmentApplicationReader
	jobs         RecruitmentJobReader
	authoriser   HireAuthoriser
}

func NewService(
	applications RecruitmentApplicationReader,
	jobs RecruitmentJobReader,
	authoriser HireAuthoriser,
) *Service {
	return &Service{
		applications: applications,
		jobs:         jobs,
		authoriser:   authoriser,
	}
}

func (s *Service) ValidateHire(
	ctx context.Context,
	applicationID uint,
	companyID uint,
	actorUserID uint,
	employmentType EmploymentType,
) (*HiringOutcome, error) {
	if s == nil ||
		s.applications == nil ||
		s.jobs == nil ||
		s.authoriser == nil {
		return nil, ErrInvalidOutcome
	}

	if applicationID == 0 ||
		companyID == 0 ||
		actorUserID == 0 ||
		!IsEligibleEmploymentType(string(employmentType)) {
		return nil, ErrInvalidOutcome
	}

	application, err := s.applications.GetByID(
		ctx,
		applicationID,
	)
	if err != nil {
		return nil, err
	}

	if application == nil ||
		application.ID != applicationID ||
		application.JobID == 0 ||
		application.CleanerID == 0 {
		return nil, ErrInvalidOutcome
	}

	job, err := s.jobs.GetByID(
		ctx,
		application.JobID,
	)
	if err != nil {
		return nil, err
	}

	if job == nil || job.ID != application.JobID {
		return nil, ErrRecruitmentMismatch
	}

	if job.CompanyID == nil ||
		*job.CompanyID != companyID {
		return nil, ErrRecruitmentMismatch
	}

	if !jobsdomain.IsRecruitmentListing(job.ListingType) {
		return nil, ErrInvalidRecruitmentListing
	}

	if strings.ToLower(strings.TrimSpace(application.Status)) != "accepted" {
		return nil, ErrApplicationNotAccepted
	}

	if err := s.authoriser.CanConfirmHire(
		ctx,
		companyID,
		actorUserID,
	); err != nil {
		return nil, err
	}

	outcome := &HiringOutcome{
		ApplicationID:   application.ID,
		JobID:           job.ID,
		HiringCompanyID: companyID,
		CandidateID:     application.CleanerID,
		EmploymentType:  employmentType,
		Status:          StatusPending,
	}

	if err := outcome.Validate(); err != nil {
		return nil, err
	}

	return outcome, nil
}
