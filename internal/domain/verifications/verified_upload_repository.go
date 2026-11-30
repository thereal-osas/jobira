package verifications

import (
	"context"
)

type VerifiedUploadReference struct {
	UploadID  uint
	OwnerType string
	OwnerID   uint
	ObjectKey string
	VersionID string
}

type VerifiedUploadRepository interface {
	CreateWithVerifiedUpload(
		ctx context.Context,
		request *VerificationRequest,
		upload VerifiedUploadReference,
	) error
}
