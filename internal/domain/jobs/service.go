package jobs

import (
	"context"
	"strings"

	subscriptionaccess "github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
	usagedomain "github.com/rodrigueghenda/jobira/internal/domain/subscriptions/usage"

	"github.com/rodrigueghenda/jobira/internal/domain/geolocation"
)

type CompanyAuthorizer interface {
	CanManageCompany(ctx context.Context, companyID uint, userID uint) (bool, error)
}

type Service struct {
	repo               Repository
	usageService       *usagedomain.Service
	subscriptionAccess *subscriptionaccess.Service
	CompanyAuthorizer  CompanyAuthorizer
	geoResolver        geolocation.Resolver
}

func NewService(repo Repository, usageService *usagedomain.Service, subscriptionAccess *subscriptionaccess.Service, companyAuthorizers ...CompanyAuthorizer) *Service {
	var companyAuthorizer CompanyAuthorizer

	if len(companyAuthorizers) > 0 {
		companyAuthorizer = companyAuthorizers[0]
	}

	return &Service{
		repo:               repo,
		usageService:       usageService,
		subscriptionAccess: subscriptionAccess,
		CompanyAuthorizer:  companyAuthorizer,
	}
}

func (s *Service) SetGeoResolver(resolver geolocation.Resolver) {
	s.geoResolver = resolver
}

func (s *Service) resolveJobCoordinates(ctx context.Context, location string) (*float64, *float64) {
	if s.geoResolver == nil {
		return nil, nil
	}

	// Until jobs have a dedicated postcode field (handover decision 15a),
	// only geocode locations that contain a UK postcode.
	postcode, ok := geolocation.ExtractUKPostcode(location)
	if !ok {
		return nil, nil
	}

	resolved, err := s.geoResolver.Resolve(ctx, "GB", postcode)
	if err != nil || resolved == nil {
		return nil, nil
	}

	latitude := resolved.Coordinates.Latitude
	longitude := resolved.Coordinates.Longitude

	return &latitude, &longitude
}

func (s *Service) authorizeJobManagement(ctx context.Context, job *Job, userID uint, role string) error {
	if job == nil || userID == 0 {
		return ErrInvalidInput
	}

	if role == "admin" {
		return nil
	}

	if job.CompanyID == nil {
		if job.ClientID != userID {
			return ErrForbidden
		}

		return nil
	}

	if *job.CompanyID == 0 || s.CompanyAuthorizer == nil {
		return ErrForbidden
	}

	allowed, err := s.CompanyAuthorizer.CanManageCompany(
		ctx,
		*job.CompanyID,
		userID,
	)
	if err != nil {
		return err
	}

	if !allowed {
		return ErrForbidden
	}

	return nil
}

func (s *Service) Create(ctx context.Context, clientID uint, req CreateJobRequest) (*Job, error) {
	req.Title = strings.TrimSpace(req.Title)
	req.Description = strings.TrimSpace(req.Description)
	req.Location = strings.TrimSpace(req.Location)
	req.JobType = strings.TrimSpace(req.JobType)
	req.ListingType = strings.TrimSpace(req.ListingType)

	if clientID == 0 {
		return nil, ErrInvalidInput
	}

	if req.Title == "" || req.Description == "" || req.Location == "" || req.JobType == "" {
		return nil, ErrInvalidInput
	}

	if req.Budget < 0 {
		return nil, ErrInvalidInput
	}

	if req.ListingType == "" {
		req.ListingType = "shift"
	}

	if !isAllowedListingType(req.ListingType) {
		return nil, ErrInvalidInput
	}

	if req.CompanyID != nil {
		if *req.CompanyID == 0 || s.CompanyAuthorizer == nil {
			return nil, ErrForbidden
		}

		allowed, err := s.CompanyAuthorizer.CanManageCompany(
			ctx,
			*req.CompanyID,
			clientID,
		)
		if err != nil {
			return nil, err
		}

		if !allowed {
			return nil, ErrForbidden
		}
	}

	if s.usageService != nil {
		if err := s.usageService.CanPostJob(ctx, clientID); err != nil {
			return nil, err
		}
	}

	jobStatus := StatusOpen
	requiresPayment := false

	if s.subscriptionAccess != nil {
		access, err := s.subscriptionAccess.GetClientAccessStatus(
			ctx,
			clientID,
		)
		if err != nil {
			return nil, err
		}

		if !access.CanPostJob {
			jobStatus = StatusPendingPayment
			requiresPayment = true
		}
	}

	latitude, longitude := s.resolveJobCoordinates(ctx, req.Location)

	job := &Job{
		ClientID:    clientID,
		CompanyID:   req.CompanyID,
		Title:       req.Title,
		Description: req.Description,
		Location:    req.Location,
		Latitude:    latitude,
		Longitude:   longitude,
		JobType:     req.JobType,
		ListingType: req.ListingType,
		Budget:      req.Budget,
		Status:      jobStatus,
	}

	if err := s.repo.Create(ctx, job); err != nil {
		return nil, err
	}

	if s.subscriptionAccess != nil && !requiresPayment {
		if err := s.subscriptionAccess.IncrementJobsPostToday(ctx, clientID); err != nil {
			return nil, err
		}
	}

	if s.usageService != nil && !requiresPayment {
		if err := s.usageService.IncrementJobPostCount(ctx, clientID); err != nil {
			return nil, err
		}
	}

	return job, nil
}

func (s *Service) Duplicate(ctx context.Context, jobID uint, clientID uint) (*Job, error) {
	if jobID == 0 || clientID == 0 {
		return nil, ErrInvalidInput
	}

	existingJob, err := s.repo.GetByID(ctx, jobID)
	if err != nil {
		return nil, err
	}

	if err := s.authorizeJobManagement(ctx, existingJob, clientID, ""); err != nil {
		return nil, err
	}

	req := CreateJobRequest{
		CompanyID:   existingJob.CompanyID,
		Title:       existingJob.Title,
		Description: existingJob.Description,
		Location:    existingJob.Location,
		JobType:     existingJob.JobType,
		ListingType: existingJob.ListingType,
		Budget:      existingJob.Budget,
	}

	return s.Create(ctx, clientID, req)
}

func isAllowedListingType(value string) bool {
	if value == "job" {
		return true
	}

	if value == "shift" {
		return true
	}

	return false
}
func (s *Service) GetByID(ctx context.Context, id uint) (*Job, error) {
	if id == 0 {
		return nil, ErrInvalidInput
	}

	return s.repo.GetByID(ctx, id)
}

func (s *Service) List(ctx context.Context, page Page) ([]Job, error) {
	if page.Limit <= 0 {
		page.Limit = DefaultPageLimit
	}

	if page.Limit > MaxPageLimit {
		page.Limit = MaxPageLimit
	}

	if page.Offset < 0 {
		return nil, ErrInvalidInput
	}

	return s.repo.List(ctx, page)
}

func (s *Service) ListByClientID(ctx context.Context, clientID uint) ([]Job, error) {
	if clientID == 0 {
		return nil, ErrInvalidInput
	}

	return s.repo.ListByClientID(ctx, clientID)
}

func (s *Service) Update(ctx context.Context, id uint, clientID uint, role string, req UpdateJobRequest) (*Job, error) {
	if id == 0 || clientID == 0 {
		return nil, ErrInvalidInput
	}

	existingJob, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if err := s.authorizeJobManagement(ctx, existingJob, clientID, role); err != nil {
		return nil, err
	}

	req.Title = strings.TrimSpace(req.Title)
	req.Description = strings.TrimSpace(req.Description)
	req.Location = strings.TrimSpace(req.Location)
	req.JobType = strings.TrimSpace(req.JobType)
	req.ListingType = strings.TrimSpace(req.ListingType)
	req.Status = strings.TrimSpace(req.Status)

	if req.Title == "" || req.Description == "" || req.Location == "" || req.JobType == "" {
		return nil, ErrInvalidInput
	}

	if req.Budget < 0 {
		return nil, ErrInvalidInput
	}

	existingJob.Title = req.Title
	existingJob.Description = req.Description
	if existingJob.Location != req.Location {
		existingJob.Location = req.Location
		existingJob.Latitude, existingJob.Longitude =
			s.resolveJobCoordinates(ctx, req.Location)
	}
	existingJob.JobType = req.JobType
	existingJob.ListingType = req.ListingType
	existingJob.Budget = req.Budget

	if err := s.repo.Update(ctx, existingJob); err != nil {
		return nil, err
	}

	return existingJob, nil
}

func (s *Service) ChangeStatus(ctx context.Context, id uint, clientID uint, role string, status string) (*Job, error) {
	if id == 0 || clientID == 0 {
		return nil, ErrInvalidInput
	}

	status = strings.ToLower(strings.TrimSpace(status))

	if status == "" {
		return nil, ErrInvalidInput
	}

	existingJob, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if err := s.authorizeJobManagement(ctx, existingJob, clientID, role); err != nil {
		return nil, err
	}

	if !isAllowedStatusTransition(existingJob.Status, status) {
		return nil, ErrInvalidStatusTransition
	}

	existingJob.Status = status

	if err := s.repo.Update(ctx, existingJob); err != nil {
		return nil, err
	}

	return existingJob, nil
}
func isAllowedStatusTransition(currentStatus string, newStatus string) bool {
	currentStatus = strings.ToLower(strings.TrimSpace(currentStatus))
	newStatus = strings.ToLower(strings.TrimSpace(newStatus))

	switch currentStatus {
	case "open":
		return newStatus == "paused" || newStatus == "closed"

	case "paused":
		return newStatus == "open" || newStatus == "closed"

	default:
		return false
	}
}

func (s *Service) Delete(ctx context.Context, id uint, clientID uint, role string) error {
	if id == 0 || clientID == 0 {
		return ErrInvalidInput
	}

	existingJob, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return err
	}

	if err := s.authorizeJobManagement(ctx, existingJob, clientID, role); err != nil {
		return err
	}

	return s.repo.Delete(ctx, id)
}

func (s *Service) Search(ctx context.Context, req SearchJobRequest) ([]Job, error) {
	req.Location = strings.TrimSpace(req.Location)
	req.JobType = strings.TrimSpace(req.JobType)
	req.ListingType = strings.TrimSpace(req.ListingType)

	return s.repo.Search(ctx, req)
}

func (s *Service) ListForAdmin(ctx context.Context, filters AdminJobFilters) (*AdminJobListResponse, error) {
	filters.Search = strings.TrimSpace(filters.Search)
	filters.Status = strings.ToLower(strings.TrimSpace(filters.Status))
	filters.JobType = strings.TrimSpace(filters.JobType)
	filters.ListingType = strings.ToLower(strings.TrimSpace(filters.ListingType))

	if filters.Limit <= 0 {
		filters.Limit = 20
	}

	if filters.Limit > 100 {
		filters.Limit = 100
	}

	if filters.Offset < 0 {
		return nil, ErrInvalidInput
	}

	if filters.ListingType != "" &&
		!isAllowedListingType(filters.ListingType) {
		return nil, ErrInvalidInput
	}

	if filters.Status != "" {
		switch filters.Status {
		case "open", "paused", "closed":
		default:
			return nil, ErrInvalidInput
		}
	}

	jobs, total, err := s.repo.ListForAdmin(
		ctx,
		filters,
	)
	if err != nil {
		return nil, err
	}

	return &AdminJobListResponse{
		Jobs:   jobs,
		Total:  total,
		Limit:  filters.Limit,
		Offset: filters.Offset,
	}, nil
}
func (s *Service) PublishPaidJob(ctx context.Context, jobID uint) (*Job, error) {
	if jobID == 0 {
		return nil, ErrInvalidInput
	}

	job, err := s.repo.GetByID(ctx, jobID)
	if err != nil {
		return nil, err
	}

	if job.Status != StatusPendingPayment {
		return nil, ErrInvalidStatusTransition
	}

	job.Status = StatusOpen

	if err := s.repo.Update(ctx, job); err != nil {
		return nil, err
	}

	if s.subscriptionAccess != nil {
		if err := s.subscriptionAccess.IncrementJobsPostToday(
			ctx,
			job.ClientID,
		); err != nil {
			return nil, err
		}
	}

	if s.usageService != nil {
		if err := s.usageService.IncrementJobPostCount(
			ctx,
			job.ClientID,
		); err != nil {
			return nil, err
		}
	}

	return job, nil
}
