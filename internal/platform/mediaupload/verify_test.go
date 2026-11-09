package mediaupload

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type mockObjectReader struct {
	head *s3.HeadObjectOutput
	body []byte
	err  error
}

func (m *mockObjectReader) HeadObject(
	ctx context.Context,
	input *s3.HeadObjectInput,
	opts ...func(*s3.Options),
) (*s3.HeadObjectOutput, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.head, nil
}

func (m *mockObjectReader) GetObject(
	ctx context.Context,
	input *s3.GetObjectInput,
	opts ...func(*s3.Options),
) (*s3.GetObjectOutput, error) {
	if m.err != nil {
		return nil, m.err
	}
	return &s3.GetObjectOutput{
		Body: io.NopCloser(bytes.NewReader(m.body)),
	}, nil
}

func validTestPNG(t *testing.T) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})

	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}

	return buffer.Bytes()
}

func TestValidPendingKey(t *testing.T) {
	const token = "0123456789abcdef0123456789abcdef"

	tests := []struct {
		name string
		key  string
		want bool
	}{
		{"valid user", "pending/users/42/" + token + ".jpg", true},
		{"valid company", "pending/companies/42/" + token + ".png", false},
		{"wrong user", "pending/users/43/" + token + ".jpg", false},
		{"traversal", "pending/users/42/../" + token + ".jpg", false},
		{"invalid extension", "pending/users/42/" + token + ".exe", false},
		{"invalid token", "pending/users/42/" + strings.Repeat("z", 32) + ".jpg", false},
		{"uppercase token", "pending/users/42/" + strings.Repeat("A", 32) + ".jpg", false},
		{"extra path", "pending/users/42/extra/" + token + ".jpg", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := validPendingKey("users", 42, tt.key)
			if got != tt.want {
				t.Fatalf("validPendingKey() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestS3VerifierVerify(t *testing.T) {
	const key = "pending/users/42/0123456789abcdef0123456789abcdef.png"

	data := validTestPNG(t)
	length := int64(len(data))
	contentType := "image/png"

	tests := []struct {
		name    string
		key     string
		body    []byte
		size    int64
		mime    string
		wantErr error
	}{
		{
			name: "valid PNG",
			key:  key,
			body: data,
			size: length,
			mime: contentType,
		},
		{
			name:    "wrong owner",
			key:     "pending/users/99/0123456789abcdef0123456789abcdef.png",
			wantErr: ErrInvalidUpload,
		},
		{
			name:    "oversized object",
			key:     key,
			size:    MaxImageBytes + 1,
			mime:    contentType,
			wantErr: ErrInvalidImage,
		},
		{
			name:    "invalid contents",
			key:     key,
			body:    []byte("not an image"),
			size:    int64(len("not an image")),
			mime:    contentType,
			wantErr: ErrInvalidImage,
		},
		{
			name:    "wrong content type",
			key:     key,
			body:    data,
			size:    length,
			mime:    "image/jpeg",
			wantErr: ErrInvalidImage,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &mockObjectReader{
				head: &s3.HeadObjectOutput{
					ContentLength: &tt.size,
					ContentType:   &tt.mime,
				},
				body: tt.body,
			}

			verifier, err := NewS3Verifier(client, "jobira-test")
			if err != nil {
				t.Fatal(err)
			}

			err = verifier.Verify(context.Background(), "users", 42, tt.key)

			if tt.wantErr == nil {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			} else if !errors.Is(err, tt.wantErr) {
				t.Fatalf("got error %v, want %v", err, tt.wantErr)
			}
		})
	}
}
