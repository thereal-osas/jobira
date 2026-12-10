package profilemedia

import "time"

type MediaType string

type ModerationStatus string

const (
	ModerationPending  ModerationStatus = "pending"
	ModerationApproved ModerationStatus = "approved"
	ModerationRejected ModerationStatus = "rejected"
)

type ModerationDecision struct {
	Status   ModerationStatus `json:"status"`
	Provider string           `json:"provider"`
	Reason   string           `json:"reason"`
	Score    *float64         `json:"score,omitempty"`
}

const (
	MediaTypeProfilePhoto MediaType = "profile_photo"
	MediaTypePortfolio    MediaType = "portfolio"
	MediaTypePricing      MediaType = "pricing"
	MediaTypeCompanyLogo  MediaType = "company_logo"
)

type ProfileMedia struct {
	ID uint `json:"id"`

	OwnerUserID *uint `json:"Owner_user_id,omitempty"`

	CompanyID *uint `json:"company_id,omitempty"`

	MediaType MediaType `json:"media_type"`

	URL string `json:"url"`

	StorageKey      string `json:"-"`
	SourceUploadKey string `json:"source_upload_key"`

	Caption string `json:"caption"`

	SortOrder int `json:"sort_order"`

	ModerationStatus   ModerationStatus `json:"moderation_status"`
	ModerationProvider string           `json:"moderation_provider,omitempty"`
	ModerationReason   string           `json:"moderation_reason,omitempty"`
	ModerationScore    *float64         `json:"moderation_score,omitempty"`
	ModeratedAt        *time.Time       `json:"moderated_at,omitempty"`
	ModeratedBy        *uint            `json:"moderated_by,omitempty"`
	ModerationAttempts int              `json:"moderation_attempts"`

	CreatedAt time.Time `json:"created_at"`

	UpdatedAt time.Time `json:"updated_at"`
}

type PublicProfileMedia struct {
	ID        uint      `json:"id"`
	MediaType MediaType `json:"media_type"`
	URL       string    `json:"url"`
	Caption   string    `json:"caption"`
	SortOrder int       `json:"sort_order"`
}

func ToPublicProfileMedia(items []ProfileMedia) []PublicProfileMedia {
	result := make([]PublicProfileMedia, 0, len(items))

	for _, item := range items {
		if item.ModerationStatus != ModerationApproved {
			continue
		}

		result = append(result, PublicProfileMedia{
			ID:        item.ID,
			MediaType: item.MediaType,
			URL:       item.URL,
			Caption:   item.Caption,
			SortOrder: item.SortOrder,
		})
	}

	return result
}

type MediaLimits struct {
	ProfilePhoto int `json:"profile_photo"`

	Portfolio int `json:"portfolio"`

	Pricing int `json:"pricing"`

	CompanyLogo int `json:"company_logo"`
}

func DefaultMediaLimits() MediaLimits {
	return MediaLimits{
		ProfilePhoto: 1,
		Portfolio:    6,
		Pricing:      1,
		CompanyLogo:  1,
	}
}
