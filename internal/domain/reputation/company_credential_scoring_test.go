package reputation

import (
	"testing"
	"time"
)

func TestCalculateCompanyCredentialScore(t *testing.T) {
	now := time.Now().UTC()
	companyID := uint(10)
	otherCompanyID := uint(20)
	expired := now.Add(-time.Hour)
	future := now.Add(time.Hour)

	tests := []struct {
		name     string
		company  uint
		requests []CredentialEvidence
		want     int
	}{
		{
			name:    "no credentials",
			company: companyID,
			want:    0,
		},
		{
			name:    "all four approved credentials",
			company: companyID,
			requests: []CredentialEvidence{
				{CompanyID: &companyID, VerificationType: "business_registration", Status: "approved"},
				{CompanyID: &companyID, VerificationType: "insurance", Status: "approved"},
				{CompanyID: &companyID, VerificationType: "utr_check", Status: "approved"},
				{CompanyID: &companyID, VerificationType: "id_check", Status: "approved"},
			},
			want: 20,
		},
		{
			name:    "duplicate credentials counted once",
			company: companyID,
			requests: []CredentialEvidence{
				{CompanyID: &companyID, VerificationType: "insurance", Status: "approved"},
				{CompanyID: &companyID, VerificationType: "insurance", Status: "approved"},
			},
			want: 6,
		},
		{
			name:    "expired and pending credentials excluded",
			company: companyID,
			requests: []CredentialEvidence{
				{CompanyID: &companyID, VerificationType: "insurance", Status: "approved", ExpiresAt: &expired},
				{CompanyID: &companyID, VerificationType: "utr_check", Status: "pending"},
				{CompanyID: &companyID, VerificationType: "business_registration", Status: "approved", ExpiresAt: &future},
			},
			want: 6,
		},
		{
			name:    "other company and personal credentials excluded",
			company: companyID,
			requests: []CredentialEvidence{
				{CompanyID: &otherCompanyID, VerificationType: "insurance", Status: "approved"},
				{VerificationType: "utr_check", Status: "approved"},
				{CompanyID: &companyID, VerificationType: "id_check", Status: "approved"},
			},
			want: 3,
		},
		{
			name:    "unsupported credentials excluded",
			company: companyID,
			requests: []CredentialEvidence{
				{CompanyID: &companyID, VerificationType: "dbs_check", Status: "approved"},
				{CompanyID: &companyID, VerificationType: "unknown", Status: "approved"},
			},
			want: 0,
		},
		{
			name:    "invalid company ID excluded",
			company: 0,
			requests: []CredentialEvidence{
				{CompanyID: &companyID, VerificationType: "insurance", Status: "approved"},
			},
			want: 0,
		},
		{
			name:    "expired duplicate does not hide valid credential",
			company: companyID,
			requests: []CredentialEvidence{
				{CompanyID: &companyID, VerificationType: "insurance", Status: "approved", ExpiresAt: &expired},
				{CompanyID: &companyID, VerificationType: "insurance", Status: "approved", ExpiresAt: &future},
			},
			want: 6,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := calculateCompanyCredentialScore(tt.company, tt.requests, now)

			if got != tt.want {
				t.Fatalf("expected score %d, got %d", tt.want, got)
			}

			if got < 0 || got > MaxCredentialScore {
				t.Fatalf("credential score outside 0-20: %d", got)
			}
		})
	}
}
