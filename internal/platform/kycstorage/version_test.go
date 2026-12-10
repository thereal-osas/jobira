package kycstorage

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func TestS3Inspector_ObjectVersion(t *testing.T) {
	const documentID = "0123456789abcdef0123456789abcdef"

	req := UploadRequest{
		OwnerType:   "users",
		OwnerID:     5,
		ContentType: "application/pdf",
		SizeBytes:   1024,
	}

	key := "kyc/users/5/" + documentID + ".pdf"

	tests := []struct {
		name        string
		versionID   *string
		wantErr     bool
		wantVersion string
	}{
		{
			name:        "valid version",
			versionID:   aws.String("version-123"),
			wantVersion: "version-123",
		},
		{
			name:      "missing version",
			versionID: nil,
			wantErr:   true,
		},
		{
			name:      "empty version",
			versionID: aws.String(""),
			wantErr:   true,
		},
		{
			name:      "null version",
			versionID: aws.String("null"),
			wantErr:   true,
		},
		{
			name:      "whitespace version",
			versionID: aws.String("   "),
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockHeadObjectClient{
				output: &s3.HeadObjectOutput{
					ContentLength: aws.Int64(1024),
					ContentType:   aws.String("application/pdf"),
					VersionId:     tt.versionID,
				},
			}

			inspector, err := NewS3Inspector(
				mock,
				"private-kyc",
			)
			if err != nil {
				t.Fatal(err)
			}

			result, err := inspector.InspectDocument(
				context.Background(),
				req,
				key,
			)

			if tt.wantErr {
				if !errors.Is(err, ErrDocumentNotVerified) {
					t.Fatalf(
						"expected ErrDocumentNotVerified, got %v",
						err,
					)
				}

				if result != nil {
					t.Fatal("expected nil verified object")
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if result == nil {
				t.Fatal("expected verified object")
			}

			if result.ObjectKey != key {
				t.Fatalf(
					"unexpected object key: %s",
					result.ObjectKey,
				)
			}

			if result.VersionID != tt.wantVersion {
				t.Fatalf(
					"expected version %q, got %q",
					tt.wantVersion,
					result.VersionID,
				)
			}
		})
	}
}
