package mediaupload

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type fakePresigner struct {
	called bool
	input  *s3.PutObjectInput
	err    error
}

func (f *fakePresigner) PresignPutObject(
	ctx context.Context,
	input *s3.PutObjectInput,
	opts ...func(*s3.PresignOptions),
) (*v4.PresignedHTTPRequest, error) {
	f.called = true
	f.input = input

	if f.err != nil {
		return nil, f.err
	}

	return &v4.PresignedHTTPRequest{
		URL: "https://example.com/presigned-upload",
	}, nil
}

func TestS3Signer_CreateUploadTicket(t *testing.T) {
	fake := &fakePresigner{}

	signer, err := NewS3Signer(fake, "jobira-private-media")
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}

	ticket, err := signer.CreateUploadTicket(
		context.Background(),
		UploadRequest{
			OwnerType:   "users",
			OwnerID:     42,
			ContentType: "image/jpeg",
			SizeBytes:   1024,
		},
	)
	if err != nil {
		t.Fatalf("create ticket: %v", err)
	}

	if !fake.called {
		t.Fatal("expected presigner to be called")
	}

	if !strings.HasPrefix(ticket.ObjectKey, "pending/users/42/") {
		t.Fatalf("unexpected key: %s", ticket.ObjectKey)
	}

	if !strings.HasSuffix(ticket.ObjectKey, ".jpg") {
		t.Fatal("expected jpg extension")
	}

	if ticket.UploadURL == "" {
		t.Fatal("expected upload URL")
	}

	if ticket.ExpiresAt.Before(time.Now()) {
		t.Fatal("expected future expiry")
	}
}

func TestS3Signer_RejectsInvalidUploads(t *testing.T) {
	tests := []struct {
		name string
		req  UploadRequest
	}{
		{
			name: "missing owner",
			req: UploadRequest{
				OwnerType:   "users",
				ContentType: "image/jpeg",
				SizeBytes:   100,
			},
		},
		{
			name: "invalid owner type",
			req: UploadRequest{
				OwnerType:   "admins",
				OwnerID:     1,
				ContentType: "image/jpeg",
				SizeBytes:   100,
			},
		},
		{
			name: "unsupported content type",
			req: UploadRequest{
				OwnerType:   "users",
				OwnerID:     1,
				ContentType: "image/svg+xml",
				SizeBytes:   100,
			},
		},
		{
			name: "oversized image",
			req: UploadRequest{
				OwnerType:   "users",
				OwnerID:     1,
				ContentType: "image/jpeg",
				SizeBytes:   MaxImageBytes + 1,
			},
		},
		{
			name: "empty image",
			req: UploadRequest{
				OwnerType:   "users",
				OwnerID:     1,
				ContentType: "image/jpeg",
				SizeBytes:   0,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakePresigner{}
			signer, err := NewS3Signer(fake, "bucket")
			if err != nil {
				t.Fatal(err)
			}

			_, err = signer.CreateUploadTicket(
				context.Background(),
				tt.req,
			)

			if !errors.Is(err, ErrInvalidUpload) {
				t.Fatalf("expected ErrInvalidUpload, got %v", err)
			}

			if fake.called {
				t.Fatal("presigner must not run for invalid upload")
			}
		})
	}
}

func TestS3Signer_UniqueKeys(t *testing.T) {
	fake := &fakePresigner{}
	signer, err := NewS3Signer(fake, "bucket")
	if err != nil {
		t.Fatal(err)
	}

	req := UploadRequest{
		OwnerType:   "users",
		OwnerID:     7,
		ContentType: "image/png",
		SizeBytes:   2048,
	}

	first, err := signer.CreateUploadTicket(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}

	second, err := signer.CreateUploadTicket(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}

	if first.ObjectKey == second.ObjectKey {
		t.Fatal("upload object keys must be unique")
	}
}

func TestS3Signer_ProviderError(t *testing.T) {
	fake := &fakePresigner{
		err: errors.New("AWS unavailable"),
	}

	signer, err := NewS3Signer(fake, "bucket")
	if err != nil {
		t.Fatal(err)
	}

	_, err = signer.CreateUploadTicket(
		context.Background(),
		UploadRequest{
			OwnerType:   "users",
			OwnerID:     1,
			ContentType: "image/webp",
			SizeBytes:   100,
		},
	)

	if err == nil {
		t.Fatal("expected provider error")
	}
}
