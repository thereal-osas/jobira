package verifications

type CreateSecureVerificationRequest struct {
	VerificationType string `json:"verification_type"`
	UploadID         uint   `json:"upload_id"`
	DocumentURL      string `json:"document_url,omitempty"`
}
