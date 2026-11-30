package verifications

import (
	"context"
	"errors"

	"github.com/rodrigueghenda/jobira/internal/platform/kycstorage"
)

type VerifiedUploadLookup interface {
	GetVerifiedUpload(
		ctx context.Context,
		uploadID uint,
		ownerType string,
		ownerID uint,
		requestedBy uint,
	) (*kycstorage.UploadRecord, error)
}

var ErrSecureUploadNotConfigured = errors.New("secure verification upload not configured")

func (s *Service) SetVerifiedUploadLookup(lookup VerifiedUploadLookup) {
	s.verifiedUploadLookup = lookup
}

func (s *Service) CreateFromUploadID(
	ctx context.Context,
	userID uint,
	verificationType string,
	uploadID uint,
) (*VerificationRequest, error) {
	if userID == 0 || uploadID == 0 {
		return nil, ErrInvalidInput
	}
	if s.verifiedUploadLookup == nil {
		return nil, ErrSecureUploadNotConfigured
	}

	record, err := s.verifiedUploadLookup.GetVerifiedUpload(
		ctx, uploadID, "users", userID, userID,
	)
	if err != nil {
		return nil, err
	}

	return s.CreateWithVerifiedUpload(
		ctx,
		userID,
		verificationType,
		VerifiedUploadReference{
			UploadID:  record.ID,
			OwnerType: record.OwnerType,
			OwnerID:   record.OwnerID,
			ObjectKey: record.ObjectKey,
			VersionID: record.VersionID,
		},
	)
}

func (s *Service) CreateCompanyFromUploadID(
	ctx context.Context,
	companyID uint,
	submittedBy uint,
	verificationType string,
	uploadID uint,
) (*VerificationRequest, error) {
	if companyID == 0 || submittedBy == 0 || uploadID == 0 {
		return nil, ErrInvalidInput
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

	if s.verifiedUploadLookup == nil {
		return nil, ErrSecureUploadNotConfigured
	}

	record, err := s.verifiedUploadLookup.GetVerifiedUpload(
		ctx, uploadID, "companies", companyID, submittedBy,
	)
	if err != nil {
		return nil, err
	}

	return s.CreateCompanyWithVerifiedUpload(
		ctx,
		companyID,
		submittedBy,
		verificationType,
		VerifiedUploadReference{
			UploadID:  record.ID,
			OwnerType: record.OwnerType,
			OwnerID:   record.OwnerID,
			ObjectKey: record.ObjectKey,
			VersionID: record.VersionID,
		},
	)
}
