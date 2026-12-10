package usage

import "time"

type UserUsage struct {
	ID                   uint       `json:"id"`
	UserID               uint       `json:"user_id"`
	ApplicationCount     int        `json:"application_count"`
	JobPostCount         int        `json:"job_post_count"`
	FreeApplicationLimit int        `json:"free_application_limit"`
	FreeApplicationsUsed int        `json:"free_applications_used"`
	FreeJobPostLimit     int        `json:"free_job_post_limit"`
	FreeJobPostsUsed     int        `json:"free_job_posts_used"`
	MonetisationEnabled  bool       `json:"monetisation_enabled"`
	TrialStartedAt       time.Time  `json:"trial_started_at"`
	TrialEndsAt          *time.Time `json:"trial_ends_at"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

type SubscriptionAccess struct {
	Status           string
	ApplicationLimit int
	JobPostLimit     int
}
