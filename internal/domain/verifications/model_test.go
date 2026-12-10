package verifications

import (
	"testing"
	"time"
)

func TestVerificationRequest_RequiresReverification(t *testing.T) {
	now := time.Now()
	past := now.Add(-24 * time.Hour)
	future := now.Add(24 * time.Hour)

	tests := []struct {
		name    string
		request VerificationRequest
		want    bool
	}{
		{
			name: "expired right to work",
			request: VerificationRequest{
				VerificationType: "right_to_work",
				Status:           StatusApproved,
				ExpiredAt:        &past,
			},
			want: true,
		},
		{
			name: "current right to work",
			request: VerificationRequest{
				VerificationType: "right_to_work",
				Status:           StatusApproved,
				ExpiredAt:        &future,
			},
			want: false,
		},
		{
			name: "permanent right to work",
			request: VerificationRequest{
				VerificationType: "right_to_work",
				Status:           StatusApproved,
			},
			want: false,
		},
		{
			name: "expired insurance is not right to work",
			request: VerificationRequest{
				VerificationType: "insurance",
				Status:           StatusApproved,
				ExpiredAt:        &past,
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.request.RequiresReverification(now)
			if got != tt.want {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestVerificationRequest_ReverificationReminderDays(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name string
		days int
		want int
	}{
		{"90 days remaining", 90, 0},
		{"45 days remaining", 45, 60},
		{"20 days remaining", 20, 30},
		{"5 days remaining", 5, 7},
		{"already expired", -1, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expiry := now.Add(time.Duration(tt.days) * 24 * time.Hour)

			request := VerificationRequest{
				VerificationType: "right_to_work",
				Status:           StatusApproved,
				ExpiredAt:        &expiry,
			}

			got := request.ReverificationReminderDays(now)
			if got != tt.want {
				t.Fatalf("got %d, want %d", got, tt.want)
			}
		})
	}
}
