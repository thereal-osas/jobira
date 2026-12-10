package kycstorage

import (
	"errors"
	"testing"
	"time"
)

func TestValidateUploadRecord(t *testing.T) {
	created := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
	expires := created.Add(5 * time.Minute)

	const documentID = "0123456789abcdef0123456789abcdef"

	valid := UploadRecord{
		ID:          1,
		OwnerType:   "users",
		OwnerID:     5,
		RequestedBy: 5,
		ObjectKey:   "kyc/users/5/" + documentID + ".pdf",
		ContentType: "application/pdf",
		SizeBytes:   1024,
		Status:      UploadStatusPending,
		CreatedAt:   created,
		ExpiresAt:   expires,
	}

	tests := []struct {
		name    string
		modify  func(*UploadRecord)
		wantErr bool
	}{
		{
			name: "valid pending upload",
		},
		{
			name: "valid verified upload",
			modify: func(r *UploadRecord) {
				r.Status = UploadStatusVerified
				r.VersionID = "version-123"
			},
		},
		{
			name: "valid consumed upload",
			modify: func(r *UploadRecord) {
				r.Status = UploadStatusConsumed
				r.VersionID = "version-123"
			},
		},
		{
			name: "valid company upload",
			modify: func(r *UploadRecord) {
				r.OwnerType = "companies"
				r.OwnerID = 12
				r.ObjectKey = "kyc/companies/12/" + documentID + ".pdf"
			},
		},
		{
			name: "missing record ID",
			modify: func(r *UploadRecord) {
				r.ID = 0
			},
			wantErr: true,
		},
		{
			name: "missing authenticated requester",
			modify: func(r *UploadRecord) {
				r.RequestedBy = 0
			},
			wantErr: true,
		},
		{
			name: "wrong owner namespace",
			modify: func(r *UploadRecord) {
				r.OwnerID = 99
			},
			wantErr: true,
		},
		{
			name: "unsupported content type",
			modify: func(r *UploadRecord) {
				r.ContentType = "text/html"
			},
			wantErr: true,
		},
		{
			name: "extension does not match content type",
			modify: func(r *UploadRecord) {
				r.ContentType = "image/png"
			},
			wantErr: true,
		},
		{
			name: "oversized document",
			modify: func(r *UploadRecord) {
				r.SizeBytes = MaxDocumentBytes + 1
			},
			wantErr: true,
		},
		{
			name: "pending upload already has version",
			modify: func(r *UploadRecord) {
				r.VersionID = "version-123"
			},
			wantErr: true,
		},
		{
			name: "verified upload missing version",
			modify: func(r *UploadRecord) {
				r.Status = UploadStatusVerified
			},
			wantErr: true,
		},
		{
			name: "consumed upload missing version",
			modify: func(r *UploadRecord) {
				r.Status = UploadStatusConsumed
			},
			wantErr: true,
		},
		{
			name: "null version",
			modify: func(r *UploadRecord) {
				r.Status = UploadStatusVerified
				r.VersionID = "null"
			},
			wantErr: true,
		},
		{
			name: "unknown status",
			modify: func(r *UploadRecord) {
				r.Status = "deleted"
			},
			wantErr: true,
		},
		{
			name: "missing creation time",
			modify: func(r *UploadRecord) {
				r.CreatedAt = time.Time{}
			},
			wantErr: true,
		},
		{
			name: "missing expiry time",
			modify: func(r *UploadRecord) {
				r.ExpiresAt = time.Time{}
			},
			wantErr: true,
		},
		{
			name: "expiry before creation",
			modify: func(r *UploadRecord) {
				r.ExpiresAt = created.Add(-time.Minute)
			},
			wantErr: true,
		},
		{
			name: "expiry equal to creation",
			modify: func(r *UploadRecord) {
				r.ExpiresAt = created
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			record := valid

			if tt.modify != nil {
				tt.modify(&record)
			}

			err := ValidateUploadRecord(record)

			if tt.wantErr {
				if !errors.Is(err, ErrInvalidUploadRecord) {
					t.Fatalf(
						"expected ErrInvalidUploadRecord, got %v",
						err,
					)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
