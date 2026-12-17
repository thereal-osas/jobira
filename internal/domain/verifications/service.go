package verifications

import (
	"context"
	"errors"
	"strings"
	"time"
)

type CompnayVerificationAuthorizer interface {
	CanManageCompany(ctx context.Context, companyID uint, userID uint) (bool, error)
}

type Service struct {
	repo                 Repository
	xpMilestoneAwarder   verificationXPMilestoneAwarder
	xpUserLookup         VerificationXPUserLookup
	companyAuthorizer    CompnayVerificationAuthorizer
	verifiedUploadLookup VerifiedUploadLookup
	documentLinker       DocumentLinker
}

type enhancedReviewRepository interface {
	ReviewWithEvidence(ctx context.Context, requestID uint, adminID uint, req ReviewVerificationRequest) error
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) SetCompanyVerificationAuthorizer(authorizer CompnayVerificationAuthorizer,
) {
	s.companyAuthorizer = authorizer
}

func (s *Service) Create(
	ctx context.Context,
	userID uint,
	req CreateVerificationRequest,
) (*VerificationRequest, error) {
	req.VerificationType = strings.TrimSpace(req.VerificationType)
	req.DocumentURL = strings.TrimSpace(req.DocumentURL)

	if userID == 0 || req.VerificationType == "" || req.DocumentURL == "" {
		return nil, ErrInvalidInput
	}

	if !isAllowedVerficationType(req.VerificationType) {
		return nil, ErrInvalidVerificationType
	}

	request := &VerificationRequest{
		UserID:           userID,
		VerificationType: req.VerificationType,
		DocumentURL:      req.DocumentURL,
		Status:           StatusPending,
	}

	if err := s.repo.Create(ctx, request); err != nil {
		return nil, err
	}

	return request, nil
}

func (s *Service) CreateCompanyVerification(ctx context.Context, companyID uint, submittedBy uint, req CreateVerificationRequest,
) (*VerificationRequest, error) {
	req.VerificationType = strings.TrimSpace(req.VerificationType)
	req.DocumentURL = strings.TrimSpace(req.DocumentURL)

	if companyID == 0 || submittedBy == 0 ||
		req.VerificationType == "" || req.DocumentURL == "" {
		return nil, ErrInvalidInput
	}

	if s.companyAuthorizer == nil {
		return nil, ErrForbidden
	}

	canManage, err := s.companyAuthorizer.CanManageCompany(
		ctx,
		companyID,
		submittedBy,
	)
	if err != nil {
		return nil, err
	}

	if !canManage {
		return nil, ErrForbidden
	}

	switch req.VerificationType {
	case VerificationTypeInsurance,
		VerificationTypeBusinessRegistration:
		// These credentials can being to a company.
	default:
		return nil, ErrInvalidVerificationType
	}

	request := &VerificationRequest{
		CompanyID:        &companyID,
		SubmittedBy:      &submittedBy,
		VerificationType: req.VerificationType,
		DocumentURL:      req.DocumentURL,
		Status:           StatusPending,
	}

	if err := s.repo.Create(ctx, request); err != nil {
		return nil, err
	}

	return request, nil

}

func (s *Service) GetByID(
	ctx context.Context,
	requestID uint,
	userID uint,
	role string,
) (*VerificationRequest, error) {
	if requestID == 0 || userID == 0 {
		return nil, ErrInvalidInput
	}

	request, err := s.repo.GetByID(ctx, requestID)
	if err != nil {
		return nil, err
	}

	if role != "admin" && request.UserID != userID {
		return nil, ErrForbidden
	}

	return request, nil
}

func (s *Service) ListMine(
	ctx context.Context,
	userID uint,
) ([]VerificationRequest, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	return s.repo.ListByUserID(ctx, userID)
}

func (s *Service) ListByCompanyID(ctx context.Context, companyID uint, userID uint) ([]VerificationRequest, error) {
	if companyID == 0 || userID == 0 {
		return nil, ErrInvalidInput
	}

	if s.companyAuthorizer == nil {
		return nil, ErrForbidden
	}

	canManage, err := s.companyAuthorizer.CanManageCompany(
		ctx,
		companyID,
		userID,
	)
	if err != nil {
		return nil, err
	}

	if !canManage {
		return nil, ErrForbidden
	}

	return s.repo.ListByCompanyID(ctx, companyID)
}

func (s *Service) ListAll(
	ctx context.Context,
) ([]VerificationRequest, error) {
	return s.repo.ListAll(ctx)
}

func (s *Service) ListPending(
	ctx context.Context,
) ([]VerificationRequest, error) {
	return s.repo.ListPending(ctx)
}

func (s *Service) Review(
	ctx context.Context,
	requestID uint,
	adminID uint,
	req ReviewVerificationRequest,
) (*VerificationRequest, error) {
	req.Status = strings.TrimSpace(req.Status)
	req.AdminNotes = strings.TrimSpace(req.AdminNotes)

	if requestID == 0 || adminID == 0 {
		return nil, ErrInvalidInput
	}

	if req.Status != StatusApproved && req.Status != StatusRejected {
		return nil, ErrInValidVerificationStatus
	}

	if req.Status == StatusApproved && req.ExpiresAt != nil {
		if !req.ExpiresAt.After(time.Now()) {
			return nil, ErrVerificationExpired
		}
	}

	if enhancedRepo, ok := s.repo.(enhancedReviewRepository); ok {
		if err := enhancedRepo.ReviewWithEvidence(
			ctx,
			requestID,
			adminID,
			req,
		); err != nil {
			return nil, err
		}
	} else {
		if err := s.repo.Review(
			ctx,
			requestID,
			req.Status,
			req.AdminNotes,
			adminID,
		); err != nil {
			return nil, err
		}
	}

	reviewedRequest, err := s.repo.GetByID(ctx, requestID)
	if err != nil {
		return nil, err
	}

	if req.Status == StatusApproved &&
		reviewedRequest != nil &&
		reviewedRequest.CompanyID == nil &&
		reviewedRequest.UserID != 0 {
		s.awardVerificationMilestone(ctx, reviewedRequest)
	}

	return reviewedRequest, nil
}

func (s *Service) HasCurrentVerification(
	ctx context.Context,
	userID uint,
	verificationType string,
) (bool, error) {
	if userID == 0 {
		return false, errors.New("invalid user ID")
	}

	if !isAllowedVerficationType(verificationType) {
		return false, ErrInvalidVerificationType
	}

	requests, err := s.repo.ListByUserID(ctx, userID)
	if err != nil {
		return false, err
	}

	now := time.Now()

	for _, request := range requests {
		if verificationType == "right_to_work" && request.CompanyID != nil {
			continue
		}
		if request.VerificationType != verificationType {
			continue
		}

		if request.IsCurrentlyApproved(now) {
			return true, nil
		}
	}

	return false, nil
}

func isAllowedVerficationType(verificationType string) bool {
	switch verificationType {
	case VerificationTypeID,
		VerificationTypeDBS,
		VerificationTypeInsurance,
		VerificationTypeRightToWork,
		VerificationTypeUTR:
		return true
	default:
		return false
	}
}

func isAllowedVerificationStatus(status string) bool {
	switch status {
	case StatusPending, StatusApproved, StatusRejected:
		return true
	default:
		return false
	}
}
