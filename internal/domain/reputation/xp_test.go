package reputation

import "testing"

func TestRewardForEvent(t *testing.T) {
	tests := []struct {
		event XPEvent
		want  int
	}{
		{XPProfileCompleted, 15},
		{XPPhotoApproved, 5},
		{XPIdentityVerified, 20},
		{XPRightToWorkVerified, 10},
		{XPDBSVerified, 20},
		{XPFirstApplication, 5},
		{XPThreeApplications, 10},
		{XPFirstJob, 15},
		{XPTwoJobStreak, 10},
		{XPThreeJobStreak, 10},
		{XPFirstPositiveReview, 10},
		{XPFirstRepeatClient, 15},
		{XPCompanyProfileCompleted, 15},
		{XPCompanyVerified, 20},
		{XPFirstJobPosted, 15},
		{XPFirstHire, 20},
		{XPFirstPlacementCompleted, 15},
		{XPThreeHires, 15},
		{XPFirstRehire, 10},
	}

	for _, tt := range tests {
		t.Run(string(tt.event), func(t *testing.T) {
			got, exists := RewardForEvent(tt.event)

			if !exists {
				t.Fatalf(
					"expected XP event %s to exist",
					tt.event,
				)
			}

			if got != tt.want {
				t.Fatalf(
					"expected %d XP, got %d",
					tt.want,
					got,
				)
			}
		})
	}
}

func TestRewardForEventUnknown(t *testing.T) {
	_, exists := RewardForEvent("unknown_event")

	if exists {
		t.Fatal("unknown XP event must not earn points")
	}
}

func TestCalculateXPStage(t *testing.T) {
	tests := []struct {
		name      string
		xp        int
		stageName string
		number    int
		remaining int
		progress  int
		color     string
	}{
		{"new account", 0, "New Starter", 0, 30, 0, "#71717A"},
		{"new starter progress", 15, "New Starter", 0, 15, 50, "#71717A"},
		{"before bronze", 29, "New Starter", 0, 1, 96, "#71717A"},
		{"bronze unlocked", 30, "Bronze", 1, 70, 0, "#A9774D"},
		{"bronze progress", 65, "Bronze", 1, 35, 50, "#A9774D"},
		{"bronze maximum", 99, "Bronze", 1, 1, 98, "#A9774D"},
		{"silver begins", 100, "Silver", 2, 100, 0, "#9AA3AF"},
		{"silver progress", 175, "Silver", 2, 25, 75, "#9AA3AF"},
		{"gold begins", 200, "Gold", 3, 100, 0, "#D5A32D"},
		{"platinum begins", 300, "Platinum", 4, 100, 0, "#146C70"},
		{"platinum maximum", 399, "Platinum", 4, 1, 99, "#146C70"},
		{"elite begins", 400, "Elite", 5, 0, 100, "#20232B"},
		{"elite continues", 650, "Elite", 5, 0, 100, "#20232B"},
		{"negative XP", -10, "New Starter", 0, 30, 0, "#71717A"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CalculateXPStage(tt.xp)

			if got.Name != tt.stageName {
				t.Errorf("expected %s, got %s", tt.stageName, got.Name)
			}

			if got.Number != tt.number {
				t.Errorf("expected stage %d, got %d", tt.number, got.Number)
			}

			if got.NextStageXP != tt.remaining {
				t.Errorf(
					"expected %d XP remaining, got %d",
					tt.remaining, got.NextStageXP,
				)
			}

			if got.ProgressPercentage != tt.progress {
				t.Errorf(
					"expected %d%% progress, got %d%%",
					tt.progress, got.ProgressPercentage,
				)
			}

			if got.Color != tt.color {
				t.Errorf("expected colour %s, got %s", tt.color, got.Color)
			}
		})
	}
}

func TestEliteIsHighestStage(t *testing.T) {
	stage := CalculateXPStage(400)

	if !stage.IsHighestStage {
		t.Fatal("Elite must be the highest stage")
	}

	if stage.NextStageXP != 0 {
		t.Fatalf(
			"expected 0 XP remaining, got %d",
			stage.NextStageXP,
		)
	}
}

func TestNewStarterHasNotEarnedBronze(t *testing.T) {
	stage := CalculateXPStage(0)

	if stage.Number != 0 {
		t.Fatalf("expected stage 0, got %d", stage.Number)
	}

	if stage.IsHighestStage {
		t.Fatal("New Starter cannot be the highest stage")
	}
}
