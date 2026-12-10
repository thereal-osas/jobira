package waitlist

import "time"

// Role is the kind of account a sign-up will get:
//   - "client" needs help (a cleaner, housekeeper, agent and so on)
//   - "cleaner" offers a service; it maps to the platform's provider
//     account whatever the profession
//   - "company" runs a business or agency with a team
//
// Service says what they actually do or need.
type Signup struct {
	ID               uint      `json:"id"`
	Email            string    `json:"email"`
	FullName         string    `json:"full_name"`
	Role             string    `json:"role"`
	Service          string    `json:"service"`
	Postcode         string    `json:"postcode"`
	ReferralCode     string    `json:"referral_code"`
	ReferredByID     *uint     `json:"referred_by_id"`
	Source           string    `json:"source"`
	MarketingConsent bool      `json:"marketing_consent"`
	ReferralCount    int       `json:"referral_count"`
	Registered       bool      `json:"registered"`
	CreatedAt        time.Time `json:"created_at"`
}

// Status is what a person on the waitlist sees about their own place.
// Position counts referrals first, then sign-up order.
type Status struct {
	ReferralCode  string `json:"referral_code"`
	Role          string `json:"role"`
	Service       string `json:"service"`
	Position      int    `json:"position"`
	Total         int    `json:"total"`
	ReferralCount int    `json:"referral_count"`
	AlreadyJoined bool   `json:"already_joined"`
}

type AreaCount struct {
	Postcode string `json:"postcode"`
	Count    int    `json:"count"`
}

type ServiceCount struct {
	Service string `json:"service"`
	Count   int    `json:"count"`
}

type Stats struct {
	Total            int            `json:"total"`
	Clients          int            `json:"clients"`
	Cleaners         int            `json:"cleaners"`
	Companies        int            `json:"companies"`
	Registered       int            `json:"registered"`
	MarketingConsent int            `json:"marketing_consent"`
	Referred         int            `json:"referred"`
	JoinedLast7Days  int            `json:"joined_last_7_days"`
	TopAreas         []AreaCount    `json:"top_areas"`
	TopServices      []ServiceCount `json:"top_services"`
}

type ListFilters struct {
	Role    string
	Service string
	Search  string
	Limit   int
	Offset  int
}

type ListResponse struct {
	Signups []Signup `json:"signups"`
	Total   int      `json:"total"`
	Limit   int      `json:"limit"`
	Offset  int      `json:"offset"`
	Stats   Stats    `json:"stats"`
}
