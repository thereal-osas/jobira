package jobs

type CreateJobRequest struct {
	RequiresRightToWork bool    `json:"requires_right_to_work"`
	VacancyCount        int     `json:"vacancy_count,omitempty"`
	JobPurpose          string  `json:"job_purpose,omitempty"`
	CompanyID           *uint   `json:"company_id"`
	PropertyID          *uint   `json:"property_id,omitempty"`
	Title               string  `json:"title"`
	Description         string  `json:"description"`
	Location            string  `json:"location"`
	JobType             string  `json:"job_type"`
	RepostedFromJobID   *uint   `json:"-"`
	IdempotencyKey      *string `json:"-"`
	ListingType         string  `json:"listing_type"`
	Budget              int     `json:"budget"`
}

type UpdateJobRequest struct {
	RequiresRightToWork *bool              `json:"requires_right_to_work,omitempty"`
	JobPurpose          *string            `json:"job_purpose,omitempty"`
	PropertyID          OptionalPropertyID `json:"property_id"`
	Title               string             `json:"title"`
	Description         string             `json:"description"`
	Location            string             `json:"location"`
	JobType             string             `json:"job_type"`
	ListingType         string             `json:"listing_type"`
	Budget              int                `json:"budget"`
	Status              string             `json:"status"`
}

type UpdateJobStatusRequest struct {
	Status string `json:"status"`
}
