package jobs

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/lib/pq"
	propertyprofiles "github.com/rodrigueghenda/jobira/internal/domain/propertyprofiles"
	subscriptionaccess "github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
	usagedomain "github.com/rodrigueghenda/jobira/internal/domain/subscriptions/usage"

	"github.com/rodrigueghenda/jobira/internal/domain/geolocation"
)

type PropertyAuthorizer interface {
	GetByID(ctx context.Context, requesterID uint, propertyID uint) (*propertyprofiles.Property, error)
}
type CompanyAuthorizer interface {
	CanManageCompany(ctx context.Context, companyID uint, userID uint) (bool, error)
}

type Service struct {
	repo               Repository
	usageService       *usagedomain.Service
	subscriptionAccess *subscriptionaccess.Service
	CompanyAuthorizer  CompanyAuthorizer
	PropertyAuthorizer PropertyAuthorizer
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

func (s *Service) SetPropertyAuthorizer(authorizer PropertyAuthorizer) {
	s.PropertyAuthorizer = authorizer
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

func (s *Service) validateJobProperty(
	ctx context.Context,
	requesterID uint,
	companyID *uint,
	propertyID *uint,
) error {
	if propertyID == nil {
		return nil
	}

	if requesterID == 0 || *propertyID == 0 {
		return ErrInvalidInput
	}

	if s.PropertyAuthorizer == nil {
		return ErrForbidden
	}

	property, err := s.PropertyAuthorizer.GetByID(
		ctx,
		requesterID,
		*propertyID,
	)
	if err != nil {
		if errors.Is(err, propertyprofiles.ErrInvalidInput) {
			return ErrInvalidInput
		}
		if errors.Is(err, propertyprofiles.ErrPropertyNotFound) ||
			errors.Is(err, propertyprofiles.ErrPropertyInactive) ||
			errors.Is(err, propertyprofiles.ErrForbidden) {
			return ErrForbidden
		}
		return err
	}

	if property == nil || !property.IsActive {
		return ErrForbidden
	}

	if !sameOptionalUint(property.CompanyID, companyID) {
		return ErrForbidden
	}

	return nil
}
func (s *Service) authorizeIdempotentRetry(
	ctx context.Context,
	requesterID uint,
	req CreateJobRequest,
) error {
	if req.CompanyID != nil {
		if *req.CompanyID == 0 || s.CompanyAuthorizer == nil {
			return ErrForbidden
		}

		allowed, err := s.CompanyAuthorizer.CanManageCompany(
			ctx,
			*req.CompanyID,
			requesterID,
		)
		if err != nil {
			return err
		}

		if !allowed {
			return ErrForbidden
		}
	}

	return s.authorizeNewJobPurpose(ctx, requesterID, req)
}
func (s *Service) Create(ctx context.Context, clientID uint, req CreateJobRequest) (*Job, error) {
	req.Title = strings.TrimSpace(req.Title)
	req.Description = strings.TrimSpace(req.Description)
	req.Location = strings.TrimSpace(req.Location)
	req.JobType = strings.TrimSpace(req.JobType)
	req.ListingType = strings.TrimSpace(req.ListingType)
	req.JobPurpose = strings.TrimSpace(req.JobPurpose)

	if req.VacancyCount == 0 {
		req.VacancyCount = 1
	}

	if req.VacancyCount < 1 {
		return nil, ErrInvalidInput
	}

	if req.VacancyCount > 1 &&
		(req.JobPurpose != "recruitment" || req.ListingType != "job") {
		return nil, ErrInvalidInput
	}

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

	if req.IdempotencyKey != nil {
		key := strings.TrimSpace(*req.IdempotencyKey)

		if key == "" || len(key) > 128 {
			return nil, ErrInvalidInput
		}

		req.IdempotencyKey = &key
	}

	var requestHash *string

	if req.IdempotencyKey != nil {
		hash, err := hashJobRequest(req)
		if err != nil {
			return nil, err
		}

		requestHash = &hash
	}

	if req.IdempotencyKey != nil {
		if lookupRepo, ok := s.repo.(interface {
			GetByIdempotencyKey(
				context.Context,
				uint,
				string,
			) (*Job, error)
		}); ok {
			existing, err := lookupRepo.GetByIdempotencyKey(
				ctx,
				clientID,
				*req.IdempotencyKey,
			)

			if err == nil {
				if existing.IdempotencyRequestHash != nil {
					if requestHash == nil ||
						*existing.IdempotencyRequestHash != *requestHash {
						return nil, ErrIdempotencyConflict
					}
				} else if !sameJobRequest(existing, req) {
					return nil, ErrIdempotencyConflict
				}
				if err := s.authorizeIdempotentRetry(ctx, clientID, req); err != nil {
					return nil, err
				}

				return existing, nil
			}

			if !errors.Is(err, ErrJobNotFound) {
				return nil, err
			}
		}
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

	_, transactionalRepository := s.repo.(*SQLRepository)
	if !transactionalRepository || req.CompanyID == nil {
		if err := s.validateJobProperty(
			ctx,
			clientID,
			req.CompanyID,
			req.PropertyID,
		); err != nil {
			return nil, err
		}
	}
	if err := s.authorizeNewJobPurpose(ctx, clientID, req); err != nil {
		return nil, err
	}

	jobStatus := StatusOpen
	requiresPayment := false

	if s.usageService != nil {
		if err := s.usageService.CanPostJob(ctx, clientID); err != nil {
			if s.subscriptionAccess == nil ||
				!errors.Is(err, usagedomain.ErrJobPostLimitReached) {
				return nil, err
			}

			jobStatus = StatusPendingPayment
			requiresPayment = true
		}
	}

	if s.subscriptionAccess != nil {
		access, err := s.subscriptionAccess.GetClientAccessStatus(
			ctx,
			clientID,
		)
		if err != nil {
			return nil, err
		}

		if access == nil {
			return nil, ErrInvalidInput
		}

		// The current access service is authoritative when configured.
		// Legacy allowance exhaustion must not charge eligible subscribers.
		if access.CanPostJob {
			jobStatus = StatusOpen
			requiresPayment = false
		} else {
			jobStatus = StatusPendingPayment
			requiresPayment = true
		}
	}

	latitude, longitude := s.resolveJobCoordinates(ctx, req.Location)

	job := &Job{
		ClientID:               clientID,
		VacancyCount:           req.VacancyCount,
		RemainingVacancies:     req.VacancyCount,
		CompanyID:              req.CompanyID,
		PropertyID:             req.PropertyID,
		Title:                  req.Title,
		Description:            req.Description,
		Location:               req.Location,
		Latitude:               latitude,
		Longitude:              longitude,
		JobType:                req.JobType,
		ListingType:            req.ListingType,
		JobPurpose:             req.JobPurpose,
		RequiresRightToWork:    req.RequiresRightToWork,
		Budget:                 req.Budget,
		Status:                 jobStatus,
		RepostedFromJobID:      req.RepostedFromJobID,
		IdempotencyKey:         req.IdempotencyKey,
		IdempotencyRequestHash: requestHash,
	}

	if transactionalRepo, ok := s.repo.(interface {
		CreateWithPostingUsage(
			ctx context.Context, job *Job, countDaily bool, countUsage bool,
		) error
	}); ok {
		countDaily := s.subscriptionAccess != nil && !requiresPayment
		countUsage := s.usageService != nil && !requiresPayment

		if _, ok := s.repo.(interface {
			EnforcesTransactionalPostingAllowance() bool
		}); ok {
			if s.repo.(interface {
				EnforcesTransactionalPostingAllowance() bool
			}).EnforcesTransactionalPostingAllowance() {
				countDaily = s.subscriptionAccess != nil
				countUsage = s.usageService != nil
			}
		}

		err := transactionalRepo.CreateWithPostingUsage(
			ctx, job, countDaily, countUsage,
		)
		if err != nil {
			if req.IdempotencyKey != nil {
				var pqErr *pq.Error

				if errors.As(err, &pqErr) &&
					pqErr.Code == "23505" &&
					pqErr.Constraint == "idx_jobs_client_idempotency" {

					if lookupRepo, ok := s.repo.(interface {
						GetByIdempotencyKey(
							context.Context,
							uint,
							string,
						) (*Job, error)
					}); ok {
						existing, lookupErr := lookupRepo.GetByIdempotencyKey(
							ctx,
							clientID,
							*req.IdempotencyKey,
						)

						if lookupErr != nil {
							return nil, lookupErr
						}

						if existing.IdempotencyRequestHash != nil {
							if requestHash == nil ||
								*existing.IdempotencyRequestHash != *requestHash {
								return nil, ErrIdempotencyConflict
							}
						} else if !sameJobRequest(existing, req) {
							// Compatibility with jobs created before fingerprint storage.
							return nil, ErrIdempotencyConflict
						}

						if err := s.authorizeIdempotentRetry(ctx, clientID, req); err != nil {
							return nil, err
						}

						return existing, nil
					}
				}
			}

			return nil, err
		}
		return job, nil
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

func (s *Service) Duplicate(ctx context.Context, jobID uint, clientID uint, keys ...string) (*Job, error) {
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
		CompanyID:           existingJob.CompanyID,
		PropertyID:          existingJob.PropertyID,
		Title:               existingJob.Title,
		Description:         existingJob.Description,
		Location:            existingJob.Location,
		JobType:             existingJob.JobType,
		ListingType:         existingJob.ListingType,
		JobPurpose:          existingJob.JobPurpose,
		RequiresRightToWork: existingJob.RequiresRightToWork,
		Budget:              existingJob.Budget,
		RepostedFromJobID:   &existingJob.ID,
	}

	if len(keys) > 0 {
		key := keys[0]
		req.IdempotencyKey = &key
	}

	newJob, err := s.Create(ctx, clientID, req)
	if err != nil {
		return nil, err
	}

	newJob.RepostedFromJobID = &existingJob.ID

	return newJob, nil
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

	if existingJob == nil {
		return nil, ErrForbidden
	}

	expectedStatus := existingJob.Status
	expectedUpdatedAt := existingJob.UpdatedAt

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

	effectivePropertyID := existingJob.PropertyID
	if req.PropertyID.Present {
		effectivePropertyID = req.PropertyID.Value
	}

	if err := s.authorizeJobMutationPurposeAs(
		ctx,
		clientID,
		existingJob,
		req.JobPurpose,
		req.ListingType,
		req.JobType,
		effectivePropertyID,
		role == "admin",
	); err != nil {
		return nil, err
	}
	if req.RequiresRightToWork != nil {
		existingJob.RequiresRightToWork = *req.RequiresRightToWork
	}

	if req.PropertyID.Present {
		_, transactionalRepository := s.repo.(*SQLRepository)

		if !transactionalRepository ||
			(role != "admin" && existingJob.CompanyID == nil) {
			if err := s.validateJobProperty(
				ctx,
				clientID,
				existingJob.CompanyID,
				req.PropertyID.Value,
			); err != nil {
				return nil, err
			}
		}

		existingJob.PropertyID = req.PropertyID.Value
		existingJob.propertyIDChanged = true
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

	if err := s.updateJobProtectedAs(ctx, clientID, existingJob, expectedStatus, expectedUpdatedAt, true); err != nil {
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

	if existingJob == nil {
		return nil, ErrForbidden
	}

	expectedStatus := existingJob.Status
	expectedUpdatedAt := existingJob.UpdatedAt

	if err := s.authorizeJobManagement(ctx, existingJob, clientID, role); err != nil {
		return nil, err
	}

	if !isAllowedStatusTransition(existingJob.Status, status) {
		return nil, ErrInvalidStatusTransition
	}

	if status == StatusOpen {
		if err := s.authorizeJobMutationPurposeAs(
			ctx,
			clientID,
			existingJob,
			nil,
			existingJob.ListingType,
			existingJob.JobType,
			existingJob.PropertyID,
			role == "admin",
		); err != nil {
			return nil, err
		}
	}

	existingJob.Status = status

	if err := s.updateJobProtectedAs(ctx, clientID, existingJob, expectedStatus, expectedUpdatedAt, status == StatusOpen); err != nil {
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

	if repository, ok := s.repo.(interface {
		DeleteAs(context.Context, uint, uint) error
	}); ok {
		return repository.DeleteAs(ctx, clientID, id)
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
func (s *Service) PublishPaidJob(
	ctx context.Context,
	jobID uint,
) (*Job, error) {
	if ctx == nil || jobID == 0 {
		return nil, ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	publisher, ok := s.repo.(interface {
		PublishPaidJobAtomic(
			context.Context,
			uint,
			bool,
			bool,
		) (*Job, error)
	})

	if !ok {
		return nil, ErrPaidPublicationUnavailable
	}

	job, err := publisher.PublishPaidJobAtomic(
		ctx,
		jobID,
		s.subscriptionAccess != nil,
		s.usageService != nil,
	)

	if err != nil {
		return nil, err
	}

	if job == nil ||
		job.ID != jobID ||
		job.Status != StatusOpen {
		return nil, ErrInvalidStatusTransition
	}

	return job, nil
}

func (s *Service) updateJobProtected(
	ctx context.Context,
	job *Job,
	expectedStatus string,
	expectedUpdatedAt time.Time,
) error {
	publisher, ok := s.repo.(interface {
		UpdateProtected(
			context.Context,
			*Job,
			string,
			time.Time,
		) error
	})

	if !ok {
		return ErrProtectedJobUpdateUnavailable
	}

	return publisher.UpdateProtected(
		ctx,
		job,
		expectedStatus,
		expectedUpdatedAt,
	)
}

func (s *Service) updateJobProtectedAs(
	ctx context.Context,
	actorID uint,
	job *Job,
	expectedStatus string,
	expectedUpdatedAt time.Time,
	requirePublishingEligibility bool,
) error {
	if repository, ok := s.repo.(interface {
		UpdateProtectedAs(
			context.Context,
			uint,
			*Job,
			string,
			time.Time,
			bool,
		) error
	}); ok {
		return repository.UpdateProtectedAs(
			ctx,
			actorID,
			job,
			expectedStatus,
			expectedUpdatedAt,
			requirePublishingEligibility,
		)
	}

	return s.updateJobProtected(
		ctx, job,
		expectedStatus, expectedUpdatedAt,
	)
}

func (s *Service) GetPublicByID(
	ctx context.Context,
	id uint,
) (*Job, error) {
	if id == 0 {
		return nil, ErrInvalidInput
	}

	reader, ok := s.repo.(interface {
		GetPublicByID(context.Context, uint) (*Job, error)
	})

	if !ok {
		return nil, ErrJobNotFound
	}

	return reader.GetPublicByID(ctx, id)
}
