package jobs

import "time"

const (
	StatusOpen           = "open"
	StatusPaused         = "paused"
	StatusClosed         = "closed"
	StatusPendingPayment = "pending_payment"
)

type Job struct {
	RequiresRightToWork    bool   `json:"requires_right_to_work"`
	VacancyCount           int    `json:"vacancy_count"`
	FilledVacancies        int    `json:"filled_vacancies"`
	RemainingVacancies     int    `json:"remaining_vacancies"`
	JobPurpose             string `json:"job_purpose,omitempty"`
	ID                     uint   `json:"id"`
	ClientID               uint   `json:"client_id"`
	CompanyID              *uint  `json:"company_id,omitempty"`
	PropertyID             *uint  `json:"property_id,omitempty"`
	propertyIDChanged      bool
	Title                  string    `json:"title"`
	Description            string    `json:"description"`
	Location               string    `json:"location"`
	Latitude               *float64  `json:"latitude,omitempty"`
	Longitude              *float64  `json:"longitude,omitempty"`
	JobType                string    `json:"job_type"`
	ListingType            string    `json:"listing_type"`
	RepostedFromJobID      *uint     `json:"reposted_from_job_id,omitempty"`
	IdempotencyKey         *string   `json:"-"`
	IdempotencyRequestHash *string   `json:"-"`
	Budget                 int       `json:"budget"`
	Status                 string    `json:"status"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
}

type AdminJobFilters struct {
	Search      string
	Status      string
	JobType     string
	ListingType string
	ClientID    uint
	Limit       int
	Offset      int
}

type AdminJobListResponse struct {
	Jobs   []Job `json:"jobs"`
	Total  int   `json:"total"`
	Limit  int   `json:"limit"`
	Offset int   `json:"offset"`
}

// Page is limit/offset paging for the public job list.
type Page struct {
	Limit  int
	Offset int
}

const (
	DefaultPageLimit = 50
	MaxPageLimit     = 100
)
