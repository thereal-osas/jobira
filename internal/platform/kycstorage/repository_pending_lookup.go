package kycstorage

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var ErrPendingUploadNotFound = errors.New("pending KYC upload not found")

func (r *SQLRepository) GetPendingUpload(
	ctx context.Context,
	uploadID uint,
	ownerType string,
	ownerID uint,
	requestedBy uint,
) (*UploadRecord, error) {
	if r == nil || r.db == nil ||
		uploadID == 0 || ownerID == 0 || requestedBy == 0 ||
		(ownerType != "users" && ownerType != "companies") {
		return nil, ErrInvalidUploadRecord
	}

	var record UploadRecord
	var versionID sql.NullString

	err := r.db.QueryRowContext(ctx, `
SELECT
id,
owner_type,
owner_id,
requested_by,
object_key,
content_type,
size_bytes,
version_id,
status,
expires_at,
created_at
FROM public.kyc_uploads
WHERE id = $1
  AND owner_type = $2
  AND owner_id = $3
  AND requested_by = $4
  AND status = 'pending'
  AND version_id IS NULL
  AND expires_at > NOW()
`,
		uploadID,
		ownerType,
		ownerID,
		requestedBy,
	).Scan(
		&record.ID,
		&record.OwnerType,
		&record.OwnerID,
		&record.RequestedBy,
		&record.ObjectKey,
		&record.ContentType,
		&record.SizeBytes,
		&versionID,
		&record.Status,
		&record.ExpiresAt,
		&record.CreatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPendingUploadNotFound
	}
	if err != nil {
		return nil, err
	}

	if versionID.Valid {
		return nil, ErrInvalidUploadRecord
	}

	if err := ValidateUploadRecord(record); err != nil {
		return nil, err
	}

	if !record.ExpiresAt.After(time.Now()) {
		return nil, ErrPendingUploadNotFound
	}

	return &record, nil
}
