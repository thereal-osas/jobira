package matchscore

type CandidateData struct {
	ApplicationID uint `json:"application_id"`
	JobID         uint `json:"job_id"`
	ClientID      uint `json:"client_id"`
	CleanerID     uint `json:"cleaner_id"`

	CleanerName string `json:"cleaner_name"`

	JobType     string `json:"job_type"`
	JobLocation string `json:"job_location"`

	CleanerLocation     string `json:"cleaner_location"`
	CleanerPostcodeArea string `json:"cleaner_postcode_area"`
	ServicesOffered     string `json:"services_offered"`

	AvailabilityStatus string `json:"availability_status"`

	IsVerified bool `json:"is_verified"`

	ReliabilityScore int `json:"reliability_score"`

	ResponseRate           int `json:"response_rate"`
	AverageResponseMinutes int `json:"average_response_minutes"`

	AverageRating float64 `json:"average_rating"`
	TotalReviews  int     `json:"total_reviews"`

	Badge string `json:"badge"`

	JobLatitude      *float64 `json:"job_latitude,omitempty"`
	JobLongitude     *float64 `json:"job_longitude,omitempty"`
	CleanerLatitude  *float64 `json:"cleaner_latitude,omitempty"`
	CleanerLongitude *float64 `json:"cleaner_longitude,omitempty"`

	TravelRadiusMiles int `json:"travel_radius_miles"`
}

type MatchScoreBreakdown struct {
	ServiceFit   int `json:"service_fit"`
	Availability int `json:"availabilty"`
	Reliability  int `json:"reliabilty"`
	Location     int `json:"location"`
	Verification int `json:"verification"`
	Response     int `json:"response"`
}

type MatchReason struct {
	Code    string `json:"code"`
	Label   string `json:"label"`
	Message string `json:"message"`
	Points  int    `json:"points"`
}

type CleanerMatch struct {
	ApplicationID uint `json:"application_id"`
	JobID         uint `json:"job_id"`
	CleanerID     uint `json:"cleaner_id"`

	CleanerName string `json:"cleaner_name"`

	MatchScore int    `json:"match_score"`
	MatchLabel string `json:"match_label"`

	Rank int `json:"rank"`

	IsTopOffer    bool `json:"is_top_offer"`
	IsRecommended bool `json:"is_recommended"`

	Breakdown MatchScoreBreakdown `json:"breakdown"`

	WhyYoureSeeingThis []MatchReason `json:"why_youre_seeing_this"`

	AverageRating float64 `json:"average_rating"`
	TotalReviews  int     `json:"total_reviews"`

	ReliabilityScore int `json:"reliability_score"`

	ResponseRate           int `json:"response_rate"`
	AverageResponseMinutes int `json:"average_response_minutes"`

	IsVerified         bool   `json:"is_verified"`
	AvailabilityStatus string `json:"availability_status"`
	Badge              string `json:"badge"`

	DistanceMiles *float64 `json:"distance_miles,omitempty"`

	WithinTravelRadius *bool `json:"within_travel_radius,omitempty"`
}

type JobMatches struct {
	JobID uint `json:"job_id"`

	TotalApplicants int `json:"total_applicants"`

	TopOffer *CleanerMatch `json:"top_offer,omitempty"`

	Matches []CleanerMatch `json:"matches"`
}

type JobCandidateData struct {
	JobID     uint `json:"job_id"`
	ClientID  uint `json:"client_id"`
	CleanerID uint `json:"cleaner_id"`

	Title       string `json:"title"`
	Description string `json:"description"`
	JobLocation string `json:"job_location"`
	JobType     string `json:"job_type"`
	ListingType string `json:"listing_type"`
	Budget      int    `json:"budget"`

	CleanerLocation     string `json:"cleaner_location"`
	CleanerPostcodeArea string `json:"cleaner_postcode_area"`
	ServicesOffered     string `json:"services_offered"`
	AvailabilityStatus  string `json:"availability_status"`

	JobLatitude      *float64 `json:"job_latitude,omitempty"`
	JobLongitude     *float64 `json:"job_longitude,omitempty"`
	CleanerLatitude  *float64 `json:"cleaner_latitude,omitempty"`
	CleanerLongitude *float64 `json:"cleaner_longitude,omitempty"`

	TravelRadiusMiles int `json:"travel_radius_miles"`
}

type JobMatchBreakdown struct {
	ServiceFit int `json:"service_fit"`
	Location   int `json:"location"`
}

type MatchedJob struct {
	JobID    uint `json:"job_id"`
	ClientID uint `json:"client_id"`

	Title       string `json:"title"`
	Description string `json:"description"`
	Location    string `json:"location"`
	JobType     string `json:"job_type"`
	ListingType string `json:"listing_type"`
	Budget      int    `json:"budget"`

	MatchScore int    `json:"match_score"`
	MatchLabel string `json:"match_label"`
	Rank       int    `json:"rank"`

	Breakdown JobMatchBreakdown `json:"breakdown"`

	WhyYoureSeeingThis []MatchReason `json:"why_youre_seeing_this"`

	DistanceMiles *float64 `json:"distance_miles,omitempty"`
}

type CleanerJobMatches struct {
	CleanerID uint `json:"cleaner_id"`

	TotalMatches int `json:"total_matches"`

	Matches []MatchedJob `json:"matches"`
}
