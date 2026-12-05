package profiles

import (
	"errors"
	"strings"
	"unicode/utf8"
)

var (
	ErrPassportMediaLimit = errors.New(
		"professional portfolio media allowance exceeded",
	)
	ErrPassportPortfolioInvalid = errors.New(
		"invalid professional portfolio evidence",
	)
)

const PassportMaxVideoDurationSeconds = 60

type PassportMediaAllowance struct {
	Photos                  int `json:"photos"`
	Videos                  int `json:"videos"`
	MaxVideoDurationSeconds int `json:"max_video_duration_seconds"`
	MaxPortfolioXP          int `json:"max_portfolio_xp"`
	MaxHistoricalXP         int `json:"max_historical_xp"`
}

func ResolvePassportMediaAllowance(
	tier string,
) PassportMediaAllowance {
	allowance := PassportMediaAllowance{
		Photos:                  5,
		Videos:                  1,
		MaxVideoDurationSeconds: PassportMaxVideoDurationSeconds,
		MaxPortfolioXP:          PassportPortfolioMaxXP,
		MaxHistoricalXP:         PassportHistoricalMaxXP,
	}

	switch strings.ToLower(strings.TrimSpace(tier)) {
	case "standard":
		allowance.Photos = 15
		allowance.Videos = 3
	case "premium":
		allowance.Photos = 30
		allowance.Videos = 5
	}

	return allowance
}

type PassportMediaUsage struct {
	Photos int `json:"photos"`
	Videos int `json:"videos"`
}

func (a PassportMediaAllowance) CanAdd(
	current, requested PassportMediaUsage,
) error {
	if current.Photos < 0 ||
		current.Videos < 0 ||
		requested.Photos < 0 ||
		requested.Videos < 0 ||
		(requested.Photos == 0 && requested.Videos == 0) {
		return ErrPassportPortfolioInvalid
	}

	if requested.Photos > 0 &&
		(current.Photos >= a.Photos ||
			requested.Photos > a.Photos-current.Photos) {
		return ErrPassportMediaLimit
	}

	if requested.Videos > 0 &&
		(current.Videos >= a.Videos ||
			requested.Videos > a.Videos-current.Videos) {
		return ErrPassportMediaLimit
	}

	return nil
}

type PassportPortfolioProjectRequest struct {
	Title               string `json:"title"`
	Description         string `json:"description"`
	EvidenceSummary     string `json:"evidence_summary"`
	PermissionConfirmed bool   `json:"permission_confirmed"`
	Classification      string `json:"classification"`
}

func (p *PassportPortfolioProjectRequest) Validate() error {
	p.Title = strings.TrimSpace(p.Title)
	p.Description = strings.TrimSpace(p.Description)
	p.EvidenceSummary = strings.TrimSpace(p.EvidenceSummary)

	if !passportTextValid(p.Title, 150) ||
		utf8.RuneCountInString(p.Description) > 2000 ||
		utf8.RuneCountInString(p.EvidenceSummary) > 2000 ||
		!p.PermissionConfirmed {
		return ErrPassportPortfolioInvalid
	}

	switch p.Classification {
	case "professional_work":
		if !passportTextValid(p.EvidenceSummary, 2000) {
			return ErrPassportPortfolioInvalid
		}
	case "ai_promotion":
	default:
		return ErrPassportPortfolioInvalid
	}

	return nil
}

type PassportPortfolioMediaRequest struct {
	MediaID         uint   `json:"media_id"`
	Format          string `json:"format"`
	DurationSeconds int    `json:"duration_seconds"`
	AIUsage         string `json:"ai_usage"`
}

func (p PassportPortfolioMediaRequest) Validate(
	classification string,
) error {
	if p.MediaID == 0 {
		return ErrPassportPortfolioInvalid
	}

	switch p.Format {
	case "photo":
		if p.DurationSeconds != 0 {
			return ErrPassportPortfolioInvalid
		}
	case "video":
		if p.DurationSeconds < 1 ||
			p.DurationSeconds > PassportMaxVideoDurationSeconds {
			return ErrPassportPortfolioInvalid
		}
	default:
		return ErrPassportPortfolioInvalid
	}

	switch classification {
	case "professional_work":
		switch p.AIUsage {
		case "none", "assisted_editing":
			return nil
		}
	case "ai_promotion":
		if p.AIUsage == "generated" {
			return nil
		}
	}

	return ErrPassportPortfolioInvalid
}

type PassportPortfolioReviewRequest struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

func (p *PassportPortfolioReviewRequest) Validate(
	classification, currentStatus string,
) error {
	p.Reason = strings.TrimSpace(p.Reason)

	if !passportTextValid(p.Reason, 2000) {
		return ErrPassportPortfolioInvalid
	}

	switch p.Status {
	case "verified":
		if currentStatus == "pending" &&
			classification == "professional_work" {
			return nil
		}

	case "promotional_only":
		if currentStatus == "pending" &&
			classification == "ai_promotion" {
			return nil
		}

	case "rejected":
		if currentStatus == "pending" {
			return nil
		}

	case "revoked":
		if currentStatus == "verified" ||
			currentStatus == "promotional_only" {
			return nil
		}
	}

	return ErrPassportPortfolioInvalid
}

func PassportPortfolioProjectRewardEligible(
	classification, status string,
	approvedMediaCount int,
) bool {
	return classification == "professional_work" &&
		status == "verified" &&
		approvedMediaCount > 0
}

func PassportPortfolioDisplayLabel(
	classification string,
) string {
	switch classification {
	case "professional_work":
		return "Professional Portfolio"
	case "ai_promotion":
		return "AI-generated promotional content"
	default:
		return ""
	}
}
