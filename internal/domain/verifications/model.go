package verifications

import "time"

const (
	VerificationTypeID                   = "id_check"
	VerificationTypeDBS                  = "dbs_check"
	VerificationTypeInsurance            = "insurance"
	VerificationTypeRightToWork          = "right_to_work"
	VerificationTypeUTR                  = "utr_check"
	VerificationTypeBusinessRegistration = "business_registration"

	StatusPending  = "pending"
	StatusApproved = "approved"
	StatusRejected = "rejected"
)

type VerificationRequest struct {
	ID                 uint       `json:"id"`
	UserID             uint       `json:"user_id"`
	VerificationType   string     `json:"verification_type"`
	DocumentURL        string     `json:"document_url"`
	Status             string     `json:"status"`
	AdminNotes         string     `json:"admin_notes"`
	ReviewedBy         *uint      `json:"reviewed_by"`
	ReviewedAt         *time.Time `json:"reviewed_at"`
	ExpiredAt          *time.Time `json:"expired_at,omitempty"`
	VerificationMethod string     `json:"verification_method,omitempty"`
	EvidenceReference  string     `json:"evidence_reference,omitempty"`
	CompanyID          *uint      `json:"company_id,omitempty"`
	SubmittedBy        *uint      `json:"submitted_by,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

func (v VerificationRequest) IsCurrentlyApproved(now time.Time) bool {
	if v.Status != StatusApproved {
		return false
	}

	if v.ExpiredAt != nil && !v.ExpiredAt.After(now) {
		return false
	}

	return true
}

func (v VerificationRequest) ReverificationReminderDays(now time.Time) int {
	if v.VerificationType != "right_to_work" ||
		v.Status != StatusApproved ||
		v.ExpiredAt == nil {
		return 0
	}

	remaining := v.ExpiredAt.Sub(now)

	if remaining <= 0 {
		return 0
	}

	switch {
	case remaining <= 7*24*time.Hour:
		return 7
	case remaining <= 30*24*time.Hour:
		return 30
	case remaining <= 60*24*time.Hour:
		return 60
	default:
		return 0
	}
}

func (v VerificationRequest) RequiresReverification(now time.Time) bool {
	return v.VerificationType == "right_to_work" &&
		v.Status == StatusApproved &&
		v.ExpiredAt != nil &&
		!v.ExpiredAt.After(now)
}
