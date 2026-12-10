package reputation

type XPEvent string

const (
	// Cleaner onboarding and verification
	XPProfileCompleted    XPEvent = "profile_completed"
	XPPhotoApproved       XPEvent = "photo_approved"
	XPIdentityVerified    XPEvent = "identity_verified"
	XPRightToWorkVerified XPEvent = "right_to_work_verified"
	XPDBSVerified         XPEvent = "dbs_verified"

	// Applications
	XPFirstApplication  XPEvent = "first_application"
	XPThreeApplications XPEvent = "three_applications"

	// Completed work and customer relationships
	XPFirstJob            XPEvent = "first_completed_job"
	XPTwoJobStreak        XPEvent = "two_job_streak"
	XPThreeJobStreak      XPEvent = "three_job_streak"
	XPFirstPositiveReview XPEvent = "first_positive_review"
	XPFirstRepeatClient   XPEvent = "first_repeat_client"

	// Cleaning companies and hiring activity
	XPCompanyProfileCompleted XPEvent = "company_profile_completed"
	XPCompanyVerified         XPEvent = "company_verified"
	XPFirstJobPosted          XPEvent = "first_job_posted"
	XPFirstHire               XPEvent = "first_hire"
	XPFirstPlacementCompleted XPEvent = "first_placement_completed"
	XPThreeHires              XPEvent = "three_hires"
	XPFirstRehire             XPEvent = "first_rehire"
)

type XPStage struct {
	Number             int    `json:"number"`
	Name               string `json:"name"`
	Color              string `json:"color"`
	TotalXP            int    `json:"total_xp"`
	CurrentStageXP     int    `json:"current_stage_xp"`
	NextStageXP        int    `json:"next_stage_xp"`
	ProgressPercentage int    `json:"progress_percentage"`
	IsHighestStage     bool   `json:"is_highest_stage"`
}

// Launch XP rewards.
// Each event must eventually be validated and awarded.
// only once per quealifying milestone.
var xpRewards = map[XPEvent]int{
	// Cleaner onboarding
	XPProfileCompleted:    15,
	XPPhotoApproved:       5,
	XPIdentityVerified:    20,
	XPRightToWorkVerified: 10,
	XPDBSVerified:         20,

	// Applications
	XPFirstApplication:  5,
	XPThreeApplications: 10,

	// Completed work
	XPFirstJob:            15,
	XPTwoJobStreak:        10,
	XPThreeJobStreak:      10,
	XPFirstPositiveReview: 10,
	XPFirstRepeatClient:   15,

	// Company Hiring
	XPCompanyProfileCompleted: 15,
	XPCompanyVerified:         20,
	XPFirstJobPosted:          15,
	XPFirstHire:               20,
	XPFirstPlacementCompleted: 15,
	XPThreeHires:              15,
	XPFirstRehire:             10,
}

// RewardForEvent returns the XP value for a recognised event.
// Unknown events cannot earn XP.
func RewardForEvent(event XPEvent) (int, bool) {
	if points, exists := LifetimeRewardForEvent(event); exists {
		return points, true
	}

	points, exists := xpRewards[event]
	return points, exists
}

// CalculateXPStage calculate a user's current color stage.
//
// Bronze: 0-99 XP
// Silver 100-199 XP
// Gold 200-299 XP
// Platinum: 300-399 XP
// Elite 400+ XP
func CalculateXPStage(totalXP int) XPStage {
	if totalXP < 0 {
		totalXP = 0
	}

	stage := XPStage{
		TotalXP: totalXP,
	}

	switch {
	case totalXP >= 400:
		stage.Number = 5
		stage.Name = "Elite"
		stage.Color = "#20232B"
		stage.CurrentStageXP = totalXP - 400
		stage.NextStageXP = 0
		stage.ProgressPercentage = 100
		stage.IsHighestStage = true
		return stage

	case totalXP >= 300:
		stage.Number = 4
		stage.Name = "Platinum"
		stage.Color = "#146C70"

	case totalXP >= 200:
		stage.Number = 3
		stage.Name = "Gold"
		stage.Color = "#D5A32D"

	case totalXP >= 100:
		stage.Number = 2
		stage.Name = "Silver"
		stage.Color = "#9AA3AF"

	case totalXP >= 30:
		stage.Number = 1
		stage.Name = "Bronze"
		stage.Color = "#A9774D"

	default:
		stage.Number = 0
		stage.Name = "New Starter"
		stage.Color = "#71717A"
		stage.CurrentStageXP = totalXP
		stage.NextStageXP = 30 - totalXP
		stage.ProgressPercentage = totalXP * 100 / 30
		return stage
	}

	// All earned stages after bronze have 100-XP boundaries.
	stage.CurrentStageXP = totalXP % 100
	stage.NextStageXP = 100 - stage.CurrentStageXP

	if stage.Name == "Bronze" {
		// Bronze begins at 30 XP and ends at 99 XP.
		stage.CurrentStageXP = totalXP - 30
		stage.NextStageXP = 100 - totalXP
		stage.ProgressPercentage = (totalXP - 30) * 100 / 70
	} else {
		stage.ProgressPercentage = stage.CurrentStageXP
	}

	return stage
}
