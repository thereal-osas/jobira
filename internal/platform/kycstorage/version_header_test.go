package kycstorage

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func TestS3HeaderReader_ValidateDocumentVersionHeader(t *testing.T) {
	const documentID = "0123456789abcdef0123456789abcdef"

	req := UploadRequest{
		OwnerType:   "users",
		OwnerID:     5,
		ContentType: "application/pdf",
		SizeBytes:   1024,
	}

	key := "kyc/users/5/" + documentID + ".pdf"

	tests := []struct {
		name       string
		versionID  string
		objectKey  string
		body       string
		s3Err      error
		wantErr    error
		shouldCall bool
	}{
		{
			name:       "valid versioned PDF",
			versionID:  "version-123",
			objectKey:  key,
			body:       "%PDF-1.7",
			shouldCall: true,
		},
		{
			name:       "different valid version",
			versionID:  "version-456",
			objectKey:  key,
			body:       "%PDF-1.7",
			shouldCall: true,
		},
		{
			name:      "missing version",
			versionID: "",
			objectKey: key,
			wantErr:   ErrDocumentNotVerified,
		},
		{
			name:      "null version",
			versionID: "null",
			objectKey: key,
			wantErr:   ErrDocumentNotVerified,
		},
		{
			name:      "whitespace version",
			versionID: "   ",
			objectKey: key,
			wantErr:   ErrDocumentNotVerified,
		},
		{
			name:       "invalid file signature",
			versionID:  "version-123",
			objectKey:  key,
			body:       "<html>!",
			wantErr:    ErrInvalidFileSignature,
			shouldCall: true,
		},
		{
			name:       "S3 version unavailable",
			versionID:  "version-123",
			objectKey:  key,
			s3Err:      errors.New("NoSuchVersion"),
			wantErr:    ErrDocumentNotVerified,
			shouldCall: true,
		},
		{
			name:      "another user's document",
			versionID: "version-123",
			objectKey: "kyc/users/99/" + documentID + ".pdf",
			wantErr:   ErrInvalidObjectKey,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockGetObjectClient{
				err: tt.s3Err,
				output: &s3.GetObjectOutput{
					Body: io.NopCloser(
						strings.NewReader(tt.body),
					),
				},
			}

			reader, err := NewS3HeaderReader(mock, "private-kyc")
			if err != nil {
				t.Fatal(err)
			}

			err = reader.ValidateDocumentVersionHeader(
				context.Background(),
				req,
				tt.objectKey,
				tt.versionID,
			)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf(
						"expected %v, got %v",
						tt.wantErr,
						err,
					)
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if mock.called != tt.shouldCall {
				t.Fatalf(
					"expected S3 called=%v, got %v",
					tt.shouldCall,
					mock.called,
				)
			}

			if mock.called {
				if aws.ToString(mock.input.Bucket) != "private-kyc" {
					t.Fatal("incorrect S3 bucket")
				}

				if aws.ToString(mock.input.Key) != tt.objectKey {
					t.Fatal("incorrect object key")
				}

				if aws.ToString(mock.input.VersionId) !=
					strings.TrimSpace(tt.versionID) {
					t.Fatal("incorrect S3 version ID")
				}

				if aws.ToString(mock.input.Range) != "bytes=0-7" {
					t.Fatal("incorrect S3 byte range")
				}
			}
		})
	}
}
