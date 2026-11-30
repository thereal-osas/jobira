package jobs

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

type jobRequestFingerprint struct {
	CompanyID         *uint  `json:"company_id"`
	PropertyID        *uint  `json:"property_id,omitempty"`
	Title             string `json:"title"`
	Description       string `json:"description"`
	Location          string `json:"location"`
	JobType           string `json:"job_type"`
	ListingType       string `json:"listing_type"`
	Budget            int    `json:"budget"`
	RepostedFromJobID *uint  `json:"reposted_from_job_id"`
}

func hashJobRequest(req CreateJobRequest) (string, error) {
	payload := jobRequestFingerprint{
		CompanyID:         req.CompanyID,
		PropertyID:        req.PropertyID,
		Title:             req.Title,
		Description:       req.Description,
		Location:          req.Location,
		JobType:           req.JobType,
		ListingType:       req.ListingType,
		Budget:            req.Budget,
		RepostedFromJobID: req.RepostedFromJobID,
	}

	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}
