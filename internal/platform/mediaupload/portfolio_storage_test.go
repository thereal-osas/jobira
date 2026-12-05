package mediaupload

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type portfolioStorageReader struct {
	data            []byte
	version         string
	returnedVersion string
	contentType     string
	size            int64
	headCalls       int
	getCalls        int
	headVersion     string
	getVersion      string
	failure         error
}

func (r *portfolioStorageReader) HeadObject(
	ctx context.Context,
	input *s3.HeadObjectInput,
	opts ...func(*s3.Options),
) (*s3.HeadObjectOutput, error) {
	r.headCalls++

	if r.failure != nil {
		return nil, r.failure
	}

	if r.headCalls == 2 {
		r.headVersion = aws.ToString(input.VersionId)
	}

	return &s3.HeadObjectOutput{
		VersionId:     aws.String(r.version),
		ContentType:   aws.String(r.contentType),
		ContentLength: aws.Int64(r.size),
	}, nil
}

func (r *portfolioStorageReader) GetObject(
	ctx context.Context,
	input *s3.GetObjectInput,
	opts ...func(*s3.Options),
) (*s3.GetObjectOutput, error) {
	r.getCalls++
	r.getVersion = aws.ToString(input.VersionId)

	return &s3.GetObjectOutput{
		VersionId: aws.String(r.returnedVersion),
		Body:      io.NopCloser(bytes.NewReader(r.data)),
	}, nil
}

func TestPortfolioStorage(t *testing.T) {
	ctx := context.Background()

	key := "portfolio-pending/users/100/" +
		"0123456789abcdef0123456789abcdef.png"

	videoKey := "portfolio-pending/users/100/" +
		"0123456789abcdef0123456789abcdef.mp4"

	var buffer bytes.Buffer

	if err := png.Encode(
		&buffer,
		image.NewRGBA(image.Rect(0, 0, 2, 2)),
	); err != nil {
		t.Fatal(err)
	}

	photo := buffer.Bytes()

	reader := func() *portfolioStorageReader {
		return &portfolioStorageReader{
			data:            photo,
			version:         "version-1",
			returnedVersion: "version-1",
			contentType:     "image/png",
			size:            int64(len(photo)),
		}
	}

	verify := func(
		r *portfolioStorageReader,
		objectKey string,
		inspector PortfolioVideoInspector,
	) (*VerifiedPortfolioObject, error) {
		v, err := NewS3Verifier(r, "test-bucket")

		if err != nil {
			t.Fatal(err)
		}

		return v.VerifyPortfolioVersion(
			ctx, "users", 100, objectKey, inspector,
		)
	}

	t.Run("01_supported_upload_formats", func(t *testing.T) {
		cases := map[string]string{
			"image/jpeg": ".jpg",
			"image/png":  ".png",
			"image/webp": ".webp",
			"video/mp4":  ".mp4",
		}

		for contentType, expected := range cases {
			extension, limit, ok :=
				portfolioUploadFormat(contentType)

			if !ok || extension != expected || limit <= 0 {
				t.Fatal("incorrect format configuration")
			}
		}

		if _, _, ok := portfolioUploadFormat(
			"video/unknown",
		); ok {
			t.Fatal("unsupported format accepted")
		}
	})

	t.Run("02_owner_and_namespace_isolation", func(t *testing.T) {
		if !validPortfolioPendingKey("users", 100, key) {
			t.Fatal("valid owner key rejected")
		}

		if validPortfolioPendingKey("users", 101, key) ||
			validPortfolioPendingKey("companies", 100, key) ||
			validPendingKey("users", 100, key) {
			t.Fatal("ownership or namespace isolation failed")
		}

		r := reader()

		if _, err := verify(
			r, "pending/users/100/test.png", nil,
		); err == nil || r.headCalls != 0 {
			t.Fatal("legacy upload namespace accepted")
		}
	})

	t.Run("03_version_pinned_photo", func(t *testing.T) {
		r := reader()

		result, err := verify(r, key, nil)

		if err != nil ||
			result.Metadata.Format != "photo" ||
			result.VersionID != "version-1" ||
			len(result.Metadata.ContentSHA256) != 64 ||
			r.headCalls != 2 ||
			r.getCalls != 1 ||
			r.headVersion != "version-1" ||
			r.getVersion != "version-1" {
			t.Fatalf("version verification failed: %+v %v",
				result, err)
		}
	})

	t.Run("04_unversioned_objects_denied", func(t *testing.T) {
		for _, version := range []string{"", "null"} {
			r := reader()
			r.version = version

			_, err := verify(r, key, nil)

			if !errors.Is(err, ErrVersionRequired) ||
				r.getCalls != 0 {
				t.Fatal("unversioned object accepted")
			}
		}
	})

	t.Run("05_returned_version_mismatch", func(t *testing.T) {
		r := reader()
		r.returnedVersion = "different-version"

		if _, err := verify(r, key, nil); err == nil {
			t.Fatal("incorrect object version accepted")
		}
	})

	t.Run("06_content_type_mismatch", func(t *testing.T) {
		r := reader()
		r.contentType = "image/jpeg"

		if _, err := verify(r, key, nil); err == nil ||
			r.getCalls != 0 {
			t.Fatal("incorrect content type accepted")
		}
	})

	t.Run("07_oversized_objects_denied", func(t *testing.T) {
		r := reader()
		r.size = MaxImageBytes + 1

		if _, err := verify(r, key, nil); err == nil ||
			r.getCalls != 0 {
			t.Fatal("oversized object downloaded")
		}
	})

	t.Run("08_body_length_mismatch", func(t *testing.T) {
		r := reader()
		r.size++

		if _, err := verify(r, key, nil); err == nil {
			t.Fatal("body length mismatch accepted")
		}
	})

	t.Run("09_video_version_and_metadata", func(t *testing.T) {
		r := reader()

		r.data = []byte{
			0, 0, 0, 12,
			'f', 't', 'y', 'p',
			'i', 's', 'o', 'm',
		}

		r.size = int64(len(r.data))
		r.contentType = "video/mp4"

		inspector := portfolioVideoInspectorFunc(
			func(context.Context, []byte) (float64, error) {
				return 45.2, nil
			},
		)

		result, err := verify(r, videoKey, inspector)

		if err != nil ||
			result.Metadata.Format != "video" ||
			result.Metadata.DurationSeconds != 46 ||
			r.getVersion != "version-1" {
			t.Fatalf("video verification failed: %+v %v",
				result, err)
		}
	})

	t.Run("10_storage_and_inspector_failure", func(t *testing.T) {
		r := reader()
		r.failure = errors.New("storage unavailable")

		if _, err := verify(r, key, nil); err == nil {
			t.Fatal("storage failure ignored")
		}

		r = reader()

		_, err := verify(r, videoKey, nil)

		if !errors.Is(err, ErrVideoInspectionUnavailable) ||
			r.headCalls != 0 {
			t.Fatal("missing video inspector did not fail closed")
		}
	})
}
