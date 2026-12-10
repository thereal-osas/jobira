package kycstorage

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var ErrVerifiedUploadNotFound = errors.New("verified KYC upload not found")

func (r *SQLRepository) GetVerifiedUpload(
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
  AND status = 'verified'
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
		&record.VersionID,
		&record.Status,
		&record.ExpiresAt,
		&record.CreatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrVerifiedUploadNotFound
	}
	if err != nil {
		return nil, err
	}

	if err := ValidateUploadRecord(record); err != nil {
		return nil, err
	}

	if !record.ExpiresAt.After(time.Now()) {
		return nil, ErrVerifiedUploadNotFound
	}

	return &record, nil
}
