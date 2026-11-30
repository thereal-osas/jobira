package jobs

type CreateJobRequest struct {
	CompanyID         *uint   `json:"company_id"`
	PropertyID        *uint   `json:"property_id,omitempty"`
	Title             string  `json:"title"`
	Description       string  `json:"description"`
	Location          string  `json:"location"`
	JobType           string  `json:"job_type"`
	RepostedFromJobID *uint   `json:"-"`
	IdempotencyKey    *string `json:"-"`
	ListingType       string  `json:"listing_type"`
	Budget            int     `json:"budget"`
}

type UpdateJobRequest struct {
	PropertyID  OptionalPropertyID `json:"property_id"`
	Title       string             `json:"title"`
	Description string             `json:"description"`
	Location    string             `json:"location"`
	JobType     string             `json:"job_type"`
	ListingType string             `json:"listing_type"`
	Budget      int                `json:"budget"`
	Status      string             `json:"status"`
}

type UpdateJobStatusRequest struct {
	Status string `json:"status"`
}
