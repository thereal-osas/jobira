package kycstorage

import (
	"errors"
	"testing"
)

func TestAllowedDocumentExtension(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		want        string
		wantErr     bool
	}{
		{"PDF", "application/pdf", ".pdf", false},
		{"JPEG", "image/jpeg", ".jpg", false},
		{"PNG", "image/png", ".png", false},
		{"uppercase PDF", "APPLICATION/PDF", ".pdf", false},
		{"trimmed JPEG", " image/jpeg ", ".jpg", false},
		{"SVG rejected", "image/svg+xml", "", true},
		{"HTML rejected", "text/html", "", true},
		{"executable rejected", "application/x-msdownload", "", true},
		{"empty rejected", "", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := AllowedDocumentExtension(tt.contentType)

			if tt.wantErr {
				if !errors.Is(err, ErrInvalidDocument) {
					t.Fatalf("expected ErrInvalidDocument, got %v", err)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got != tt.want {
				t.Fatalf("expected %q, got %q", tt.want, got)
			}
		})
	}
}

func TestValidateUploadRequest(t *testing.T) {
	tests := []struct {
		name    string
		request UploadRequest
		wantErr bool
	}{
		{
			name: "valid user PDF",
			request: UploadRequest{
				OwnerType:   "users",
				OwnerID:     5,
				ContentType: "application/pdf",
				SizeBytes:   1024,
			},
		},
		{
			name: "valid company PNG",
			request: UploadRequest{
				OwnerType:   "companies",
				OwnerID:     12,
				ContentType: "image/png",
				SizeBytes:   2048,
			},
		},
		{
			name: "maximum allowed size",
			request: UploadRequest{
				OwnerType:   "users",
				OwnerID:     5,
				ContentType: "application/pdf",
				SizeBytes:   MaxDocumentBytes,
			},
		},
		{
			name: "zero owner ID",
			request: UploadRequest{
				OwnerType:   "users",
				OwnerID:     0,
				ContentType: "application/pdf",
				SizeBytes:   1024,
			},
			wantErr: true,
		},
		{
			name: "invalid owner type",
			request: UploadRequest{
				OwnerType:   "admins",
				OwnerID:     5,
				ContentType: "application/pdf",
				SizeBytes:   1024,
			},
			wantErr: true,
		},
		{
			name: "empty file",
			request: UploadRequest{
				OwnerType:   "users",
				OwnerID:     5,
				ContentType: "application/pdf",
				SizeBytes:   0,
			},
			wantErr: true,
		},
		{
			name: "negative file size",
			request: UploadRequest{
				OwnerType:   "users",
				OwnerID:     5,
				ContentType: "application/pdf",
				SizeBytes:   -1,
			},
			wantErr: true,
		},
		{
			name: "file too large",
			request: UploadRequest{
				OwnerType:   "users",
				OwnerID:     5,
				ContentType: "application/pdf",
				SizeBytes:   MaxDocumentBytes + 1,
			},
			wantErr: true,
		},
		{
			name: "unsupported file type",
			request: UploadRequest{
				OwnerType:   "companies",
				OwnerID:     12,
				ContentType: "image/svg+xml",
				SizeBytes:   1024,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateUploadRequest(tt.request)

			if tt.wantErr {
				if !errors.Is(err, ErrInvalidDocument) {
					t.Fatalf("expected ErrInvalidDocument, got %v", err)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
