package applications

import "time"

type Application struct {
	RightToWorkVerified *bool      `json:"right_to_work_verified,omitempty"`
	ID                  uint       `json:"id"`
	JobID               uint       `json:"job_id"`
	CleanerID           uint       `json:"cleaner_id"`
	CoverMessage        string     `json:"cover_message"`
	ProposedRate        int        `json:"proposed_rate"`
	Status              string     `json:"status"`
	ViewedAt            *time.Time `json:"viewed_at,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`

	// Filled in when a client lists the applicants for their job.
	CleanerName string `json:"cleaner_name,omitempty"`
	CleanerCode string `json:"cleaner_code,omitempty"`
}
