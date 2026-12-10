package mediaupload

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const MaxPortfolioVideoBytes = 50 * 1024 * 1024
const MaxPortfolioVideoSeconds = 60

var (
	ErrInvalidPortfolioMedia = errors.New(
		"invalid portfolio media",
	)
	ErrVideoInspectionUnavailable = errors.New(
		"video inspection unavailable",
	)
)

type PortfolioMetadata struct {
	Format          string
	DurationSeconds int
	ContentSHA256   string
}

type PortfolioVideoInspector interface {
	Duration(context.Context, []byte) (float64, error)
}

func InspectPortfolioMetadata(
	ctx context.Context,
	data []byte,
	contentType string,
	videoInspector PortfolioVideoInspector,
) (PortfolioMetadata, error) {
	var result PortfolioMetadata

	if err := ctx.Err(); err != nil {
		return result, err
	}

	if len(data) == 0 {
		return result, ErrInvalidPortfolioMedia
	}

	switch contentType {
	case "image/jpeg", "image/png", "image/webp":
		if len(data) > MaxImageBytes ||
			!validImageContents(data, contentType) {
			return result, ErrInvalidPortfolioMedia
		}

		result.Format = "photo"

	case "video/mp4":
		if len(data) > MaxPortfolioVideoBytes ||
			len(data) < 12 ||
			string(data[4:8]) != "ftyp" {
			return result, ErrInvalidPortfolioMedia
		}

		if videoInspector == nil {
			return result, ErrVideoInspectionUnavailable
		}

		duration, err := videoInspector.Duration(ctx, data)
		if err != nil {
			return result, err
		}

		if math.IsNaN(duration) ||
			math.IsInf(duration, 0) ||
			duration <= 0 ||
			duration > MaxPortfolioVideoSeconds {
			return result, ErrInvalidPortfolioMedia
		}

		result.Format = "video"
		result.DurationSeconds = int(math.Ceil(duration))

	default:
		return result, ErrInvalidPortfolioMedia
	}

	digest := sha256.Sum256(data)
	result.ContentSHA256 = hex.EncodeToString(digest[:])

	return result, nil
}

type FFprobePortfolioInspector struct {
	Executable string
}

func (p FFprobePortfolioInspector) Duration(
	ctx context.Context,
	data []byte,
) (float64, error) {
	if len(data) == 0 ||
		len(data) > MaxPortfolioVideoBytes {
		return 0, ErrInvalidPortfolioMedia
	}

	executable := strings.TrimSpace(p.Executable)
	if executable == "" {
		return 0, ErrVideoInspectionUnavailable
	}

	ctx, cancel := context.WithTimeout(
		ctx, 10*time.Second,
	)
	defer cancel()

	file, err := os.CreateTemp(
		"", "jobira-portfolio-*.mp4",
	)
	if err != nil {
		return 0, err
	}

	filename := file.Name()
	defer os.Remove(filename)
	defer file.Close()

	if _, err := file.Write(data); err != nil {
		return 0, err
	}

	if err := file.Close(); err != nil {
		return 0, err
	}

	command := exec.CommandContext(
		ctx,
		executable,
		"-v", "error",
		"-protocol_whitelist", "file",
		"-f", "mov",
		"-enable_drefs", "0",
		"-show_entries",
		"format=duration:stream=codec_type,duration",
		"-of", "json",
		"-i", filename,
	)

	output, err := command.Output()
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return 0, ErrVideoInspectionUnavailable
		}

		if ctx.Err() != nil {
			return 0, ctx.Err()
		}

		return 0, ErrInvalidPortfolioMedia
	}

	return parsePortfolioProbeOutput(output)
}

func parsePortfolioProbeOutput(
	output []byte,
) (float64, error) {
	var result struct {
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`

		Streams []struct {
			CodecType string `json:"codec_type"`
			Duration  string `json:"duration"`
		} `json:"streams"`
	}

	if err := json.Unmarshal(output, &result); err != nil {
		return 0, ErrInvalidPortfolioMedia
	}

	duration, err := strconv.ParseFloat(
		result.Format.Duration, 64,
	)

	if err != nil ||
		math.IsNaN(duration) ||
		math.IsInf(duration, 0) ||
		duration <= 0 {
		return 0, ErrInvalidPortfolioMedia
	}

	hasVideo := false

	for _, stream := range result.Streams {
		if stream.CodecType == "video" {
			hasVideo = true
		}

		if stream.Duration == "" ||
			stream.Duration == "N/A" {
			continue
		}

		value, err := strconv.ParseFloat(
			stream.Duration, 64,
		)

		if err != nil ||
			math.IsNaN(value) ||
			math.IsInf(value, 0) ||
			value < 0 {
			return 0, ErrInvalidPortfolioMedia
		}

		if value > duration {
			duration = value
		}
	}

	if !hasVideo ||
		duration > MaxPortfolioVideoSeconds {
		return 0, ErrInvalidPortfolioMedia
	}

	return duration, nil
}
