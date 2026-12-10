package mediaupload

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/png"
	"math"
	"testing"
)

type portfolioVideoInspectorFunc func(
	context.Context, []byte,
) (float64, error)

func (f portfolioVideoInspectorFunc) Duration(
	ctx context.Context,
	data []byte,
) (float64, error) {
	return f(ctx, data)
}

func TestPortfolioMetadata(t *testing.T) {
	ctx := context.Background()

	var imageBuffer bytes.Buffer

	if err := png.Encode(
		&imageBuffer,
		image.NewRGBA(image.Rect(0, 0, 2, 2)),
	); err != nil {
		t.Fatal(err)
	}

	photo := imageBuffer.Bytes()

	video := []byte{
		0, 0, 0, 12,
		'f', 't', 'y', 'p',
		'i', 's', 'o', 'm',
	}

	durationInspector := func(
		duration float64,
	) PortfolioVideoInspector {
		return portfolioVideoInspectorFunc(
			func(context.Context, []byte) (float64, error) {
				return duration, nil
			},
		)
	}

	t.Run("01_valid_photo_and_hash", func(t *testing.T) {
		result, err := InspectPortfolioMetadata(
			ctx, photo, "image/png", nil,
		)

		digest := sha256.Sum256(photo)

		if err != nil ||
			result.Format != "photo" ||
			result.DurationSeconds != 0 ||
			result.ContentSHA256 != hex.EncodeToString(digest[:]) {
			t.Fatalf("unexpected metadata: %+v %v", result, err)
		}
	})

	t.Run("02_disguised_and_empty_files_denied", func(t *testing.T) {
		for _, data := range [][]byte{
			nil, []byte("not an image"), video,
		} {
			if _, err := InspectPortfolioMetadata(
				ctx, data, "image/png", nil,
			); err == nil {
				t.Fatal("invalid image accepted")
			}
		}
	})

	t.Run("03_unsupported_content_type", func(t *testing.T) {
		if _, err := InspectPortfolioMetadata(
			ctx, photo, "application/octet-stream", nil,
		); err == nil {
			t.Fatal("unsupported format accepted")
		}
	})

	t.Run("04_video_requires_trusted_inspector", func(t *testing.T) {
		_, err := InspectPortfolioMetadata(
			ctx, video, "video/mp4", nil,
		)

		if !errors.Is(err, ErrVideoInspectionUnavailable) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("05_video_duration_and_rounding", func(t *testing.T) {
		result, err := InspectPortfolioMetadata(
			ctx, video, "video/mp4",
			durationInspector(25.2),
		)

		if err != nil ||
			result.Format != "video" ||
			result.DurationSeconds != 26 {
			t.Fatalf("unexpected metadata: %+v %v", result, err)
		}
	})

	t.Run("06_sixty_second_boundary", func(t *testing.T) {
		result, err := InspectPortfolioMetadata(
			ctx, video, "video/mp4",
			durationInspector(60),
		)

		if err != nil || result.DurationSeconds != 60 {
			t.Fatalf("boundary rejected: %+v %v", result, err)
		}

		if _, err := InspectPortfolioMetadata(
			ctx, video, "video/mp4",
			durationInspector(60.001),
		); err == nil {
			t.Fatal("overlong video accepted")
		}
	})

	t.Run("07_invalid_durations_denied", func(t *testing.T) {
		for _, duration := range []float64{
			0, -1, math.NaN(), math.Inf(1),
		} {
			if _, err := InspectPortfolioMetadata(
				ctx, video, "video/mp4",
				durationInspector(duration),
			); err == nil {
				t.Fatalf("invalid duration accepted: %v", duration)
			}
		}
	})

	t.Run("08_video_size_and_signature", func(t *testing.T) {
		oversized := make([]byte, MaxPortfolioVideoBytes+1)
		copy(oversized, video)

		for _, data := range [][]byte{oversized, photo} {
			if _, err := InspectPortfolioMetadata(
				ctx, data, "video/mp4",
				durationInspector(10),
			); err == nil {
				t.Fatal("invalid video accepted")
			}
		}
	})

	t.Run("09_probe_output_and_video_stream", func(t *testing.T) {
		valid := []byte(`{
            "format":{"duration":"30"},
            "streams":[
                {"codec_type":"video","duration":"30"}
            ]
        }`)

		duration, err := parsePortfolioProbeOutput(valid)

		if err != nil || duration != 30 {
			t.Fatalf("unexpected probe result: %v %v", duration, err)
		}

		invalid := []string{
			`invalid`,
			`{"format":{"duration":"30"},"streams":[]}`,
			`{"format":{"duration":"30"},"streams":[{"codec_type":"audio"}]}`,
			`{"format":{"duration":"30"},"streams":[{"codec_type":"video","duration":"61"}]}`,
			`{"format":{"duration":"NaN"},"streams":[{"codec_type":"video"}]}`,
		}

		for _, output := range invalid {
			if _, err := parsePortfolioProbeOutput(
				[]byte(output),
			); err == nil {
				t.Fatalf("invalid probe accepted: %s", output)
			}
		}
	})

	t.Run("10_inspection_failure_and_cancellation", func(t *testing.T) {
		inspector := portfolioVideoInspectorFunc(
			func(context.Context, []byte) (float64, error) {
				return 0, errors.New("inspection failed")
			},
		)

		if _, err := InspectPortfolioMetadata(
			ctx, video, "video/mp4", inspector,
		); err == nil {
			t.Fatal("inspection failure ignored")
		}

		cancelled, cancel := context.WithCancel(ctx)
		cancel()

		if _, err := InspectPortfolioMetadata(
			cancelled, photo, "image/png", nil,
		); !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected cancellation result: %v", err)
		}
	})
}
