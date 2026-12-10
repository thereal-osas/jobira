package kycstorage

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) CreatePending(
	ctx context.Context,
	record *UploadRecord,
) error {
	if r == nil || r.db == nil || record == nil {
		return ErrInvalidUploadRecord
	}

	if record.ID != 0 ||
		record.RequestedBy == 0 ||
		record.Status != UploadStatusPending ||
		record.VersionID != "" {
		return ErrInvalidUploadRecord
	}

	request := UploadRequest{
		OwnerType:   record.OwnerType,
		OwnerID:     record.OwnerID,
		ContentType: record.ContentType,
		SizeBytes:   record.SizeBytes,
	}

	if err := ValidateUploadRequest(request); err != nil {
		return errors.Join(ErrInvalidUploadRecord, err)
	}

	if err := ValidateObjectKey(
		record.OwnerType,
		record.OwnerID,
		record.ObjectKey,
	); err != nil {
		return errors.Join(ErrInvalidUploadRecord, err)
	}

	extension, err := AllowedDocumentExtension(record.ContentType)
	if err != nil || !strings.HasSuffix(record.ObjectKey, extension) {
		return ErrInvalidUploadRecord
	}

	if record.ExpiresAt.IsZero() ||
		!record.ExpiresAt.After(time.Now()) {
		return ErrInvalidUploadRecord
	}

	var userID any
	var companyID any

	switch record.OwnerType {
	case "users":
		if record.RequestedBy != record.OwnerID {
			return ErrInvalidUploadRecord
		}
		userID = record.OwnerID

	case "companies":
		companyID = record.OwnerID

	default:
		return ErrInvalidUploadRecord
	}

	return r.db.QueryRowContext(
		ctx,
		`INSERT INTO public.kyc_uploads (
            owner_type,
            owner_id,
            user_id,
            company_id,
            requested_by,
            object_key,
            content_type,
            size_bytes,
            status,
            expires_at
        )
        VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
        RETURNING id, created_at`,
		record.OwnerType,
		record.OwnerID,
		userID,
		companyID,
		record.RequestedBy,
		record.ObjectKey,
		record.ContentType,
		record.SizeBytes,
		UploadStatusPending,
		record.ExpiresAt,
	).Scan(&record.ID, &record.CreatedAt)
}

var ErrUploadTransition = errors.New("KYC upload transition rejected")

func (r *SQLRepository) MarkVerified(
	ctx context.Context,
	recordID uint,
	ownerType string,
	ownerID uint,
	requestedBy uint,
	objectKey string,
	versionID string,
) error {
	if r == nil || r.db == nil ||
		recordID == 0 ||
		ownerID == 0 ||
		requestedBy == 0 ||
		(ownerType != "users" && ownerType != "companies") {
		return ErrInvalidUploadRecord
	}

	if err := ValidateObjectKey(ownerType, ownerID, objectKey); err != nil {
		return errors.Join(ErrInvalidUploadRecord, err)
	}

	versionID = strings.TrimSpace(versionID)
	if versionID == "" || versionID == "null" {
		return ErrInvalidUploadRecord
	}

	result, err := r.db.ExecContext(
		ctx,
		`UPDATE public.kyc_uploads
         SET status = 'verified',
             version_id = $6,
             updated_at = NOW()
         WHERE id = $1
           AND owner_type = $2
           AND owner_id = $3
           AND requested_by = $4
           AND object_key = $5
           AND status = 'pending'
           AND version_id IS NULL
           AND expires_at > NOW()`,
		recordID,
		ownerType,
		ownerID,
		requestedBy,
		objectKey,
		versionID,
	)
	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected != 1 {
		return ErrUploadTransition
	}

	return nil
}

func (r *SQLRepository) MarkConsumed(
	ctx context.Context,
	recordID uint,
	ownerType string,
	ownerID uint,
	objectKey string,
	versionID string,
) error {
	if r == nil || r.db == nil ||
		recordID == 0 ||
		ownerID == 0 ||
		(ownerType != "users" && ownerType != "companies") {
		return ErrInvalidUploadRecord
	}

	if err := ValidateObjectKey(ownerType, ownerID, objectKey); err != nil {
		return errors.Join(ErrInvalidUploadRecord, err)
	}

	versionID = strings.TrimSpace(versionID)
	if versionID == "" || versionID == "null" {
		return ErrInvalidUploadRecord
	}

	result, err := r.db.ExecContext(
		ctx,
		`UPDATE public.kyc_uploads
         SET status = 'consumed',
             updated_at = NOW()
         WHERE id = $1
           AND owner_type = $2
           AND owner_id = $3
           AND object_key = $4
           AND version_id = $5
           AND status = 'verified'
           AND expires_at > NOW()`,
		recordID,
		ownerType,
		ownerID,
		objectKey,
		versionID,
	)
	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected != 1 {
		return ErrUploadTransition
	}

	return nil
}
