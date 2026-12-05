package subscriptions

import "time"

const (
	PlanTyepHousehold      = "household"
	PlanTypeBusinessClient = "business_client"
	PlanTypeSolo           = "solo"
	PlanTypeDuo            = "duo"
	PlanTypeSmallTeam      = "small_team"
	PlanTypeCompany        = "company"
	PlanTyepRecruiter      = "recruiter"
)

const (
	BillingIntervalMonthly = "monthly"
	BillingIntervalAnnual  = "annual"
)

type SubscriptionPlan struct {
	ID               uint   `json:"id"`
	Name             string `json:"name"`
	RoleType         string `json:"role_type"`
	PlanType         string `json:"plan_type"`
	SubscriptionTier string `json:"subscription_tier"`
	PricePence       int    `json:"price_pence"`
	BillingInterval  string `json:"billing_interval"`
	ApplicationLimit int    `json:"application_limit"`
	JobPostLimit     int    `json:"job_post_limit"`
	CleanerSeatLimit int    `json:"cleaner_seat_limit"`

	// Core feature entitlements.
	PostingIncluded     bool `json:"posting_included"`
	AnalyticsEnabled    bool `json:"analytics_enabled"`
	TeamManagement      bool `json:"team_management"`
	RecruitmentTools    bool `json:"recruitment_tools"`
	DomesticOnly        bool `json:"domestic_only"`
	JobPulseEnabled     bool `json:"job_pulse_enabled"`
	RebookingEnabled    bool `json:"rebooking_enabled"`
	MyCleanersEnabled   bool `json:"my_cleaners_enabled"`
	CompanyProfile      bool `json:"company_profile"`
	SharedTeamProfile   bool `json:"shared_team_profile"`
	ApplicantManagement bool `json:"applicant_management"`

	// Permanent members included in the base subscription
	IncludePermanentSeats        int `json:"included_permanent_seats"`
	ExtraPermanentSeatPricePence int `json:"extra_permanent_seat_price_pence"`

	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type UserSubscription struct {
	ID                 uint       `json:"id"`
	UserID             uint       `json:"user_id"`
	PlanID             *uint      `json:"plan_id"`
	Status             string     `json:"status"`
	TrialStartedAt     time.Time  `json:"trial_started_at"`
	TrialEndsAt        *time.Time `json:"trial_ends_at"`
	CurrentPeriodStart *time.Time `json:"current_period_start"`
	CurrentPeriodEnd   *time.Time `json:"current_period_end"`
	CancelAt           *time.Time `json:"cancel_at"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

// Entitlements is the frontend-safe description of what the current
// subscriptions unlocks
type Entitlements struct {
	IsPromotional    bool   `json:"is_promotional"`
	PlanID           uint   `json:"plan_id"`
	PlanName         string `json:"plan_name"`
	PlanType         string `json:"plan_type"`
	SubscriptionTier string `json:"subscription_tier"`
	RoleType         string `json:"role_type"`
	BillingInterval  string `json:"billing_interval"`
	Status           string `json:"status"`

	ApplicationLimit int `json:"application_limit"`
	JobPostLimit     int `json:"job_posting_limit"`

	PostingIncluded     bool `json:"posting_included"`
	AnalyticsEnabled    bool `json:"analytics_enabled"`
	TeamManagement      bool `json:"team_management"`
	RecruitmentTools    bool `json:"recruitment_tools"`
	DomesticOnly        bool `json:"domestic_only"`
	JobPulseEnabled     bool `json:"job_pulse_enabled"`
	RebookingEnabled    bool `json:"rebooking_enabled"`
	MyCleanersEnabled   bool `json:"my_cleaners_enabled"`
	CompanyProfile      bool `json:"company_profile"`
	SharedTeamProfile   bool `json:"shared_team_profile"`
	ApplicantManagement bool `json:"applicant_management"`

	IncludePermanentSeats        int `json:"include_permanent_seats"`
	ExtraPermanentSeatPricePence int `json:"extra_permanent_seat_price_pence"`

	UnlimitedApplications bool `json:"unlimited_applications"`
	UnlimitedJobPosting   bool `json:"unlimited_job_posting"`
	LeaderboardEnabled    bool `json:"leaderboard_enabled"`
	JobRadarEnabled       bool `json:"job_radar_enabled"`
	CanApply              bool `json:"json:can_apply"`
	CanPostJob            bool `json:"can_postjob"`

	IsTrial  bool `json:"is_trial"`
	IsActive bool `json:"is_active"`
}

// HasSubscription returns true for statuses that currently unlock
func HasSubscriptionAccess(status string) bool {
	return status == "active" || status == "trial"
}
