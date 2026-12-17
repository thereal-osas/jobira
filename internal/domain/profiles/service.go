package profiles

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/geolocation"
	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
)

type Service struct {
	repo               Repository
	portfolioCounter   PortfolioCounter
	reputationChecker  ReputationChecker
	locationResolver   geolocation.Resolver
	xpMilestoneAwarder ProfileXPMilestoneAwarder
}

type PortfolioCounter interface {
	CountPortfolioPhotos(
		ctx context.Context,
		userID uint,
	) (int, error)
}

type ReputationChecker interface {
	GetByCleanerID(
		ctx context.Context,
		userID uint,
	) (*reputationdomain.CleanerReputation, error)
}

func NewService(repo Repository) *Service {
	return &Service{
		repo: repo,
	}
}

func (s *Service) SetLocationResolver(resolver geolocation.Resolver,
) {
	s.locationResolver = resolver
}

func (s *Service) SetPortfolioCounter(
	counter PortfolioCounter,
) {
	s.portfolioCounter = counter
}

func (s *Service) SetReputationChecker(
	checker ReputationChecker,
) {
	s.reputationChecker = checker
}

func (s *Service) Create(ctx context.Context, userID uint, req CreateProfileRequest) (*CleanerProfile, error) {
	req.Bio = strings.TrimSpace(req.Bio)
	req.Location = strings.TrimSpace(req.Location)
	req.ServicesOffered = strings.TrimSpace(req.ServicesOffered)
	req.AvailabilityStatus = strings.TrimSpace(req.AvailabilityStatus)

	if req.AvailabilityStatus == "" {
		req.AvailabilityStatus = "available_immediately"
	}

	if !isAllowedAvailabilityStatus(req.AvailabilityStatus) {
		return nil, ErrInvalidAvailabilityStatus
	}

	if req.TravelRadiusMiles <= 0 {
		req.TravelRadiusMiles = 10
	}

	if userID == 0 {
		return nil, ErrInvalidInput
	}

	if req.Bio == "" || req.Location == "" || req.ServicesOffered == "" {
		return nil, ErrInvalidInput
	}

	profile := &CleanerProfile{
		UserID:             userID,
		Bio:                req.Bio,
		Country:            req.Country,
		City:               req.City,
		Region:             req.Region,
		PostcodeArea:       req.PostcodeArea,
		AvailabilityStatus: req.AvailabilityStatus,
		TravelRadiusMiles:  req.TravelRadiusMiles,
		Location:           req.Location,
		YearsExperience:    req.YearsExperience,
		HourlyRate:         req.HourlyRate,
		ServicesOffered:    req.ServicesOffered,
		IsVerified:         false,
		VerificationStatus: "pending",
	}

	if err := s.resolveProfileCoordinates(ctx, profile); err != nil {
		return nil, err
	}

	if err := s.repo.Create(ctx, profile); err != nil {
		return nil, err
	}

	s.CheckAndAwardProfileCompletion(ctx, userID)

	return profile, nil
}

func (s *Service) GetMine(ctx context.Context, userID uint) (*CleanerProfile, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	profile, err := s.repo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	if s.reputationChecker != nil {
		reputation, err := s.reputationChecker.GetByCleanerID(ctx, userID)
		if err == nil && reputation != nil {
			profile.JobsCompleted = reputation.CompletedJobs
			profile.JobsCancelled = reputation.CleanerCancellations
			profile.ResponseRate = reputation.ResponseRate
			profile.ReliabilityScore = reputation.ReliabilityScore
			profile.Badge = reputation.Badge
		}
	}

	return profile, nil
}

func (s *Service) GetMyProfileStrength(
	ctx context.Context,
	userID uint,
) (*ProfileStrength, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	profile, err := s.repo.GetByUserID(
		ctx,
		userID,
	)
	if err != nil {
		return nil, err
	}

	portfolioPhotoCount := 0

	if s.portfolioCounter != nil {
		portfolioPhotoCount, err = s.portfolioCounter.CountPortfolioPhotos(
			ctx,
			userID,
		)
		if err != nil {
			return nil, err
		}
	}

	strength := calculateProfilesStrength(
		profile,
		portfolioPhotoCount,
	)

	return &strength, nil
}

func (s *Service) Update(ctx context.Context, userID uint, req UpdateProfileRequest) (*CleanerProfile, error) {
	req.Bio = strings.TrimSpace(req.Bio)
	req.Location = strings.TrimSpace(req.Location)
	req.Country = strings.TrimSpace(req.Country)
	req.City = strings.TrimSpace(req.City)
	req.Region = strings.TrimSpace(req.Region)
	req.PostcodeArea = strings.TrimSpace(req.PostcodeArea)
	req.AvailabilityStatus = strings.TrimSpace(req.AvailabilityStatus)
	req.ServicesOffered = strings.TrimSpace(req.ServicesOffered)

	if req.Country == "" {
		req.Country = "UK"
	}

	if req.City == "" {
		req.City = "London"
	}

	if req.Region == "" {
		req.Region = "unknown"
	}

	if req.PostcodeArea == "" {
		req.PostcodeArea = "unknown"
	}

	if req.AvailabilityStatus == "" {
		req.AvailabilityStatus = "available_immediately"
	}

	if req.TravelRadiusMiles <= 0 {
		req.TravelRadiusMiles = 10
	}

	if !isAllowedAvailabilityStatus(req.AvailabilityStatus) {
		return nil, ErrInvalidAvailabilityStatus
	}

	foundProfile, err := s.repo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	// Work on a copy so failed validation or postcode resolution
	// cannot modify the repository's existing profile in memory.
	profileCopy := *foundProfile
	foundProfile = &profileCopy

	locationChanged :=
		!strings.EqualFold(strings.TrimSpace(foundProfile.Location), req.Location) ||
			!strings.EqualFold(strings.TrimSpace(foundProfile.Country), req.Country) ||
			!strings.EqualFold(strings.TrimSpace(foundProfile.City), req.City) ||
			!strings.EqualFold(strings.TrimSpace(foundProfile.Region), req.Region) ||
			!strings.EqualFold(strings.TrimSpace(foundProfile.PostcodeArea), req.PostcodeArea)

	if locationChanged {
		foundProfile.Latitude = nil
		foundProfile.Longitude = nil
	}

	foundProfile.Bio = req.Bio
	foundProfile.Location = req.Location
	foundProfile.Country = req.Country
	foundProfile.City = req.City
	foundProfile.Region = req.Region
	foundProfile.PostcodeArea = req.PostcodeArea

	foundProfile.AvailabilityStatus = req.AvailabilityStatus
	foundProfile.TravelRadiusMiles = req.TravelRadiusMiles
	foundProfile.ReliabilityScore = calculateReliabilityScore(foundProfile)
	foundProfile.Badge = calculateCleanerBadge(foundProfile)
	foundProfile.YearsExperience = req.YearsExperience
	foundProfile.HourlyRate = req.HourlyRate
	foundProfile.ServicesOffered = req.ServicesOffered

	if locationChanged {
		if err := s.resolveProfileCoordinates(ctx, foundProfile); err != nil {
			return nil, err
		}
	}

	if err := s.repo.Update(ctx, foundProfile); err != nil {
		return nil, err
	}

	updatedProfile, err := s.repo.GetByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	s.CheckAndAwardProfileCompletion(ctx, userID)

	return updatedProfile, nil
}

func (s *Service) UpdateAvailabilityStatus(ctx context.Context, userID uint, status string) (*CleanerProfile, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	status = strings.TrimSpace(status)

	if !isAllowedAvailabilityStatus(status) {
		return nil, ErrInvalidAvailabilityStatus
	}

	if err := s.repo.UpdateAvailabilityStatus(
		ctx,
		userID,
		status,
	); err != nil {
		return nil, err
	}

	return s.repo.GetByUserID(ctx, userID)
}

func isAllowedAvailabilityStatus(status string) bool {
	if status == "available_immediately" {
		return true
	}

	if status == "weekends_only" {
		return true
	}

	if status == "evening_only" {
		return true
	}

	if status == "weekdays_only" {
		return true
	}

	if status == "part-time" {
		return true
	}

	if status == "full_time" {
		return true
	}

	if status == "not_available" {
		return true
	}

	return false
}

func (s *Service) UpdateVerificationStatus(ctx context.Context, userID uint, status string) (*CleanerProfile, error) {
	status = strings.TrimSpace(status)

	if !isAllowedVerificationStatus(status) {
		return nil, ErrInvalidVerificationState
	}

	verified := false

	if status == "verified" {
		verified = true
	}

	if err := s.repo.UpdateVerificationStatus(ctx, userID, status, verified); err != nil {
		return nil, err
	}

	return s.repo.GetByUserID(ctx, userID)
}

func isAllowedVerificationStatus(status string) bool {
	if status == "pending" {
		return true
	}

	if status == "verified" {
		return true
	}

	if status == "rejected" {
		return true
	}

	return false
}

func (s *Service) Search(ctx context.Context, req SearchProfilesRequest) ([]SearchProfilesResult, error) {
	req.Country = strings.TrimSpace(req.Country)
	req.City = strings.TrimSpace(req.City)
	req.Region = strings.TrimSpace(req.Region)
	req.PostcodeArea = strings.TrimSpace(req.PostcodeArea)
	req.AvailabilityStatus = strings.TrimSpace(req.AvailabilityStatus)
	req.ServicesOffered = strings.TrimSpace(req.ServicesOffered)

	profiles, err := s.repo.Search(ctx, req)
	if err != nil {
		return nil, err
	}

	results := make([]SearchProfilesResult, 0, len(profiles))

	for _, profile := range profiles {
		score := calculateMatchScore(profile, req)

		results = append(results, SearchProfilesResult{
			CleanerProfile: hideHomeAddress(profile),
			MatchScore:     score,
		})
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].MatchScore > results[j].MatchScore
	})

	return results, nil
}

func calculateMatchScore(profile CleanerProfile, req SearchProfilesRequest) int {
	score := 0

	if req.PostcodeArea != "" && strings.EqualFold(profile.PostcodeArea, req.PostcodeArea) {
		score += 30
	}

	if req.Region != "" && strings.EqualFold(profile.Region, req.Region) {
		score += 20
	}

	if req.City != "" && strings.EqualFold(profile.City, req.City) {
		score += 15
	}

	if req.AvailabilityStatus != "" && strings.EqualFold(profile.AvailabilityStatus, req.AvailabilityStatus) {
		score += 15
	}

	if req.ServicesOffered != "" && strings.Contains(
		strings.ToLower(profile.ServicesOffered),
		strings.ToLower(req.ServicesOffered),
	) {
		score += 15
	}

	if profile.IsVerified {
		score += 15
	}

	if profile.YearsExperience >= 3 {
		score += 5
	}

	if req.MaxHourlyRate > 0 && profile.HourlyRate <= req.MaxHourlyRate {
		score += 5
	}

	return score
}

func calculateReliabilityScore(profile *CleanerProfile) int {
	score := 0

	if profile.IsVerified {
		score += 25
	}

	if profile.JobsCompleted >= 1 {
		score += 20
	}

	if profile.JobsCompleted >= 10 {
		score += 20
	}

	if profile.JobsCancelled == 0 {
		score += 20
	}

	if profile.ResponseRate >= 80 {
		score += 20
	}

	if score > 100 {
		score = 100
	}

	return score
}

func calculateCleanerBadge(profile *CleanerProfile) string {
	if profile.JobsCompleted >= 100 && profile.ReliabilityScore >= 90 {
		return "Elite Cleaner"
	}

	if profile.JobsCompleted >= 25 && profile.ReliabilityScore >= 80 {
		return "Trusted Cleaner"
	}

	if profile.ResponseRate >= 90 {
		return "Fast Responder"
	}

	if strings.Contains(strings.ToLower(profile.ServicesOffered), "airbnb") {
		return "Airbnb Specialist"
	}

	if profile.IsVerified {
		return "Verified Cleaner"
	}

	return "New Cleaner"
}

func (s *Service) IncrementJobsCompleted(ctx context.Context, userID uint) error {
	if userID == 0 {
		return ErrInvalidInput
	}

	if err := s.repo.IncrementJobsCompleted(ctx, userID); err != nil {
		return err
	}

	return s.repo.RecalculateReputation(ctx, userID)
}

func (s *Service) IncrementJobsCancelled(ctx context.Context, userID uint) error {
	if userID == 0 {
		return ErrInvalidInput
	}

	if err := s.repo.IncrementJobsCancelled(ctx, userID); err != nil {
		return err
	}

	return s.repo.RecalculateReputation(ctx, userID)
}

func (s *Service) GetCompletedJobs(ctx context.Context, userID uint) ([]JobHistoryItem, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	return s.repo.GetCompletedJobs(ctx, userID)
}

func (s *Service) GetCancelledJobs(ctx context.Context, userID uint) ([]JobHistoryItem, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	return s.repo.GetCancelledJobs(ctx, userID)
}

func (s *Service) resolveProfileCoordinates(ctx context.Context, profile *CleanerProfile) error {
	if s.locationResolver == nil {
		return nil
	}

	country := geolocation.NormalizeCountryCode(profile.Country)
	postcode := geolocation.NormalizePostalCode(profile.PostcodeArea)

	if postcode == "" || strings.EqualFold(postcode, "unknown") {
		return nil
	}

	location, err := s.locationResolver.Resolve(
		ctx,
		country,
		postcode,
	)
	if err != nil {
		return err
	}

	latitude := location.Coordinates.Latitude
	longitude := location.Coordinates.Longitude

	profile.Latitude = &latitude
	profile.Longitude = &longitude

	return nil
}

func calculateNewOnJobiraStatus(
	profile *CleanerProfile,
	now time.Time,
) NewOnJobiraStatus {
	if profile == nil || profile.CreatedAt.IsZero() {
		return NewOnJobiraStatus{}
	}

	daysOnJobira := int(
		now.Sub(profile.CreatedAt).Hours() / 24,
	)

	if daysOnJobira < 0 {
		daysOnJobira = 0
	}

	isNew := daysOnJobira < 30 &&
		profile.JobsCompleted < 3

	label := ""
	if isNew {
		label = "New on Jobira"
	}

	return NewOnJobiraStatus{
		IsNew:         isNew,
		Label:         label,
		JoinedAt:      profile.CreatedAt,
		DaysOnJobira:  daysOnJobira,
		JobsCompleted: profile.JobsCompleted,
	}
}

func (s *Service) GetFullHistory(ctx context.Context, userID uint) ([]JobHistoryItem, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	return s.repo.GetFullHistory(ctx, userID)
}

func (s *Service) GetNewOnJobiraStatus(ctx context.Context, userID uint) (*NewOnJobiraStatus, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	reader, ok := s.repo.(interface {
		GetDiscoverableByUserID(context.Context, uint) (*CleanerProfile, error)
	})

	if !ok {
		return nil, ErrProfileNotFound
	}

	profile, err := reader.GetDiscoverableByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	status := calculateNewOnJobiraStatus(
		profile,
		time.Now(),
	)

	return &status, nil
}

func calculateProfilesStrength(profile *CleanerProfile, portfolioPhotoCount int) ProfileStrength {
	if profile == nil {
		return ProfileStrength{
			Items: []ProfileStrengthItem{},
		}
	}
	items := []ProfileStrengthItem{
		{
			Code:      "bio",
			Label:     "Add your bio",
			Completed: strings.TrimSpace(profile.Bio) != "",
			Points:    10,
		},
		{
			Code:      "location",
			Label:     "Add your location",
			Completed: strings.TrimSpace(profile.Location) != "",
			Points:    15,
		},
		{
			Code:      "services",
			Label:     "Add your cleaning services",
			Completed: strings.TrimSpace(profile.ServicesOffered) != "",
			Points:    15,
		},
		{
			Code:  "availability",
			Label: "Set your availability",
			Completed: strings.TrimSpace(profile.AvailabilityStatus) != "" &&
				profile.AvailabilityStatus != "not_available",
			Points: 10,
		},
		{
			Code:      "hourly_rate",
			Label:     "Add your hourly rate",
			Completed: profile.HourlyRate > 0,
			Points:    10,
		},
		{
			Code:      "experience",
			Label:     "Add your experience",
			Completed: profile.YearsExperience > 0,
			Points:    10,
		},
		{
			Code:      "travel_radius",
			Label:     "Set your travel radius",
			Completed: profile.TravelRadiusMiles > 0,
			Points:    10,
		},
		{
			Code:      "portfolio",
			Label:     "Show your work",
			Completed: portfolioPhotoCount >= 3,
			Points:    20,
		},
	}

	percentage := 0
	completedItems := 0
	nextAction := ""

	for _, item := range items {
		if item.Completed {
			percentage += item.Points
			completedItems++
			continue
		}

		if nextAction == "" {
			nextAction = item.Label
		}
	}

	isComplete := percentage == 100

	if isComplete {
		nextAction = "Your profile is complete"
	}

	return ProfileStrength{
		Percentage: percentage,

		CompletedItems: completedItems,
		TotalItems:     len(items),

		Items: items,

		NextAction: nextAction,

		IsComplete: isComplete,
	}
}
