package kycstorage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type mockGetObjectPresigner struct {
	input  *s3.GetObjectInput
	expiry time.Duration
}

func (m *mockGetObjectPresigner) PresignGetObject(
	_ context.Context,
	input *s3.GetObjectInput,
	opts ...func(*s3.PresignOptions),
) (*v4.PresignedHTTPRequest, error) {
	options := s3.PresignOptions{}
	for _, option := range opts {
		option(&options)
	}

	m.input = input
	m.expiry = options.Expires

	return &v4.PresignedHTTPRequest{URL: "https://example.invalid/signed-download"}, nil
}

func TestS3DownloadSigner(t *testing.T) {
	now := time.Now()
	record := UploadRecord{
		ID:          7,
		OwnerType:   "users",
		OwnerID:     5,
		RequestedBy: 5,
		ObjectKey:   "kyc/users/5/0123456789abcdef0123456789abcdef.pdf",
		ContentType: "application/pdf",
		SizeBytes:   1024,
		VersionID:   "version-1",
		Status:      UploadStatusConsumed,
		CreatedAt:   now.Add(-time.Hour),
		ExpiresAt:   now.Add(-time.Minute),
	}

	presigner := &mockGetObjectPresigner{}

	signer, err := NewS3DownloadSigner(presigner, "private-kyc")
	if err != nil {
		t.Fatal(err)
	}

	link, expiresAt, err := signer.CreateDownloadLink(context.Background(), record)
	if err != nil {
		t.Fatal(err)
	}

	if link == "" || !expiresAt.After(now) || presigner.expiry != DownloadURLTTL {
		t.Fatalf("unexpected link %q, expiry %v, ttl %v", link, expiresAt, presigner.expiry)
	}

	if aws.ToString(presigner.input.Key) != record.ObjectKey ||
		aws.ToString(presigner.input.VersionId) != record.VersionID ||
		aws.ToString(presigner.input.Bucket) != "private-kyc" {
		t.Fatal("link doesn't point at the stored version")
	}

	unchecked := record
	unchecked.Status = UploadStatusPending
	unchecked.VersionID = ""

	if _, _, err := signer.CreateDownloadLink(context.Background(), unchecked); !errors.Is(err, ErrInvalidUploadRecord) {
		t.Fatalf("expected an unchecked upload to be refused, got %v", err)
	}

	if _, err := NewS3DownloadSigner(presigner, " "); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("expected ErrNotConfigured, got %v", err)
	}
}
