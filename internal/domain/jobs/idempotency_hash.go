package jobs

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

type jobRequestFingerprint struct {
	VacancyCount        int    `json:"vacancy_count,omitempty"`
	JobPurpose          string `json:"job_purpose,omitempty"`
	RequiresRightToWork bool   `json:"requires_right_to_work,omitempty"`
	CompanyID           *uint  `json:"company_id"`
	PropertyID          *uint  `json:"property_id,omitempty"`
	Title               string `json:"title"`
	Description         string `json:"description"`
	Location            string `json:"location"`
	JobType             string `json:"job_type"`
	ListingType         string `json:"listing_type"`
	Budget              int    `json:"budget"`
	RepostedFromJobID   *uint  `json:"reposted_from_job_id"`
}

func hashJobRequest(req CreateJobRequest) (string, error) {
	payload := jobRequestFingerprint{
		CompanyID:           req.CompanyID,
		PropertyID:          req.PropertyID,
		Title:               req.Title,
		Description:         req.Description,
		Location:            req.Location,
		JobType:             req.JobType,
		ListingType:         req.ListingType,
		JobPurpose:          req.JobPurpose,
		RequiresRightToWork: req.RequiresRightToWork,
		Budget:              req.Budget,
		RepostedFromJobID:   req.RepostedFromJobID,
	}

	if req.VacancyCount > 1 {
		payload.VacancyCount = req.VacancyCount
	}

	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}
