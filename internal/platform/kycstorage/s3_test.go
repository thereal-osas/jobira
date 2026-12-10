package kycstorage

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type mockPutObjectPresigner struct {
	input  *s3.PutObjectInput
	expiry time.Duration
	err    error
	called bool
}

func (m *mockPutObjectPresigner) PresignPutObject(
	ctx context.Context,
	input *s3.PutObjectInput,
	opts ...func(*s3.PresignOptions),
) (*v4.PresignedHTTPRequest, error) {
	m.called = true
	m.input = input

	options := s3.PresignOptions{}
	for _, option := range opts {
		option(&options)
	}
	m.expiry = options.Expires

	if m.err != nil {
		return nil, m.err
	}

	return &v4.PresignedHTTPRequest{
		URL: "https://example.invalid/signed-upload",
	}, nil
}

func TestNewS3Signer_InvalidConfiguration(t *testing.T) {
	tests := []struct {
		name      string
		presigner PutObjectPresigner
		bucket    string
	}{
		{"missing presigner", nil, "private-kyc"},
		{"empty bucket", &mockPutObjectPresigner{}, ""},
		{"whitespace bucket", &mockPutObjectPresigner{}, "   "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			signer, err := NewS3Signer(tt.presigner, tt.bucket)

			if !errors.Is(err, ErrNotConfigured) {
				t.Fatalf("expected ErrNotConfigured, got %v", err)
			}
			if signer != nil {
				t.Fatal("expected nil signer")
			}
		})
	}
}

func TestS3Signer_CreateUploadTicket(t *testing.T) {
	tests := []struct {
		name        string
		ownerType   string
		ownerID     uint
		contentType string
		size        int64
	}{
		{"user PDF", "users", 5, "application/pdf", 1024},
		{"company PNG", "companies", 12, "image/png", 2048},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockPutObjectPresigner{}

			signer, err := NewS3Signer(mock, " private-kyc ")
			if err != nil {
				t.Fatal(err)
			}

			now := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)
			signer.now = func() time.Time { return now }

			ticket, err := signer.CreateUploadTicket(
				context.Background(),
				UploadRequest{
					OwnerType:   tt.ownerType,
					OwnerID:     tt.ownerID,
					ContentType: tt.contentType,
					SizeBytes:   tt.size,
				},
			)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !mock.called {
				t.Fatal("expected S3 presigner to be called")
			}

			if aws.ToString(mock.input.Bucket) != "private-kyc" {
				t.Fatalf("unexpected bucket: %s", aws.ToString(mock.input.Bucket))
			}

			if aws.ToString(mock.input.Key) != ticket.ObjectKey {
				t.Fatal("signed key does not match returned ticket")
			}

			if err := ValidateObjectKey(
				tt.ownerType,
				tt.ownerID,
				ticket.ObjectKey,
			); err != nil {
				t.Fatalf("invalid generated key: %v", err)
			}

			if aws.ToString(mock.input.ContentType) != tt.contentType {
				t.Fatal("incorrect signed content type")
			}

			if aws.ToInt64(mock.input.ContentLength) != tt.size {
				t.Fatal("incorrect signed content length")
			}

			if mock.expiry != UploadURLTTL {
				t.Fatalf("unexpected signing expiry: %v", mock.expiry)
			}

			if !ticket.ExpiresAt.Equal(now.Add(UploadURLTTL)) {
				t.Fatal("incorrect ticket expiration")
			}

			if ticket.UploadURL == "" {
				t.Fatal("missing upload URL")
			}
		})
	}
}

func TestS3Signer_InvalidUploadDoesNotPresign(t *testing.T) {
	mock := &mockPutObjectPresigner{}
	signer, err := NewS3Signer(mock, "private-kyc")
	if err != nil {
		t.Fatal(err)
	}

	ticket, err := signer.CreateUploadTicket(
		context.Background(),
		UploadRequest{
			OwnerType:   "users",
			OwnerID:     5,
			ContentType: "text/html",
			SizeBytes:   1024,
		},
	)

	if !errors.Is(err, ErrInvalidDocument) {
		t.Fatalf("expected ErrInvalidDocument, got %v", err)
	}
	if ticket != nil || mock.called {
		t.Fatal("invalid upload must not reach S3 presigner")
	}
}

func TestS3Signer_PresignFailure(t *testing.T) {
	signingErr := errors.New("S3 signing failed")
	mock := &mockPutObjectPresigner{err: signingErr}

	signer, err := NewS3Signer(mock, "private-kyc")
	if err != nil {
		t.Fatal(err)
	}

	ticket, err := signer.CreateUploadTicket(
		context.Background(),
		UploadRequest{
			OwnerType:   "users",
			OwnerID:     5,
			ContentType: "application/pdf",
			SizeBytes:   1024,
		},
	)

	if !errors.Is(err, signingErr) {
		t.Fatalf("expected signing error, got %v", err)
	}
	if ticket != nil {
		t.Fatal("expected nil ticket")
	}
	if !strings.Contains(err.Error(), "presign KYC upload") {
		t.Fatalf("missing error context: %v", err)
	}
}
