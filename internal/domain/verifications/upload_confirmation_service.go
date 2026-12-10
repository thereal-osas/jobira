package verifications

import (
	"context"
	"errors"

	"github.com/rodrigueghenda/jobira/internal/platform/kycstorage"
)

type KYCPendingUploadLookup interface {
	GetPendingUpload(
		ctx context.Context,
		uploadID uint,
		ownerType string,
		ownerID uint,
		requestedBy uint,
	) (*kycstorage.UploadRecord, error)
}

type KYCDocumentVerifier interface {
	Verify(
		ctx context.Context,
		req kycstorage.UploadRequest,
		objectKey string,
	) (*kycstorage.VerifiedObject, error)
}

type KYCUploadVerificationWriter interface {
	MarkVerified(
		ctx context.Context,
		recordID uint,
		ownerType string,
		ownerID uint,
		requestedBy uint,
		objectKey string,
		versionID string,
	) error
}
type KYCUploadConfirmationService struct {
	lookup            KYCPendingUploadLookup
	verifier          KYCDocumentVerifier
	writer            KYCUploadVerificationWriter
	companyAuthorizer CompnayVerificationAuthorizer
}

func NewKYCUploadConfirmationService(
	lookup KYCPendingUploadLookup,
	verifier KYCDocumentVerifier,
	writer KYCUploadVerificationWriter,
	authorizer CompnayVerificationAuthorizer,
) *KYCUploadConfirmationService {
	return &KYCUploadConfirmationService{
		lookup:            lookup,
		verifier:          verifier,
		writer:            writer,
		companyAuthorizer: authorizer,
	}
}

func (s *KYCUploadConfirmationService) ConfirmMine(
	ctx context.Context,
	userID uint,
	uploadID uint,
) error {
	if userID == 0 || uploadID == 0 {
		return ErrInvalidInput
	}

	return s.confirm(ctx, "users", userID, userID, uploadID)
}

func (s *KYCUploadConfirmationService) ConfirmForCompany(
	ctx context.Context,
	companyID uint,
	submittedBy uint,
	uploadID uint,
) error {
	if companyID == 0 || submittedBy == 0 || uploadID == 0 {
		return ErrInvalidInput
	}

	if s == nil || s.companyAuthorizer == nil {
		return ErrForbidden
	}

	allowed, err := s.companyAuthorizer.CanManageCompany(
		ctx, companyID, submittedBy,
	)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrForbidden
	}

	return s.confirm(
		ctx,
		"companies",
		companyID,
		submittedBy,
		uploadID,
	)
}

func (s *KYCUploadConfirmationService) confirm(
	ctx context.Context,
	ownerType string,
	ownerID uint,
	requestedBy uint,
	uploadID uint,
) error {
	if s == nil ||
		s.lookup == nil ||
		s.verifier == nil ||
		s.writer == nil {
		return ErrKYCUploadNotConfigured
	}

	record, err := s.lookup.GetPendingUpload(
		ctx,
		uploadID,
		ownerType,
		ownerID,
		requestedBy,
	)
	if err != nil {
		return err
	}
	if record == nil {
		return kycstorage.ErrPendingUploadNotFound
	}

	// Never trust upload metadata supplied by the browser.
	if record.ID != uploadID ||
		record.OwnerType != ownerType ||
		record.OwnerID != ownerID ||
		record.RequestedBy != requestedBy ||
		record.Status != kycstorage.UploadStatusPending {
		return kycstorage.ErrInvalidUploadRecord
	}

	if err := kycstorage.ValidateUploadRecord(*record); err != nil {
		return err
	}

	req := kycstorage.UploadRequest{
		OwnerType:   record.OwnerType,
		OwnerID:     record.OwnerID,
		ContentType: record.ContentType,
		SizeBytes:   record.SizeBytes,
	}

	verified, err := s.verifier.Verify(
		ctx,
		req,
		record.ObjectKey,
	)
	if err != nil {
		return err
	}

	if verified == nil ||
		verified.ObjectKey != record.ObjectKey ||
		verified.VersionID == "" ||
		verified.VersionID == "null" {
		return kycstorage.ErrDocumentNotVerified
	}

	if err := s.writer.MarkVerified(
		ctx,
		record.ID,
		record.OwnerType,
		record.OwnerID,
		record.RequestedBy,
		record.ObjectKey,
		verified.VersionID,
	); err != nil {
		if errors.Is(err, kycstorage.ErrUploadTransition) {
			return err
		}
		return err
	}

	return nil
}
