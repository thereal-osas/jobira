package verifications

import (
	"context"
	"errors"
	"strings"
	"time"
)

var ErrVerifiedUploadUnavailable = errors.New("verified KYC upload unavailable")

func (r *SQLRepository) CreateWithVerifiedUpload(
	ctx context.Context,
	request *VerificationRequest,
	upload VerifiedUploadReference,
) error {
	if r == nil || r.db == nil || request == nil ||
		request.ID != 0 || request.Status != StatusPending ||
		request.VerificationType == "" ||
		upload.UploadID == 0 || upload.OwnerID == 0 ||
		upload.ObjectKey == "" ||
		strings.TrimSpace(upload.VersionID) == "" ||
		strings.TrimSpace(upload.VersionID) == "null" {
		return ErrInvalidInput
	}

	var userID any
	var companyID any
	var submittedBy uint

	switch upload.OwnerType {
	case "users":
		if request.CompanyID != nil ||
			request.UserID != upload.OwnerID {
			return ErrInvalidInput
		}

		userID = request.UserID
		submittedBy = request.UserID

	case "companies":
		if request.CompanyID == nil ||
			*request.CompanyID != upload.OwnerID ||
			request.UserID != 0 ||
			request.SubmittedBy == nil ||
			*request.SubmittedBy == 0 {
			return ErrInvalidInput
		}

		companyID = *request.CompanyID
		submittedBy = *request.SubmittedBy

	default:
		return ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
        UPDATE public.kyc_uploads
        SET status = 'consumed',
            updated_at = NOW()
        WHERE id = $1
          AND owner_type = $2
          AND owner_id = $3
          AND requested_by = $4
          AND object_key = $5
          AND version_id = $6
          AND status = 'verified'
          AND expires_at > NOW()
    `,
		upload.UploadID,
		upload.OwnerType,
		upload.OwnerID,
		submittedBy,
		upload.ObjectKey,
		upload.VersionID,
	)
	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrVerifiedUploadUnavailable
	}

	now := time.Now()

	var id uint
	var createdAt time.Time
	var updatedAt time.Time

	err = tx.QueryRowContext(ctx, `
        INSERT INTO public.verification_requests (
            user_id,
            company_id,
            submitted_by,
            verification_type,
            document_url,
            status,
            kyc_upload_id,
            created_at,
            updated_at
        )
        VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
        RETURNING id, created_at, updated_at
    `,
		userID,
		companyID,
		submittedBy,
		request.VerificationType,
		"",
		StatusPending,
		upload.UploadID,
		now,
	).Scan(&id, &createdAt, &updatedAt)
	if err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	request.ID = id
	request.CreatedAt = createdAt
	request.UpdatedAt = updatedAt
	request.DocumentURL = ""
	request.SubmittedBy = &submittedBy

	return nil
}

var _ VerifiedUploadRepository = (*SQLRepository)(nil)
