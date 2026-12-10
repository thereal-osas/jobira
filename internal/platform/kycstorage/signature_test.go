package kycstorage

import (
	"errors"
	"testing"
)

func TestValidateFileSignature(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		header      []byte
		wantErr     error
	}{
		{
			name:        "valid PDF",
			contentType: "application/pdf",
			header:      []byte("%PDF-1.7"),
		},
		{
			name:        "valid JPEG",
			contentType: "image/jpeg",
			header:      []byte{0xFF, 0xD8, 0xFF, 0xE0},
		},
		{
			name:        "valid PNG",
			contentType: "image/png",
			header: []byte{
				0x89, 0x50, 0x4E, 0x47,
				0x0D, 0x0A, 0x1A, 0x0A,
			},
		},
		{
			name:        "uppercase content type",
			contentType: "APPLICATION/PDF",
			header:      []byte("%PDF-1.7"),
		},
		{
			name:        "disguised executable",
			contentType: "application/pdf",
			header:      []byte("MZ executable"),
			wantErr:     ErrInvalidFileSignature,
		},
		{
			name:        "HTML disguised as PDF",
			contentType: "application/pdf",
			header:      []byte("<html>"),
			wantErr:     ErrInvalidFileSignature,
		},
		{
			name:        "PNG disguised as JPEG",
			contentType: "image/jpeg",
			header: []byte{
				0x89, 0x50, 0x4E, 0x47,
				0x0D, 0x0A, 0x1A, 0x0A,
			},
			wantErr: ErrInvalidFileSignature,
		},
		{
			name:        "truncated PDF",
			contentType: "application/pdf",
			header:      []byte("%PDF"),
			wantErr:     ErrInvalidFileSignature,
		},
		{
			name:        "truncated JPEG",
			contentType: "image/jpeg",
			header:      []byte{0xFF, 0xD8},
			wantErr:     ErrInvalidFileSignature,
		},
		{
			name:        "truncated PNG",
			contentType: "image/png",
			header:      []byte{0x89, 0x50, 0x4E},
			wantErr:     ErrInvalidFileSignature,
		},
		{
			name:        "empty header",
			contentType: "application/pdf",
			header:      nil,
			wantErr:     ErrInvalidFileSignature,
		},
		{
			name:        "unsupported content type",
			contentType: "text/html",
			header:      []byte("<html>"),
			wantErr:     ErrInvalidDocument,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateFileSignature(
				tt.contentType,
				tt.header,
			)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf(
						"expected %v, got %v",
						tt.wantErr,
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
