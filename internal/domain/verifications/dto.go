package verifications

import "time"

type CreateVerificationRequest struct {
	VerificationType string `json:"verification_type"`
	DocumentURL      string `json:"document_url"`
}

type ReviewVerificationRequest struct {
	Status             string     `json:"status"`
	AdminNotes         string     `json:"admin_notes"`
	ExpiresAt          *time.Time `json:"expires_at,omitempty"`
	VerificationMethod string     `json:"verification_method,omitempty"`
	EvidenceReference  string     `json:"evidence_reference,omitempty"`
}
