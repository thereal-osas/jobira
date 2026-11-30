package reputation

import (
	"testing"
	"time"
)

func TestCalculateCleanerCredentialScore(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	expired := now.Add(-time.Hour)
	future := now.Add(24 * time.Hour)
	companyID := uint(7)

	tests := []struct {
		name     string
		requests []CredentialEvidence
		want     int
	}{
		{
			name: "no documents",
			want: 0,
		},
		{
			name: "all approved credentials",
			requests: []CredentialEvidence{
				{VerificationType: "id_check", Status: "approved"},
				{VerificationType: "dbs_check", Status: "approved"},
				{VerificationType: "right_to_work", Status: "approved"},
				{VerificationType: "utr_check", Status: "approved"},
				{VerificationType: "insurance", Status: "approved"},
			},
			want: 20,
		},
		{
			name: "duplicate insurance counts once",
			requests: []CredentialEvidence{
				{VerificationType: "insurance", Status: "approved"},
				{VerificationType: "insurance", Status: "approved"},
			},
			want: 5,
		},
		{
			name: "expired document earns zero",
			requests: []CredentialEvidence{
				{VerificationType: "insurance", Status: "approved", ExpiresAt: &expired},
			},
			want: 0,
		},
		{
			name: "future expiry earns points",
			requests: []CredentialEvidence{
				{VerificationType: "insurance", Status: "approved", ExpiresAt: &future},
			},
			want: 5,
		},
		{
			name: "pending and rejected earn zero",
			requests: []CredentialEvidence{
				{VerificationType: "id_check", Status: "pending"},
				{VerificationType: "dbs_check", Status: "rejected"},
			},
			want: 0,
		},
		{
			name: "company documents excluded",
			requests: []CredentialEvidence{
				{VerificationType: "insurance", Status: "approved", CompanyID: &companyID},
			},
			want: 0,
		},
		{
			name: "unsupported documents excluded",
			requests: []CredentialEvidence{
				{VerificationType: "business_registration", Status: "approved"},
			},
			want: 0,
		},
		{
			name: "expired duplicate does not hide valid document",
			requests: []CredentialEvidence{
				{VerificationType: "insurance", Status: "approved", ExpiresAt: &expired},
				{VerificationType: "insurance", Status: "approved", ExpiresAt: &future},
			},
			want: 5,
		},
		{
			name: "expiry at current time earns zero",
			requests: []CredentialEvidence{
				{VerificationType: "id_check", Status: "approved", ExpiresAt: &now},
			},
			want: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := calculateCleanerCredentialScore(tt.requests, now)
			if got != tt.want {
				t.Fatalf("expected %d credential points, got %d", tt.want, got)
			}
		})
	}
}
