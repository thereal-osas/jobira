package verifications

import (
	"context"
	"strings"
)

func (s *Service) CreateWithVerifiedUpload(
	ctx context.Context,
	userID uint,
	verificationType string,
	upload VerifiedUploadReference,
) (*VerificationRequest, error) {
	verificationType = strings.TrimSpace(verificationType)

	if userID == 0 || verificationType == "" ||
		upload.UploadID == 0 ||
		upload.OwnerType != "users" ||
		upload.OwnerID != userID ||
		strings.TrimSpace(upload.ObjectKey) == "" ||
		strings.TrimSpace(upload.VersionID) == "" {
		return nil, ErrInvalidInput
	}

	if !isAllowedVerficationType(verificationType) ||
		verificationType == VerificationTypeBusinessRegistration {
		return nil, ErrInvalidVerificationType
	}

	secureRepo, ok := s.repo.(VerifiedUploadRepository)
	if !ok {
		return nil, ErrForbidden
	}

	request := &VerificationRequest{
		UserID:           userID,
		VerificationType: verificationType,
		Status:           StatusPending,
	}

	if err := secureRepo.CreateWithVerifiedUpload(ctx, request, upload); err != nil {
		return nil, err
	}

	request.DocumentURL = ""
	return request, nil
}

func (s *Service) CreateCompanyWithVerifiedUpload(
	ctx context.Context,
	companyID uint,
	submittedBy uint,
	verificationType string,
	upload VerifiedUploadReference,
) (*VerificationRequest, error) {
	verificationType = strings.TrimSpace(verificationType)

	if companyID == 0 || submittedBy == 0 ||
		verificationType == "" ||
		upload.UploadID == 0 ||
		upload.OwnerType != "companies" ||
		upload.OwnerID != companyID ||
		strings.TrimSpace(upload.ObjectKey) == "" ||
		strings.TrimSpace(upload.VersionID) == "" {
		return nil, ErrInvalidInput
	}

	switch verificationType {
	case VerificationTypeInsurance, VerificationTypeBusinessRegistration:
	default:
		return nil, ErrInvalidVerificationType
	}

	if s.companyAuthorizer == nil {
		return nil, ErrForbidden
	}

	allowed, err := s.companyAuthorizer.CanManageCompany(
		ctx, companyID, submittedBy,
	)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ErrForbidden
	}

	secureRepo, ok := s.repo.(VerifiedUploadRepository)
	if !ok {
		return nil, ErrForbidden
	}

	request := &VerificationRequest{
		CompanyID:        &companyID,
		SubmittedBy:      &submittedBy,
		VerificationType: verificationType,
		Status:           StatusPending,
	}

	if err := secureRepo.CreateWithVerifiedUpload(ctx, request, upload); err != nil {
		return nil, err
	}

	request.DocumentURL = ""
	return request, nil
}
