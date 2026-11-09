package mediaupload

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

const versionTestKey = "pending/users/42/0123456789abcdef0123456789abcdef.png"

type versionTestReader struct {
	headCalls int
	getCalls  int

	currentVersion string
	selected       string

	currentSize int64
	versionSize int64
	versionMIME string
	body        []byte

	headErr error
	getErr  error

	returnedVersion string
}

func (m *versionTestReader) HeadObject(
	ctx context.Context,
	input *s3.HeadObjectInput,
	opts ...func(*s3.Options),
) (*s3.HeadObjectOutput, error) {
	m.headCalls++

	if m.headErr != nil {
		return nil, m.headErr
	}

	if aws.ToString(input.Key) != versionTestKey {
		return nil, fmt.Errorf("unexpected key: %s", aws.ToString(input.Key))
	}

	// First HEAD selects the original version.
	if input.VersionId == nil {
		return &s3.HeadObjectOutput{
			VersionId:     aws.String(m.currentVersion),
			ContentLength: aws.Int64(m.currentSize),
			ContentType:   aws.String("image/jpeg"),
		}, nil
	}

	// Subsequent HEAD must explicitly request that version.
	if aws.ToString(input.VersionId) != m.selected {
		return nil, fmt.Errorf(
			"expected version %q, got %q",
			m.selected,
			aws.ToString(input.VersionId),
		)
	}

	return &s3.HeadObjectOutput{
		VersionId:     aws.String(m.selected),
		ContentLength: aws.Int64(m.versionSize),
		ContentType:   aws.String(m.versionMIME),
	}, nil
}

func (m *versionTestReader) GetObject(
	ctx context.Context,
	input *s3.GetObjectInput,
	opts ...func(*s3.Options),
) (*s3.GetObjectOutput, error) {
	m.getCalls++

	if m.getErr != nil {
		return nil, m.getErr
	}

	if aws.ToString(input.VersionId) != m.selected {
		return nil, fmt.Errorf(
			"GetObject used wrong version: %q",
			aws.ToString(input.VersionId),
		)
	}

	return &s3.GetObjectOutput{
		VersionId: aws.String(m.returnedVersion),
		Body:      io.NopCloser(bytes.NewReader(m.body)),
	}, nil
}

func TestVerifyVersion_OriginalVersionSurvivesReplacement(t *testing.T) {
	data := validTestPNG(t)

	reader := &versionTestReader{
		currentVersion:  "original-v1",
		selected:        "original-v1",
		currentSize:     999,
		versionSize:     int64(len(data)),
		versionMIME:     "image/png",
		body:            data,
		returnedVersion: "original-v1",
	}

	verifier, err := NewS3Verifier(reader, "jobira-test")
	if err != nil {
		t.Fatal(err)
	}

	result, err := verifier.VerifyVersion(
		context.Background(),
		"users",
		42,
		versionTestKey,
	)
	if err != nil {
		t.Fatal(err)
	}

	if result.VersionID != "original-v1" {
		t.Fatalf("wrong version: %s", result.VersionID)
	}
	if reader.headCalls != 2 || reader.getCalls != 1 {
		t.Fatalf(
			"expected 2 HEAD calls and 1 GET, got %d HEAD and %d GET",
			reader.headCalls,
			reader.getCalls,
		)
	}
}

func TestVerifyVersion_MissingVersionRejected(t *testing.T) {
	for _, version := range []string{"", "null"} {
		t.Run(fmt.Sprintf("version_%q", version), func(t *testing.T) {
			reader := &versionTestReader{
				currentVersion: version,
			}

			verifier, err := NewS3Verifier(reader, "jobira-test")
			if err != nil {
				t.Fatal(err)
			}

			_, err = verifier.VerifyVersion(
				context.Background(),
				"users",
				42,
				versionTestKey,
			)

			if !errors.Is(err, ErrVersionRequired) {
				t.Fatalf("expected ErrVersionRequired, got %v", err)
			}
			if reader.getCalls != 0 {
				t.Fatal("must not download unversioned object")
			}
		})
	}
}

func TestVerifyVersion_RejectsWrongVersionedMIME(t *testing.T) {
	data := validTestPNG(t)

	reader := &versionTestReader{
		currentVersion: "v1",
		selected:       "v1",
		versionSize:    int64(len(data)),
		versionMIME:    "image/jpeg",
		body:           data,
	}

	verifier, err := NewS3Verifier(reader, "jobira-test")
	if err != nil {
		t.Fatal(err)
	}

	_, err = verifier.VerifyVersion(
		context.Background(),
		"users",
		42,
		versionTestKey,
	)

	if !errors.Is(err, ErrInvalidImage) {
		t.Fatalf("expected ErrInvalidImage, got %v", err)
	}
	if reader.getCalls != 0 {
		t.Fatal("invalid metadata should be rejected before download")
	}
}

func TestVerifyVersion_RejectsOversizedVersion(t *testing.T) {
	reader := &versionTestReader{
		currentVersion: "v1",
		selected:       "v1",
		versionSize:    MaxImageBytes + 1,
		versionMIME:    "image/png",
	}

	verifier, err := NewS3Verifier(reader, "jobira-test")
	if err != nil {
		t.Fatal(err)
	}

	_, err = verifier.VerifyVersion(
		context.Background(),
		"users",
		42,
		versionTestKey,
	)

	if !errors.Is(err, ErrInvalidImage) {
		t.Fatalf("expected ErrInvalidImage, got %v", err)
	}
	if reader.getCalls != 0 {
		t.Fatal("oversized image should not be downloaded")
	}
}

func TestVerifyVersion_RejectsInvalidImageBytes(t *testing.T) {
	data := []byte("not a real PNG")

	reader := &versionTestReader{
		currentVersion: "v1",
		selected:       "v1",
		versionSize:    int64(len(data)),
		versionMIME:    "image/png",
		body:           data,
	}

	verifier, err := NewS3Verifier(reader, "jobira-test")
	if err != nil {
		t.Fatal(err)
	}

	_, err = verifier.VerifyVersion(
		context.Background(),
		"users",
		42,
		versionTestKey,
	)

	if !errors.Is(err, ErrInvalidImage) {
		t.Fatalf("expected ErrInvalidImage, got %v", err)
	}
}

func TestVerifyVersion_RejectsUnexpectedReturnedVersion(t *testing.T) {
	data := validTestPNG(t)

	reader := &versionTestReader{
		currentVersion:  "v1",
		selected:        "v1",
		versionSize:     int64(len(data)),
		versionMIME:     "image/png",
		body:            data,
		returnedVersion: "v2",
	}

	verifier, err := NewS3Verifier(reader, "jobira-test")
	if err != nil {
		t.Fatal(err)
	}

	_, err = verifier.VerifyVersion(
		context.Background(),
		"users",
		42,
		versionTestKey,
	)

	if !errors.Is(err, ErrInvalidImage) {
		t.Fatalf("expected ErrInvalidImage, got %v", err)
	}
}

func TestVerifyVersion_GetObjectFailure(t *testing.T) {
	data := validTestPNG(t)
	s3Err := errors.New("S3 read failed")

	reader := &versionTestReader{
		currentVersion: "v1",
		selected:       "v1",
		versionSize:    int64(len(data)),
		versionMIME:    "image/png",
		body:           data,
		getErr:         s3Err,
	}

	verifier, err := NewS3Verifier(reader, "jobira-test")
	if err != nil {
		t.Fatal(err)
	}

	_, err = verifier.VerifyVersion(
		context.Background(),
		"users",
		42,
		versionTestKey,
	)

	if !errors.Is(err, s3Err) {
		t.Fatalf("expected S3 error, got %v", err)
	}
}
