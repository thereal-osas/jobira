package kycstorage

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type mockHeadObjectClient struct {
	input  *s3.HeadObjectInput
	output *s3.HeadObjectOutput
	err    error
	called bool
}

func (m *mockHeadObjectClient) HeadObject(
	ctx context.Context,
	input *s3.HeadObjectInput,
	opts ...func(*s3.Options),
) (*s3.HeadObjectOutput, error) {
	m.called = true
	m.input = input
	return m.output, m.err
}

func TestNewS3Inspector_InvalidConfiguration(t *testing.T) {
	tests := []struct {
		name   string
		client HeadObjectClient
		bucket string
	}{
		{"missing client", nil, "private-kyc"},
		{"empty bucket", &mockHeadObjectClient{}, ""},
		{"whitespace bucket", &mockHeadObjectClient{}, "   "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inspector, err := NewS3Inspector(tt.client, tt.bucket)

			if !errors.Is(err, ErrNotConfigured) {
				t.Fatalf("expected ErrNotConfigured, got %v", err)
			}
			if inspector != nil {
				t.Fatal("expected nil inspector")
			}
		})
	}
}

func TestS3Inspector_VerifyDocument(t *testing.T) {
	const documentID = "0123456789abcdef0123456789abcdef"

	validKey := "kyc/users/5/" + documentID + ".pdf"

	validRequest := UploadRequest{
		OwnerType:   "users",
		OwnerID:     5,
		ContentType: "application/pdf",
		SizeBytes:   1024,
	}

	tests := []struct {
		name       string
		request    UploadRequest
		key        string
		output     *s3.HeadObjectOutput
		headErr    error
		wantErr    error
		shouldCall bool
	}{
		{
			name:    "valid document",
			request: validRequest,
			key:     validKey,
			output: &s3.HeadObjectOutput{
				ContentLength: aws.Int64(1024),
				ContentType:   aws.String("application/pdf"),
				VersionId:     aws.String("version-123"),
			},
			shouldCall: true,
		},
		{
			name:       "document missing",
			request:    validRequest,
			key:        validKey,
			headErr:    errors.New("NoSuchKey"),
			wantErr:    ErrDocumentNotVerified,
			shouldCall: true,
		},
		{
			name:       "nil S3 response",
			request:    validRequest,
			key:        validKey,
			wantErr:    ErrDocumentNotVerified,
			shouldCall: true,
		},
		{
			name:    "incorrect file size",
			request: validRequest,
			key:     validKey,
			output: &s3.HeadObjectOutput{
				ContentLength: aws.Int64(2048),
				ContentType:   aws.String("application/pdf"),
				VersionId:     aws.String("version-123"),
			},
			wantErr:    ErrDocumentNotVerified,
			shouldCall: true,
		},
		{
			name:    "empty uploaded document",
			request: validRequest,
			key:     validKey,
			output: &s3.HeadObjectOutput{
				ContentLength: aws.Int64(0),
				ContentType:   aws.String("application/pdf"),
				VersionId:     aws.String("version-123"),
			},
			wantErr:    ErrDocumentNotVerified,
			shouldCall: true,
		},
		{
			name:    "missing content length",
			request: validRequest,
			key:     validKey,
			output: &s3.HeadObjectOutput{
				ContentType: aws.String("application/pdf"),
			},
			wantErr:    ErrDocumentNotVerified,
			shouldCall: true,
		},
		{
			name:    "incorrect content type",
			request: validRequest,
			key:     validKey,
			output: &s3.HeadObjectOutput{
				ContentLength: aws.Int64(1024),
				ContentType:   aws.String("text/html"),
				VersionId:     aws.String("version-123"),
			},
			wantErr:    ErrDocumentNotVerified,
			shouldCall: true,
		},
		{
			name:    "missing content type",
			request: validRequest,
			key:     validKey,
			output: &s3.HeadObjectOutput{
				ContentLength: aws.Int64(1024),
			},
			wantErr:    ErrDocumentNotVerified,
			shouldCall: true,
		},
		{
			name:    "another user's document",
			request: validRequest,
			key:     "kyc/users/99/" + documentID + ".pdf",
			wantErr: ErrInvalidObjectKey,
		},
		{
			name:    "company document used as personal document",
			request: validRequest,
			key:     "kyc/companies/5/" + documentID + ".pdf",
			wantErr: ErrInvalidObjectKey,
		},
		{
			name: "invalid upload request",
			request: UploadRequest{
				OwnerType:   "users",
				OwnerID:     5,
				ContentType: "text/html",
				SizeBytes:   1024,
			},
			key:     validKey,
			wantErr: ErrInvalidDocument,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockHeadObjectClient{
				output: tt.output,
				err:    tt.headErr,
			}

			inspector, err := NewS3Inspector(mock, " private-kyc ")
			if err != nil {
				t.Fatal(err)
			}

			err = inspector.VerifyDocument(
				context.Background(),
				tt.request,
				tt.key,
			)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("expected %v, got %v", tt.wantErr, err)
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
				if aws.ToString(mock.input.Key) != tt.key {
					t.Fatal("incorrect S3 object key")
				}
			}
		})
	}
}
