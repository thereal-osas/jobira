package preferredcleaners

import "time"

type PreferredCleaners struct {
	ID        uint      `json:"id"`
	ClientID  uint      `json:"client_id"`
	CleanerID uint      `json:"cleaner_id"`
	CreatedAt time.Time `json:"created_at"`
}

type PreferredCleanerSummary struct {
	ID                 uint      `json:"id"`
	CleanerID          uint      `json:"cleaner_id"`
	FullName           string    `json:"full_name"`
	City               string    `json:"city"`
	Region             string    `json:"region"`
	AvailabilityStatus string    `json:"availability_status"`
	YearsExperience    int       `json:"years_experience"`
	ServicesOffered    string    `json:"services_offered"`
	JobsCompleted      int       `json:"jobs_completed"`
	ReliabilityScore   int       `json:"reliability_score"`
	Badge              string    `json:"badge"`
	IsVerified         bool      `json:"is_verified"`
	PreferredSince     time.Time `json:"preferred_since"`
}
