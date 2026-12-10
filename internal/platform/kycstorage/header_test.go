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

type mockGetObjectClient struct {
	input  *s3.GetObjectInput
	output *s3.GetObjectOutput
	err    error
	called bool
}

func (m *mockGetObjectClient) GetObject(
	ctx context.Context,
	input *s3.GetObjectInput,
	opts ...func(*s3.Options),
) (*s3.GetObjectOutput, error) {
	m.called = true
	m.input = input
	return m.output, m.err
}

func TestNewS3HeaderReader_InvalidConfiguration(t *testing.T) {
	tests := []struct {
		name   string
		client GetObjectClient
		bucket string
	}{
		{"missing client", nil, "private-kyc"},
		{"empty bucket", &mockGetObjectClient{}, ""},
		{"whitespace bucket", &mockGetObjectClient{}, "   "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader, err := NewS3HeaderReader(tt.client, tt.bucket)

			if !errors.Is(err, ErrNotConfigured) {
				t.Fatalf("expected ErrNotConfigured, got %v", err)
			}

			if reader != nil {
				t.Fatal("expected nil reader")
			}
		})
	}
}

func TestS3HeaderReader_ValidateDocumentHeader(t *testing.T) {
	const documentID = "0123456789abcdef0123456789abcdef"

	validRequest := UploadRequest{
		OwnerType:   "users",
		OwnerID:     5,
		ContentType: "application/pdf",
		SizeBytes:   1024,
	}

	validKey := "kyc/users/5/" + documentID + ".pdf"

	tests := []struct {
		name       string
		request    UploadRequest
		key        string
		body       string
		headErr    error
		nilOutput  bool
		nilBody    bool
		wantErr    error
		shouldCall bool
	}{
		{
			name:       "valid PDF header",
			request:    validRequest,
			key:        validKey,
			body:       "%PDF-1.7",
			shouldCall: true,
		},
		{
			name: "valid PNG header",
			request: UploadRequest{
				OwnerType:   "companies",
				OwnerID:     12,
				ContentType: "image/png",
				SizeBytes:   2048,
			},
			key: "kyc/companies/12/" + documentID + ".png",
			body: string([]byte{
				0x89, 0x50, 0x4E, 0x47,
				0x0D, 0x0A, 0x1A, 0x0A,
			}),
			shouldCall: true,
		},
		{
			name:       "HTML disguised as PDF",
			request:    validRequest,
			key:        validKey,
			body:       "<html>!",
			wantErr:    ErrInvalidFileSignature,
			shouldCall: true,
		},
		{
			name:       "truncated PDF",
			request:    validRequest,
			key:        validKey,
			body:       "%PDF",
			wantErr:    ErrInvalidFileSignature,
			shouldCall: true,
		},
		{
			name:       "S3 read failure",
			request:    validRequest,
			key:        validKey,
			headErr:    errors.New("AccessDenied"),
			wantErr:    ErrDocumentNotVerified,
			shouldCall: true,
		},
		{
			name:       "nil S3 response",
			request:    validRequest,
			key:        validKey,
			nilOutput:  true,
			wantErr:    ErrDocumentNotVerified,
			shouldCall: true,
		},
		{
			name:       "nil response body",
			request:    validRequest,
			key:        validKey,
			nilBody:    true,
			wantErr:    ErrDocumentNotVerified,
			shouldCall: true,
		},
		{
			name:       "more than eight bytes",
			request:    validRequest,
			key:        validKey,
			body:       "%PDF-1.7EXTRA",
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
			mock := &mockGetObjectClient{
				err: tt.headErr,
			}

			if !tt.nilOutput {
				mock.output = &s3.GetObjectOutput{}

				if !tt.nilBody {
					mock.output.Body = io.NopCloser(
						strings.NewReader(tt.body),
					)
				}
			}

			reader, err := NewS3HeaderReader(mock, " private-kyc ")
			if err != nil {
				t.Fatal(err)
			}

			err = reader.ValidateDocumentHeader(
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
					t.Fatal("incorrect object key")
				}

				if aws.ToString(mock.input.Range) != "bytes=0-7" {
					t.Fatal("incorrect S3 byte range")
				}
			}
		})
	}
}
