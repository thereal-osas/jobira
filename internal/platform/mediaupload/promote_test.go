package mediaupload

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type mockObjectPromoter struct {
	copyInput   *s3.CopyObjectInput
	deleteInput *s3.DeleteObjectInput
	copyErr     error
	deleteErr   error
}

func (m *mockObjectPromoter) CopyObject(
	ctx context.Context,
	input *s3.CopyObjectInput,
	opts ...func(*s3.Options),
) (*s3.CopyObjectOutput, error) {
	m.copyInput = input

	if m.copyErr != nil {
		return nil, m.copyErr
	}

	return &s3.CopyObjectOutput{}, nil
}

func (m *mockObjectPromoter) DeleteObject(
	ctx context.Context,
	input *s3.DeleteObjectInput,
	opts ...func(*s3.Options),
) (*s3.DeleteObjectOutput, error) {
	m.deleteInput = input

	if m.deleteErr != nil {
		return nil, m.deleteErr
	}

	return &s3.DeleteObjectOutput{}, nil
}

func TestS3PromoterPromote(t *testing.T) {
	client := &mockObjectPromoter{}

	promoter, err := NewS3Promoter(client, "jobira-test")
	if err != nil {
		t.Fatal(err)
	}

	pendingKey := "pending/users/42/0123456789abcdef0123456789abcdef.png"

	finalKey, err := promoter.Promote(
		context.Background(),
		"users",
		42,
		pendingKey,
	)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(finalKey, "media/users/42/") {
		t.Fatalf("unexpected final key: %s", finalKey)
	}

	if !strings.HasSuffix(finalKey, ".png") {
		t.Fatalf("expected PNG extension: %s", finalKey)
	}

	if client.copyInput == nil {
		t.Fatal("CopyObject was not called")
	}

	if client.deleteInput != nil {
		t.Fatal("pending object must not be deleted before database commit")
	}
}

func TestS3PromoterRejectsWrongOwner(t *testing.T) {
	client := &mockObjectPromoter{}
	promoter, err := NewS3Promoter(client, "jobira-test")
	if err != nil {
		t.Fatal(err)
	}

	_, err = promoter.Promote(
		context.Background(),
		"users",
		42,
		"pending/users/99/0123456789abcdef0123456789abcdef.png",
	)

	if !errors.Is(err, ErrInvalidUpload) {
		t.Fatalf("expected ErrInvalidUpload, got %v", err)
	}

	if client.copyInput != nil {
		t.Fatal("CopyObject must not run for another user's object")
	}
}

func TestS3PromoterCopyFailure(t *testing.T) {
	client := &mockObjectPromoter{
		copyErr: errors.New("S3 unavailable"),
	}

	promoter, err := NewS3Promoter(client, "jobira-test")
	if err != nil {
		t.Fatal(err)
	}

	_, err = promoter.Promote(
		context.Background(),
		"users",
		42,
		"pending/users/42/0123456789abcdef0123456789abcdef.png",
	)

	if !errors.Is(err, ErrPromotionFailed) {
		t.Fatalf("expected ErrPromotionFailed, got %v", err)
	}
}

func TestS3PromoterDeletePending(t *testing.T) {
	client := &mockObjectPromoter{}
	promoter, err := NewS3Promoter(client, "jobira-test")
	if err != nil {
		t.Fatal(err)
	}

	err = promoter.DeletePending(
		context.Background(),
		"pending/users/42/0123456789abcdef0123456789abcdef.png",
	)
	if err != nil {
		t.Fatal(err)
	}

	if client.deleteInput == nil {
		t.Fatal("DeleteObject was not called")
	}
}

func TestS3PromoterRejectsInvalidDeletion(t *testing.T) {
	client := &mockObjectPromoter{}
	promoter, err := NewS3Promoter(client, "jobira-test")
	if err != nil {
		t.Fatal(err)
	}

	err = promoter.DeleteFinal(
		context.Background(),
		"pending/users/42/test.png",
	)

	if !errors.Is(err, ErrInvalidUpload) {
		t.Fatalf("expected ErrInvalidUpload, got %v", err)
	}

	if client.deleteInput != nil {
		t.Fatal("DeleteObject must not run for invalid final key")
	}
}
