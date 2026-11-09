package recruitment

import (
	"errors"
	"strings"
	"time"
)

var (
	ErrInvalidOutcome = errors.New("invalid recruitment outcome")
	ErrNotConfirmed   = errors.New("recruitment outcome is not confirmed")
)

type OutcomeStatus string

const (
	StatusPending   OutcomeStatus = "pending"
	StatusConfirmed OutcomeStatus = "confirmed"
	StatusCancelled OutcomeStatus = "cancelled"
)

type EmploymentType string

const (
	EmploymentFullTime EmploymentType = "full_time"
	EmploymentPartTime EmploymentType = "part_time"
	EmploymentOngoing  EmploymentType = "ongoing"
)

type HiringOutcome struct {
	ID              uint           `json:"id"`
	ApplicationID   uint           `json:"application_id"`
	JobID           uint           `json:"job_id"`
	HiringCompanyID uint           `json:"hiring_company_id"`
	CandidateID     uint           `json:"candidate_id"`
	EmploymentType  EmploymentType `json:"employment_type"`
	Status          OutcomeStatus  `json:"status"`
	ConfirmedBy     *uint          `json:"confirmed_by"`
	ConfirmedAt     *time.Time     `json:"confirmed_at"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
}

func (o HiringOutcome) Validate() error {
	if o.ApplicationID == 0 ||
		o.JobID == 0 ||
		o.HiringCompanyID == 0 ||
		o.CandidateID == 0 {
		return ErrInvalidOutcome
	}

	switch o.EmploymentType {
	case EmploymentFullTime, EmploymentPartTime, EmploymentOngoing:
	default:
		return ErrInvalidOutcome
	}

	switch o.Status {
	case StatusPending, StatusCancelled:
		if o.ConfirmedBy != nil || o.ConfirmedAt != nil {
			return ErrInvalidOutcome
		}

	case StatusConfirmed:
		if o.ConfirmedBy == nil ||
			*o.ConfirmedBy == 0 ||
			o.ConfirmedAt == nil {
			return ErrInvalidOutcome
		}

	default:
		return ErrInvalidOutcome
	}

	return nil
}

func IsEligibleEmploymentType(value string) bool {
	switch EmploymentType(strings.ToLower(strings.TrimSpace(value))) {
	case EmploymentFullTime, EmploymentPartTime, EmploymentOngoing:
		return true
	default:
		return false
	}
}

func (o HiringOutcome) EligibleForHiringXP() bool {
	return o.Validate() == nil && o.Status == StatusConfirmed
}
