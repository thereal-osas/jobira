package reputation

import "time"

const MaxCredentialScore = 20

type CredentialEvidence struct {
	VerificationType string
	Status           string
	ExpiresAt        *time.Time
	CompanyID        *uint
}

var cleanerCredentialWeights = map[string]int{
	"id_check":      4,
	"dbs_check":     3,
	"right_to_work": 3,
	"utr_check":     5,
	"insurance":     5,
}

func calculateCleanerCredentialScore(
	requests []CredentialEvidence,
	now time.Time,
) int {
	awarded := make(map[string]bool)
	score := 0

	for _, request := range requests {
		if request.CompanyID != nil {
			continue
		}

		weight, supported := cleanerCredentialWeights[request.VerificationType]
		if !supported || awarded[request.VerificationType] {
			continue
		}

		if request.Status != "approved" {
			continue
		}

		if request.ExpiresAt != nil && !request.ExpiresAt.After(now) {
			continue
		}

		awarded[request.VerificationType] = true
		score += weight
	}

	if score > MaxCredentialScore {
		return MaxCredentialScore
	}

	return score
}

var companyCredentialWeights = map[string]int{
	"business_registration": 6,
	"insurance":             6,
	"utr_check":             5,
	"id_check":              3,
}

func calculateCompanyCredentialScore(
	companyID uint,
	requests []CredentialEvidence,
	now time.Time,
) int {
	if companyID == 0 {
		return 0
	}

	awarded := make(map[string]bool)
	score := 0

	for _, request := range requests {
		if request.CompanyID == nil || *request.CompanyID != companyID {
			continue
		}

		weight, supported := companyCredentialWeights[request.VerificationType]
		if !supported || awarded[request.VerificationType] {
			continue
		}

		if request.Status != "approved" {
			continue
		}

		if request.ExpiresAt != nil && !request.ExpiresAt.After(now) {
			continue
		}

		awarded[request.VerificationType] = true
		score += weight
	}

	if score > MaxCredentialScore {
		return MaxCredentialScore
	}

	return score
}
