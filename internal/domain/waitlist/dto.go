package waitlist

type JoinRequest struct {
	Email    string `json:"email"`
	FullName string `json:"full_name"`
	Role     string `json:"role"`
	// Service is what the person offers or is looking for, such as
	// "cleaning", "housekeeping" or their own words. Optional.
	Service          string `json:"service"`
	Postcode         string `json:"postcode"`
	ReferralCode     string `json:"referral_code"`
	Source           string `json:"source"`
	MarketingConsent bool   `json:"marketing_consent"`
}
