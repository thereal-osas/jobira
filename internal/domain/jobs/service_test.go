package jobs

import (
	"context"
	"errors"
	"testing"
	"time"
)

type MockRepository struct {
	CreateFunc         func(ctx context.Context, job *Job) error
	GetByIDFunc        func(ctx context.Context, id uint) (*Job, error)
	ListFunc           func(ctx context.Context, page Page) ([]Job, error)
	ListByClientIDFunc func(ctx context.Context, clientID uint) ([]Job, error)
	UpdateFunc         func(ctx context.Context, job *Job) error
	DeleteFunc         func(ctx context.Context, id uint) error
	SearchFunc         func(ctx context.Context, req SearchJobRequest) ([]Job, error)
	ListForAdminFunc   func(ctx context.Context, filters AdminJobFilters) ([]Job, int, error)
}

func (m *MockRepository) Create(ctx context.Context, job *Job) error {
	if m.CreateFunc != nil {
		return m.CreateFunc(ctx, job)
	}
	return nil
}

func (m *MockRepository) GetByID(ctx context.Context, id uint) (*Job, error) {
	if m.GetByIDFunc != nil {
		return m.GetByIDFunc(ctx, id)
	}
	return nil, nil
}

func (m *MockRepository) ListForAdmin(ctx context.Context, filters AdminJobFilters) ([]Job, int, error) {
	if m.ListForAdminFunc != nil {
		return m.ListForAdminFunc(
			ctx,
			filters,
		)
	}

	return []Job{}, 0, nil
}

func (m *MockRepository) List(ctx context.Context, page Page) ([]Job, error) {
	if m.ListFunc != nil {
		return m.ListFunc(ctx, page)
	}
	return nil, nil
}

func (m *MockRepository) ListByClientID(ctx context.Context, clientID uint) ([]Job, error) {
	if m.ListByClientIDFunc != nil {
		return m.ListByClientIDFunc(ctx, clientID)
	}
	return nil, nil
}

func (m *MockRepository) Update(ctx context.Context, job *Job) error {
	if m.UpdateFunc != nil {
		return m.UpdateFunc(ctx, job)
	}
	return nil
}

func (m *MockRepository) Delete(ctx context.Context, id uint) error {
	if m.DeleteFunc != nil {
		return m.DeleteFunc(ctx, id)
	}
	return nil
}

func (m *MockRepository) Search(ctx context.Context, req SearchJobRequest) ([]Job, error) {
	if m.SearchFunc != nil {
		return m.SearchFunc(ctx, req)
	}
	return nil, nil
}

type MockCompanyAuthorizer struct {
	CanManageCompanyFunc func(
		ctx context.Context,
		companyID uint,
		userID uint,
	) (bool, error)
}

func (m *MockCompanyAuthorizer) CanManageCompany(
	ctx context.Context,
	companyID uint,
	userID uint,
) (bool, error) {
	if m.CanManageCompanyFunc != nil {
		return m.CanManageCompanyFunc(ctx, companyID, userID)
	}

	return false, nil
}

func TestNewService(t *testing.T) {
	repo := &MockRepository{}

	service := NewService(repo, nil, nil)

	if service == nil {
		t.Fatal("expected service")
	}

	if service.repo != repo {
		t.Fatal("expected repository to be assigned")
	}

	if service.usageService != nil {
		t.Fatal("expected nil usage service")
	}

	if service.subscriptionAccess != nil {
		t.Fatal("expected nil subscription access")
	}
}

func TestService_Create_Success(t *testing.T) {
	repo := &MockRepository{
		CreateFunc: func(ctx context.Context, job *Job) error {
			job.ID = 10
			return nil
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.Create(context.Background(), 5, CreateJobRequest{
		Title:       "Domestic cleaner",
		Description: "Clean a two-bedroom flat",
		Location:    "East London",
		JobPurpose:  "personal_cleaning",
		JobType:     "domestic",
		ListingType: "shift",
		Budget:      80,
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if job == nil {
		t.Fatal("expected job")
	}

	if job.ID != 10 {
		t.Fatalf("expected job ID 10, got %d", job.ID)
	}

	if job.ClientID != 5 {
		t.Fatalf("expected client ID 5, got %d", job.ClientID)
	}

	if job.Status != "open" {
		t.Fatalf("expected open status, got %q", job.Status)
	}

	if job.ListingType != "shift" {
		t.Fatalf("expected listing type shift, got %q", job.ListingType)
	}
}

func TestService_Create_TrimsInput(t *testing.T) {
	repo := &MockRepository{
		CreateFunc: func(ctx context.Context, job *Job) error {
			if job.Title != "Domestic cleaner" {
				t.Fatalf("unexpected title %q", job.Title)
			}

			if job.Description != "Clean a flat" {
				t.Fatalf("unexpected description %q", job.Description)
			}

			if job.Location != "London" {
				t.Fatalf("unexpected location %q", job.Location)
			}

			if job.JobType != "domestic" {
				t.Fatalf("unexpected job type %q", job.JobType)
			}

			if job.ListingType != "shift" {
				t.Fatalf("unexpected listing type %q", job.ListingType)
			}

			return nil
		},
	}

	service := NewService(repo, nil, nil)

	_, err := service.Create(context.Background(), 5, CreateJobRequest{
		Title:       "  Domestic cleaner  ",
		Description: "  Clean a flat  ",
		Location:    "  London  ",
		JobPurpose:  "personal_cleaning",
		JobType:     "  domestic  ",
		ListingType: "  shift  ",
		Budget:      50,
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestService_Duplicate_Success(t *testing.T) {
	original := &Job{
		ID:          12,
		ClientID:    5,
		Title:       "Domestic cleaner needed",
		Description: "Clean a two-bedroom flat",
		Location:    "East London",
		JobPurpose:  "personal_cleaning",
		JobType:     "domestic",
		ListingType: "shift",
		Budget:      80,
		Status:      "closed",
	}

	createCalled := false

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			if id != 12 {
				t.Fatalf("expected original job ID 12, got %d", id)
			}

			return original, nil
		},
		CreateFunc: func(ctx context.Context, job *Job) error {
			createCalled = true

			if job.ClientID != 5 {
				t.Fatalf("expected client ID 5, got %d", job.ClientID)
			}

			if job.Title != original.Title {
				t.Fatalf(
					"expected title %q, got %q",
					original.Title,
					job.Title,
				)
			}

			if job.Description != original.Description {
				t.Fatalf(
					"expected description %q, got %q",
					original.Description,
					job.Description,
				)
			}

			if job.Location != original.Location {
				t.Fatalf(
					"expected location %q, got %q",
					original.Location,
					job.Location,
				)
			}

			if job.JobType != original.JobType {
				t.Fatalf(
					"expected job type %q, got %q",
					original.JobType,
					job.JobType,
				)
			}

			if job.ListingType != original.ListingType {
				t.Fatalf(
					"expected listing type %q, got %q",
					original.ListingType,
					job.ListingType,
				)
			}

			if job.Budget != original.Budget {
				t.Fatalf(
					"expected budget %d, got %d",
					original.Budget,
					job.Budget,
				)
			}

			if job.Status != "open" {
				t.Fatalf(
					"expected duplicated job status open, got %q",
					job.Status,
				)
			}

			job.ID = 99

			return nil
		},
	}

	service := NewService(repo, nil, nil)

	duplicatedJob, err := service.Duplicate(
		context.Background(),
		12,
		5,
	)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if !createCalled {
		t.Fatal("expected repository Create to be called")
	}

	if duplicatedJob == nil {
		t.Fatal("expected duplicated job")
	}

	if duplicatedJob.ID != 99 {
		t.Fatalf(
			"expected duplicated job ID 99, got %d",
			duplicatedJob.ID,
		)
	}

	if duplicatedJob.ID == original.ID {
		t.Fatal("expected duplicated job to have a fresh ID")
	}

	if duplicatedJob.Status != "open" {
		t.Fatalf(
			"expected duplicated job status open, got %q",
			duplicatedJob.Status,
		)
	}

	if original.Status != "closed" {
		t.Fatalf(
			"expected original status to remain closed, got %q",
			original.Status,
		)
	}
}

func TestService_Duplicate_InvalidIDs(t *testing.T) {
	service := NewService(
		&MockRepository{},
		nil,
		nil,
	)

	tests := []struct {
		name     string
		jobID    uint
		clientID uint
	}{
		{
			name:     "zero job ID",
			jobID:    0,
			clientID: 5,
		},
		{
			name:     "zero client ID",
			jobID:    12,
			clientID: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			job, err := service.Duplicate(
				context.Background(),
				tc.jobID,
				tc.clientID,
			)

			if job != nil {
				t.Fatalf(
					"expected nil job, got %+v",
					job,
				)
			}

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf(
					"expected ErrInvalidInput, got %v",
					err,
				)
			}
		})
	}
}

func TestService_Duplicate_JobNotFound(t *testing.T) {
	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return nil, ErrJobNotFound
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.Duplicate(
		context.Background(),
		12,
		5,
	)

	if job != nil {
		t.Fatalf(
			"expected nil job, got %+v",
			job,
		)
	}

	if !errors.Is(err, ErrJobNotFound) {
		t.Fatalf(
			"expected ErrJobNotFound, got %v",
			err,
		)
	}
}

func TestService_Duplicate_GetByIDError(t *testing.T) {
	expected := errors.New("query failed")

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return nil, expected
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.Duplicate(
		context.Background(),
		12,
		5,
	)

	if job != nil {
		t.Fatalf(
			"expected nil job, got %+v",
			job,
		)
	}

	if !errors.Is(err, expected) {
		t.Fatalf(
			"expected %v, got %v",
			expected,
			err,
		)
	}
}

func TestService_Duplicate_Forbidden(t *testing.T) {
	createCalled := false

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return &Job{
				ID:       id,
				ClientID: 99,
			}, nil
		},
		CreateFunc: func(ctx context.Context, job *Job) error {
			createCalled = true
			return nil
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.Duplicate(
		context.Background(),
		12,
		5,
	)

	if job != nil {
		t.Fatalf(
			"expected nil job, got %+v",
			job,
		)
	}

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf(
			"expected ErrForbidden, got %v",
			err,
		)
	}

	if createCalled {
		t.Fatal(
			"expected repository Create not to be called for another client's job",
		)
	}
}

func TestService_Duplicate_CreateError(t *testing.T) {
	expected := errors.New("create failed")

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return &Job{
				ID:          id,
				ClientID:    5,
				Title:       "Cleaner needed",
				Description: "Clean a flat",
				Location:    "London",
				JobPurpose:  "personal_cleaning",
				JobType:     "domestic",
				ListingType: "shift",
				Budget:      50,
				Status:      "closed",
			}, nil
		},
		CreateFunc: func(ctx context.Context, job *Job) error {
			return expected
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.Duplicate(
		context.Background(),
		12,
		5,
	)

	if job != nil {
		t.Fatalf(
			"expected nil job, got %+v",
			job,
		)
	}

	if !errors.Is(err, expected) {
		t.Fatalf(
			"expected %v, got %v",
			expected,
			err,
		)
	}
}

func TestService_Create_DefaultListingType(t *testing.T) {
	repo := &MockRepository{
		CreateFunc: func(ctx context.Context, job *Job) error {
			if job.ListingType != "shift" {
				t.Fatalf("expected default listing type shift, got %q", job.ListingType)
			}
			return nil
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.Create(context.Background(), 5, CreateJobRequest{
		Title:       "Cleaner needed",
		Description: "One-day cleaning shift",
		Location:    "London",
		JobPurpose:  "personal_cleaning",
		JobType:     "domestic",
		Budget:      60,
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if job.ListingType != "shift" {
		t.Fatalf("expected shift, got %q", job.ListingType)
	}
}

func TestService_Create_InvalidInput(t *testing.T) {
	service := NewService(&MockRepository{}, nil, nil)

	tests := []struct {
		name     string
		clientID uint
		request  CreateJobRequest
	}{
		{
			name:     "zero client ID",
			clientID: 0,
			request: CreateJobRequest{
				Title:       "Cleaner",
				Description: "Clean flat",
				Location:    "London",
				JobPurpose:  "personal_cleaning",
				JobType:     "domestic",
			},
		},
		{
			name:     "missing title",
			clientID: 5,
			request: CreateJobRequest{
				Description: "Clean flat",
				Location:    "London",
				JobPurpose:  "personal_cleaning",
				JobType:     "domestic",
			},
		},
		{
			name:     "missing description",
			clientID: 5,
			request: CreateJobRequest{
				Title:      "Cleaner",
				Location:   "London",
				JobPurpose: "personal_cleaning",
				JobType:    "domestic",
			},
		},
		{
			name:     "missing location",
			clientID: 5,
			request: CreateJobRequest{
				Title:       "Cleaner",
				Description: "Clean flat",
				JobPurpose:  "personal_cleaning",
				JobType:     "domestic",
			},
		},
		{
			name:     "missing job type",
			clientID: 5,
			request: CreateJobRequest{
				Title:       "Cleaner",
				Description: "Clean flat",
				Location:    "London",
			},
		},
		{
			name:     "negative budget",
			clientID: 5,
			request: CreateJobRequest{
				Title:       "Cleaner",
				Description: "Clean flat",
				Location:    "London",
				JobPurpose:  "personal_cleaning",
				JobType:     "domestic",
				Budget:      -1,
			},
		},
		{
			name:     "invalid listing type",
			clientID: 5,
			request: CreateJobRequest{
				Title:       "Cleaner",
				Description: "Clean flat",
				Location:    "London",
				JobPurpose:  "personal_cleaning",
				JobType:     "domestic",
				ListingType: "contract",
				Budget:      50,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			job, err := service.Create(
				context.Background(),
				tc.clientID,
				tc.request,
			)

			if job != nil {
				t.Fatalf("expected nil job, got %+v", job)
			}

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput, got %v", err)
			}
		})
	}
}

func TestService_Create_RepositoryError(t *testing.T) {
	expected := errors.New("database unavailable")

	repo := &MockRepository{
		CreateFunc: func(ctx context.Context, job *Job) error {
			return expected
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.Create(context.Background(), 5, CreateJobRequest{
		Title:       "Cleaner",
		Description: "Clean flat",
		Location:    "London",
		JobPurpose:  "personal_cleaning",
		JobType:     "domestic",
		ListingType: "shift",
		Budget:      50,
	})

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func TestService_Create_CompanyJob_Authorized(t *testing.T) {
	companyID := uint(3)

	authorizer := &MockCompanyAuthorizer{
		CanManageCompanyFunc: func(
			ctx context.Context,
			gotCompanyID uint,
			userID uint,
		) (bool, error) {
			if gotCompanyID != companyID {
				t.Fatalf(
					"expected company ID %d, got %d",
					companyID,
					gotCompanyID,
				)
			}

			if userID != 12 {
				t.Fatalf("expected user ID 12, got %d", userID)
			}

			return true, nil
		},
	}

	repo := &MockRepository{
		CreateFunc: func(ctx context.Context, job *Job) error {
			if job.ClientID != 12 {
				t.Fatalf("expected client ID 12, got %d", job.ClientID)
			}

			if job.CompanyID == nil {
				t.Fatal("expected company ID")
			}

			if *job.CompanyID != companyID {
				t.Fatalf(
					"expected company ID %d, got %d",
					companyID,
					*job.CompanyID,
				)
			}

			job.ID = 50
			return nil
		},
	}

	service := NewService(repo, nil, nil, authorizer)

	job, err := service.Create(
		context.Background(),
		12,
		CreateJobRequest{
			CompanyID:   &companyID,
			Title:       "Temporary cleaner needed",
			Description: "Company cleaning shift",
			Location:    "London",
			JobPurpose:  "personal_cleaning",
			JobType:     "domestic",
			ListingType: "shift",
			Budget:      90,
		},
	)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if job == nil {
		t.Fatal("expected job")
	}

	if job.ID != 50 {
		t.Fatalf("expected job ID 50, got %d", job.ID)
	}

	if job.CompanyID == nil || *job.CompanyID != companyID {
		t.Fatalf("expected company ID %d, got %+v", companyID, job.CompanyID)
	}
}

func TestService_Create_CompanyJob_Forbidden(t *testing.T) {
	companyID := uint(3)
	createCalled := false

	authorizer := &MockCompanyAuthorizer{
		CanManageCompanyFunc: func(
			ctx context.Context,
			gotCompanyID uint,
			userID uint,
		) (bool, error) {
			if gotCompanyID != companyID {
				t.Fatalf(
					"expected company ID %d, got %d",
					companyID,
					gotCompanyID,
				)
			}

			return false, nil
		},
	}

	repo := &MockRepository{
		CreateFunc: func(ctx context.Context, job *Job) error {
			createCalled = true
			return nil
		},
	}

	service := NewService(repo, nil, nil, authorizer)

	job, err := service.Create(
		context.Background(),
		20,
		CreateJobRequest{
			CompanyID:   &companyID,
			Title:       "Temporary cleaner needed",
			Description: "Company cleaning shift",
			Location:    "London",
			JobPurpose:  "personal_cleaning",
			JobType:     "domestic",
			ListingType: "shift",
			Budget:      90,
		},
	)

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}

	if createCalled {
		t.Fatal("expected repository Create not to be called")
	}
}

func TestService_Create_CompanyJob_AuthorizerError(t *testing.T) {
	companyID := uint(3)
	expected := errors.New("company authorization failed")

	authorizer := &MockCompanyAuthorizer{
		CanManageCompanyFunc: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (bool, error) {
			return false, expected
		},
	}

	service := NewService(
		&MockRepository{},
		nil,
		nil,
		authorizer,
	)

	job, err := service.Create(
		context.Background(),
		12,
		CreateJobRequest{
			CompanyID:   &companyID,
			Title:       "Temporary cleaner needed",
			Description: "Company cleaning shift",
			Location:    "London",
			JobPurpose:  "personal_cleaning",
			JobType:     "domestic",
			ListingType: "shift",
			Budget:      90,
		},
	)

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func TestIsAllowedListingType(t *testing.T) {
	tests := []struct {
		value   string
		allowed bool
	}{
		{value: "job", allowed: true},
		{value: "shift", allowed: true},
		{value: "contract", allowed: false},
		{value: "", allowed: false},
	}

	for _, tc := range tests {
		result := isAllowedListingType(tc.value)

		if result != tc.allowed {
			t.Fatalf(
				"expected %q allowed=%v, got %v",
				tc.value,
				tc.allowed,
				result,
			)
		}
	}
}

func TestService_GetByID_Success(t *testing.T) {
	expected := &Job{
		ID:       12,
		ClientID: 5,
		Title:    "Cleaner needed",
	}

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			if id != 12 {
				t.Fatalf("expected ID 12, got %d", id)
			}
			return expected, nil
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.GetByID(context.Background(), 12)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if job != expected {
		t.Fatal("expected repository job")
	}
}

func TestService_GetByID_InvalidID(t *testing.T) {
	service := NewService(&MockRepository{}, nil, nil)

	job, err := service.GetByID(context.Background(), 0)

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_GetByID_RepositoryError(t *testing.T) {
	expected := errors.New("query failed")

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return nil, expected
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.GetByID(context.Background(), 12)

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func TestService_List_Success(t *testing.T) {
	expected := []Job{
		{ID: 1, Title: "First job"},
		{ID: 2, Title: "Second job"},
	}

	repo := &MockRepository{
		ListFunc: func(ctx context.Context, page Page) ([]Job, error) {
			return expected, nil
		},
	}

	service := NewService(repo, nil, nil)

	jobs, err := service.List(context.Background(), Page{})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(jobs) != 2 {
		t.Fatalf("expected 2 jobs, got %d", len(jobs))
	}
}

func TestService_List_RepositoryError(t *testing.T) {
	expected := errors.New("database unavailable")

	repo := &MockRepository{
		ListFunc: func(ctx context.Context, page Page) ([]Job, error) {
			return nil, expected
		},
	}

	service := NewService(repo, nil, nil)

	jobs, err := service.List(context.Background(), Page{})

	if jobs != nil {
		t.Fatalf("expected nil jobs, got %+v", jobs)
	}

	if !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func TestService_ListByClientID_Success(t *testing.T) {
	expected := []Job{
		{ID: 1, ClientID: 5},
		{ID: 2, ClientID: 5},
	}

	repo := &MockRepository{
		ListByClientIDFunc: func(ctx context.Context, clientID uint) ([]Job, error) {
			if clientID != 5 {
				t.Fatalf("expected client ID 5, got %d", clientID)
			}
			return expected, nil
		},
	}

	service := NewService(repo, nil, nil)

	jobs, err := service.ListByClientID(context.Background(), 5)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(jobs) != 2 {
		t.Fatalf("expected 2 jobs, got %d", len(jobs))
	}
}

func TestService_ListByClientID_InvalidID(t *testing.T) {
	service := NewService(&MockRepository{}, nil, nil)

	jobs, err := service.ListByClientID(context.Background(), 0)

	if jobs != nil {
		t.Fatalf("expected nil jobs, got %+v", jobs)
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_ListByClientID_RepositoryError(t *testing.T) {
	expected := errors.New("database unavailable")

	repo := &MockRepository{
		ListByClientIDFunc: func(ctx context.Context, clientID uint) ([]Job, error) {
			return nil, expected
		},
	}

	service := NewService(repo, nil, nil)

	jobs, err := service.ListByClientID(context.Background(), 5)

	if jobs != nil {
		t.Fatalf("expected nil jobs, got %+v", jobs)
	}

	if !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func TestService_Update_OwnerSuccess(t *testing.T) {
	existing := &Job{
		ID:          12,
		ClientID:    5,
		Title:       "Old title",
		Description: "Old description",
		Location:    "London",
		JobPurpose:  "personal_cleaning",
		JobType:     "domestic",
		ListingType: "shift",
		Budget:      50,
		Status:      "open",
	}

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return existing, nil
		},
		UpdateFunc: func(ctx context.Context, job *Job) error {
			if job.Title != "Updated title" {
				t.Fatalf("unexpected title %q", job.Title)
			}

			if job.Description != "Updated description" {
				t.Fatalf("unexpected description %q", job.Description)
			}

			if job.Location != "East London" {
				t.Fatalf("unexpected location %q", job.Location)
			}

			if job.Status != "open" {
				t.Fatalf(
					"expected normal Update to preserve status open, got %q",
					job.Status,
				)
			}

			return nil
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.Update(
		context.Background(),
		12,
		5,
		"user",
		UpdateJobRequest{
			Title:       "  Updated title  ",
			Description: "  Updated description  ",
			Location:    "  East London  ",
			JobType:     "  end_of_tenancy  ",
			ListingType: "  shift  ",
			Budget:      120,
			Status:      "  closed  ",
		},
	)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if job == nil {
		t.Fatal("expected updated job")
	}
	if job.Status != "open" {
		t.Fatalf(
			"expected status to remain open, got %q",
			job.Status,
		)
	}

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if job != existing {
		t.Fatal("expected updated existing job")
	}

	if job.Budget != 120 {
		t.Fatalf("expected budget 120, got %d", job.Budget)
	}

	if job.Status != "open" {
		t.Fatalf(
			"expected status to remain open, got %q",
			job.Status,
		)
	}
}

func TestService_Update_AdminSuccess(t *testing.T) {
	existing := &Job{
		ID:          12,
		ClientID:    99,
		JobPurpose:  "personal_cleaning",
		JobType:     "domestic",
		ListingType: "shift",
	}

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return existing, nil
		},
		UpdateFunc: func(ctx context.Context, job *Job) error {
			return nil
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.Update(
		context.Background(),
		12,
		1,
		"admin",
		UpdateJobRequest{
			Title:       "Updated",
			Description: "Updated description",
			Location:    "London",
			JobType:     "domestic",
			ListingType: "shift",
			Budget:      80,
			Status:      "open",
		},
	)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if job == nil {
		t.Fatal("expected updated job")
	}
}

func TestService_Update_InvalidIDs(t *testing.T) {
	service := NewService(&MockRepository{}, nil, nil)

	tests := []struct {
		id       uint
		clientID uint
	}{
		{id: 0, clientID: 5},
		{id: 12, clientID: 0},
	}

	for _, tc := range tests {
		job, err := service.Update(
			context.Background(),
			tc.id,
			tc.clientID,
			"user",
			UpdateJobRequest{},
		)

		if job != nil {
			t.Fatalf("expected nil job, got %+v", job)
		}

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput, got %v", err)
		}
	}
}

func TestService_Update_GetByIDError(t *testing.T) {
	expected := errors.New("query failed")

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return nil, expected
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.Update(
		context.Background(),
		12,
		5,
		"user",
		UpdateJobRequest{},
	)

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func TestService_Update_Forbidden(t *testing.T) {
	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return &Job{
				ID:       id,
				ClientID: 99,
			}, nil
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.Update(
		context.Background(),
		12,
		5,
		"user",
		UpdateJobRequest{},
	)

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

func TestService_Update_InvalidRequest(t *testing.T) {
	validJob := func() *Job {
		return &Job{
			ID:       12,
			ClientID: 5,
		}
	}

	tests := []struct {
		name    string
		request UpdateJobRequest
	}{
		{
			name: "missing title",
			request: UpdateJobRequest{
				Description: "Description",
				Location:    "London",
				JobType:     "domestic",
				Status:      "open",
			},
		},
		{
			name: "missing description",
			request: UpdateJobRequest{
				Title:    "Title",
				Location: "London",
				JobType:  "domestic",
				Status:   "open",
			},
		},
		{
			name: "missing location",
			request: UpdateJobRequest{
				Title:       "Title",
				Description: "Description",
				JobType:     "domestic",
				Status:      "open",
			},
		},
		{
			name: "missing job type",
			request: UpdateJobRequest{
				Title:       "Title",
				Description: "Description",
				Location:    "London",
				Status:      "open",
			},
		},

		{
			name: "negative budget",
			request: UpdateJobRequest{
				Title:       "Title",
				Description: "Description",
				Location:    "London",
				JobType:     "domestic",
				Status:      "open",
				Budget:      -1,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &MockRepository{
				GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
					return validJob(), nil
				},
			}

			service := NewService(repo, nil, nil)

			job, err := service.Update(
				context.Background(),
				12,
				5,
				"user",
				tc.request,
			)

			if job != nil {
				t.Fatalf("expected nil job, got %+v", job)
			}

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput, got %v", err)
			}
		})
	}
}

func TestService_Update_RepositoryError(t *testing.T) {
	expected := errors.New("update failed")

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return &Job{
				ID:          id,
				ClientID:    5,
				JobPurpose:  "personal_cleaning",
				JobType:     "domestic",
				ListingType: "shift",
			}, nil
		},
		UpdateFunc: func(ctx context.Context, job *Job) error {
			return expected
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.Update(
		context.Background(),
		12,
		5,
		"user",
		UpdateJobRequest{
			Title:       "Updated",
			Description: "Updated description",
			Location:    "London",
			JobType:     "domestic",
			ListingType: "shift",
			Budget:      50,
			Status:      "open",
		},
	)

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func TestService_ChangeStatus_OpenToPaused(t *testing.T) {
	existing := &Job{
		ID:       12,
		ClientID: 5,
		Status:   "open",
	}

	updateCalls := 0

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			if id != 12 {
				t.Fatalf("expected job ID 12, got %d", id)
			}

			return existing, nil
		},
		UpdateFunc: func(ctx context.Context, job *Job) error {
			updateCalls++

			if job.Status != "paused" {
				t.Fatalf("expected paused status, got %q", job.Status)
			}

			return nil
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.ChangeStatus(
		context.Background(),
		12,
		5,
		"user",
		"paused",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if job == nil {
		t.Fatal("expected updated job")
	}

	if job.Status != "paused" {
		t.Fatalf("expected paused status, got %q", job.Status)
	}

	if updateCalls != 1 {
		t.Fatalf("expected Update once, got %d", updateCalls)
	}
}

func TestService_ChangeStatus_PausedToOpen(t *testing.T) {
	existing := &Job{
		ID:          12,
		ClientID:    5,
		JobPurpose:  "personal_cleaning",
		JobType:     "domestic",
		ListingType: "shift",
		Status:      "paused",
	}

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return existing, nil
		},
		UpdateFunc: func(ctx context.Context, job *Job) error {
			if job.Status != "open" {
				t.Fatalf("expected open status, got %q", job.Status)
			}

			return nil
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.ChangeStatus(
		context.Background(),
		12,
		5,
		"user",
		"  OPEN  ",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if job == nil {
		t.Fatal("expected updated job")
	}

	if job.Status != "open" {
		t.Fatalf("expected open status, got %q", job.Status)
	}
}

func TestService_ChangeStatus_OpenToClosed(t *testing.T) {
	existing := &Job{
		ID:       12,
		ClientID: 5,
		Status:   "open",
	}

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return existing, nil
		},
		UpdateFunc: func(ctx context.Context, job *Job) error {
			return nil
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.ChangeStatus(
		context.Background(),
		12,
		5,
		"user",
		"closed",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if job == nil {
		t.Fatal("expected updated job")
	}

	if job.Status != "closed" {
		t.Fatalf("expected closed status, got %q", job.Status)
	}
}

func TestService_ChangeStatus_PausedToClosed(t *testing.T) {
	existing := &Job{
		ID:       12,
		ClientID: 5,
		Status:   "paused",
	}

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return existing, nil
		},
		UpdateFunc: func(ctx context.Context, job *Job) error {
			return nil
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.ChangeStatus(
		context.Background(),
		12,
		5,
		"user",
		"closed",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if job == nil {
		t.Fatal("expected updated job")
	}

	if job.Status != "closed" {
		t.Fatalf("expected closed status, got %q", job.Status)
	}
}

func TestService_ChangeStatus_AdminSuccess(t *testing.T) {
	existing := &Job{
		ID:       12,
		ClientID: 99,
		Status:   "open",
	}

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return existing, nil
		},
		UpdateFunc: func(ctx context.Context, job *Job) error {
			return nil
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.ChangeStatus(
		context.Background(),
		12,
		1,
		"admin",
		"paused",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if job == nil {
		t.Fatal("expected updated job")
	}

	if job.Status != "paused" {
		t.Fatalf("expected paused status, got %q", job.Status)
	}
}

func TestService_ChangeStatus_InvalidIDs(t *testing.T) {
	service := NewService(&MockRepository{}, nil, nil)

	tests := []struct {
		name     string
		jobID    uint
		clientID uint
	}{
		{
			name:     "zero job ID",
			jobID:    0,
			clientID: 5,
		},
		{
			name:     "zero client ID",
			jobID:    12,
			clientID: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			job, err := service.ChangeStatus(
				context.Background(),
				tc.jobID,
				tc.clientID,
				"user",
				"paused",
			)

			if job != nil {
				t.Fatalf("expected nil job, got %+v", job)
			}

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected ErrInvalidInput, got %v", err)
			}
		})
	}
}

func TestService_ChangeStatus_EmptyStatus(t *testing.T) {
	service := NewService(&MockRepository{}, nil, nil)

	job, err := service.ChangeStatus(
		context.Background(),
		12,
		5,
		"user",
		"   ",
	)

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_ChangeStatus_GetByIDError(t *testing.T) {
	expected := errors.New("query failed")

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return nil, expected
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.ChangeStatus(
		context.Background(),
		12,
		5,
		"user",
		"paused",
	)

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func TestService_ChangeStatus_Forbidden(t *testing.T) {
	updateCalled := false

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return &Job{
				ID:       id,
				ClientID: 99,
				Status:   "open",
			}, nil
		},
		UpdateFunc: func(ctx context.Context, job *Job) error {
			updateCalled = true
			return nil
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.ChangeStatus(
		context.Background(),
		12,
		5,
		"user",
		"paused",
	)

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}

	if updateCalled {
		t.Fatal("unauthorized user must not update job status")
	}
}

func TestService_ChangeStatus_ClosedCannotReopen(t *testing.T) {
	updateCalled := false

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return &Job{
				ID:       id,
				ClientID: 5,
				Status:   "closed",
			}, nil
		},
		UpdateFunc: func(ctx context.Context, job *Job) error {
			updateCalled = true
			return nil
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.ChangeStatus(
		context.Background(),
		12,
		5,
		"user",
		"open",
	)

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if !errors.Is(err, ErrInvalidStatusTransition) {
		t.Fatalf(
			"expected ErrInvalidStatusTransition, got %v",
			err,
		)
	}

	if updateCalled {
		t.Fatal("closed job must not be reopened")
	}
}

func TestService_ChangeStatus_SameStatusRejected(t *testing.T) {
	updateCalled := false

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return &Job{
				ID:       id,
				ClientID: 5,
				Status:   "open",
			}, nil
		},
		UpdateFunc: func(ctx context.Context, job *Job) error {
			updateCalled = true
			return nil
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.ChangeStatus(
		context.Background(),
		12,
		5,
		"user",
		"open",
	)

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if !errors.Is(err, ErrInvalidStatusTransition) {
		t.Fatalf(
			"expected ErrInvalidStatusTransition, got %v",
			err,
		)
	}

	if updateCalled {
		t.Fatal("same-status transition must not update repository")
	}
}

func TestService_ChangeStatus_UnknownStatusRejected(t *testing.T) {
	updateCalled := false

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return &Job{
				ID:       id,
				ClientID: 5,
				Status:   "open",
			}, nil
		},
		UpdateFunc: func(ctx context.Context, job *Job) error {
			updateCalled = true
			return nil
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.ChangeStatus(
		context.Background(),
		12,
		5,
		"user",
		"archived",
	)

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if !errors.Is(err, ErrInvalidStatusTransition) {
		t.Fatalf(
			"expected ErrInvalidStatusTransition, got %v",
			err,
		)
	}

	if updateCalled {
		t.Fatal("invalid transition must not update repository")
	}
}

func TestService_ChangeStatus_UpdateError(t *testing.T) {
	expected := errors.New("update failed")

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return &Job{
				ID:       id,
				ClientID: 5,
				Status:   "open",
			}, nil
		},
		UpdateFunc: func(ctx context.Context, job *Job) error {
			return expected
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.ChangeStatus(
		context.Background(),
		12,
		5,
		"user",
		"paused",
	)

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func TestService_Delete_OwnerSuccess(t *testing.T) {
	deleted := false

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return &Job{
				ID:       id,
				ClientID: 5,
			}, nil
		},
		DeleteFunc: func(ctx context.Context, id uint) error {
			deleted = true
			return nil
		},
	}

	service := NewService(repo, nil, nil)

	err := service.Delete(context.Background(), 12, 5, "user")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if !deleted {
		t.Fatal("expected repository Delete to be called")
	}
}

func TestService_Delete_AdminSuccess(t *testing.T) {
	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return &Job{
				ID:       id,
				ClientID: 99,
			}, nil
		},
		DeleteFunc: func(ctx context.Context, id uint) error {
			return nil
		},
	}

	service := NewService(repo, nil, nil)

	err := service.Delete(context.Background(), 12, 1, "admin")
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestService_Delete_InvalidIDs(t *testing.T) {
	service := NewService(&MockRepository{}, nil, nil)

	tests := []struct {
		id       uint
		clientID uint
	}{
		{id: 0, clientID: 5},
		{id: 12, clientID: 0},
	}

	for _, tc := range tests {
		err := service.Delete(
			context.Background(),
			tc.id,
			tc.clientID,
			"user",
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput, got %v", err)
		}
	}
}

func TestService_Delete_GetByIDError(t *testing.T) {
	expected := errors.New("query failed")

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return nil, expected
		},
	}

	service := NewService(repo, nil, nil)

	err := service.Delete(context.Background(), 12, 5, "user")

	if !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func TestService_Delete_Forbidden(t *testing.T) {
	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return &Job{
				ID:       id,
				ClientID: 99,
			}, nil
		},
	}

	service := NewService(repo, nil, nil)

	err := service.Delete(context.Background(), 12, 5, "user")

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

func TestService_Delete_RepositoryError(t *testing.T) {
	expected := errors.New("delete failed")

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return &Job{
				ID:       id,
				ClientID: 5,
			}, nil
		},
		DeleteFunc: func(ctx context.Context, id uint) error {
			return expected
		},
	}

	service := NewService(repo, nil, nil)

	err := service.Delete(context.Background(), 12, 5, "user")

	if !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func TestService_Search_Success(t *testing.T) {
	repo := &MockRepository{
		SearchFunc: func(ctx context.Context, req SearchJobRequest) ([]Job, error) {
			if req.Location != "London" {
				t.Fatalf("expected trimmed location, got %q", req.Location)
			}

			if req.JobType != "domestic" {
				t.Fatalf("expected trimmed job type, got %q", req.JobType)
			}

			if req.ListingType != "shift" {
				t.Fatalf("expected trimmed listing type, got %q", req.ListingType)
			}

			return []Job{
				{ID: 1, Title: "Cleaner needed"},
			}, nil
		},
	}

	service := NewService(repo, nil, nil)

	jobs, err := service.Search(context.Background(), SearchJobRequest{
		Location:    "  London  ",
		JobType:     "  domestic  ",
		ListingType: "  shift  ",
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if len(jobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(jobs))
	}
}

func TestService_Search_RepositoryError(t *testing.T) {
	expected := errors.New("search failed")

	repo := &MockRepository{
		SearchFunc: func(ctx context.Context, req SearchJobRequest) ([]Job, error) {
			return nil, expected
		},
	}

	service := NewService(repo, nil, nil)

	jobs, err := service.Search(context.Background(), SearchJobRequest{
		Location: "London",
	})

	if jobs != nil {
		t.Fatalf("expected nil jobs, got %+v", jobs)
	}

	if !errors.Is(err, expected) {
		t.Fatalf("expected %v, got %v", expected, err)
	}
}

func TestService_ListForAdmin_Success(t *testing.T) {
	repo := &MockRepository{
		ListForAdminFunc: func(
			ctx context.Context,
			filters AdminJobFilters,
		) ([]Job, int, error) {
			if filters.Search != "Cleaner" {
				t.Fatalf("expected search Cleaner, got %q", filters.Search)
			}

			if filters.Status != "paused" {
				t.Fatalf("expected status paused, got %q", filters.Status)
			}

			if filters.JobType != "domestic" {
				t.Fatalf("expected job type domestic, got %q", filters.JobType)
			}

			if filters.ListingType != "shift" {
				t.Fatalf(
					"expected listing type shift, got %q",
					filters.ListingType,
				)
			}

			if filters.ClientID != 5 {
				t.Fatalf("expected client ID 5, got %d", filters.ClientID)
			}

			if filters.Limit != 25 {
				t.Fatalf("expected limit 25, got %d", filters.Limit)
			}

			if filters.Offset != 10 {
				t.Fatalf("expected offset 10, got %d", filters.Offset)
			}

			return []Job{
				{
					ID:          12,
					ClientID:    5,
					Title:       "Cleaner needed",
					JobType:     "domestic",
					ListingType: "shift",
					Status:      "paused",
				},
			}, 1, nil
		},
	}

	service := NewService(repo, nil, nil)

	result, err := service.ListForAdmin(
		context.Background(),
		AdminJobFilters{
			Search:      "  Cleaner  ",
			Status:      "  PAUSED  ",
			JobType:     "  domestic  ",
			ListingType: "  SHIFT  ",
			ClientID:    5,
			Limit:       25,
			Offset:      10,
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result == nil {
		t.Fatal("expected response")
	}

	if result.Total != 1 {
		t.Fatalf("expected total 1, got %d", result.Total)
	}

	if result.Limit != 25 {
		t.Fatalf("expected limit 25, got %d", result.Limit)
	}

	if result.Offset != 10 {
		t.Fatalf("expected offset 10, got %d", result.Offset)
	}

	if len(result.Jobs) != 1 {
		t.Fatalf("expected 1 job, got %d", len(result.Jobs))
	}

	if result.Jobs[0].ID != 12 {
		t.Fatalf("expected job ID 12, got %d", result.Jobs[0].ID)
	}
}

func TestService_ListForAdmin_DefaultLimit(t *testing.T) {
	repo := &MockRepository{
		ListForAdminFunc: func(
			ctx context.Context,
			filters AdminJobFilters,
		) ([]Job, int, error) {
			if filters.Limit != 20 {
				t.Fatalf("expected default limit 20, got %d", filters.Limit)
			}

			return []Job{}, 0, nil
		},
	}

	service := NewService(repo, nil, nil)

	result, err := service.ListForAdmin(
		context.Background(),
		AdminJobFilters{},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Limit != 20 {
		t.Fatalf("expected response limit 20, got %d", result.Limit)
	}
}

func TestService_ListForAdmin_CapsLimitAt100(t *testing.T) {
	repo := &MockRepository{
		ListForAdminFunc: func(
			ctx context.Context,
			filters AdminJobFilters,
		) ([]Job, int, error) {
			if filters.Limit != 100 {
				t.Fatalf("expected capped limit 100, got %d", filters.Limit)
			}

			return []Job{}, 0, nil
		},
	}

	service := NewService(repo, nil, nil)

	result, err := service.ListForAdmin(
		context.Background(),
		AdminJobFilters{
			Limit: 500,
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Limit != 100 {
		t.Fatalf("expected response limit 100, got %d", result.Limit)
	}
}

func TestService_ListForAdmin_InvalidOffset(t *testing.T) {
	repoCalled := false

	repo := &MockRepository{
		ListForAdminFunc: func(
			ctx context.Context,
			filters AdminJobFilters,
		) ([]Job, int, error) {
			repoCalled = true
			return []Job{}, 0, nil
		},
	}

	service := NewService(repo, nil, nil)

	result, err := service.ListForAdmin(
		context.Background(),
		AdminJobFilters{
			Offset: -1,
		},
	)

	if result != nil {
		t.Fatalf("expected nil result, got %+v", result)
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}

	if repoCalled {
		t.Fatal("expected repository not to be called")
	}
}

func TestService_ListForAdmin_InvalidStatus(t *testing.T) {
	service := NewService(&MockRepository{}, nil, nil)

	result, err := service.ListForAdmin(
		context.Background(),
		AdminJobFilters{
			Status: "deleted",
		},
	)

	if result != nil {
		t.Fatalf("expected nil result, got %+v", result)
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_ListForAdmin_InvalidListingType(t *testing.T) {
	service := NewService(&MockRepository{}, nil, nil)

	result, err := service.ListForAdmin(
		context.Background(),
		AdminJobFilters{
			ListingType: "contract",
		},
	)

	if result != nil {
		t.Fatalf("expected nil result, got %+v", result)
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_ListForAdmin_RepositoryError(t *testing.T) {
	expectedErr := errors.New("admin job query failed")

	repo := &MockRepository{
		ListForAdminFunc: func(
			ctx context.Context,
			filters AdminJobFilters,
		) ([]Job, int, error) {
			return nil, 0, expectedErr
		},
	}

	service := NewService(repo, nil, nil)

	result, err := service.ListForAdmin(
		context.Background(),
		AdminJobFilters{},
	)

	if result != nil {
		t.Fatalf("expected nil result, got %+v", result)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected repository error, got %v", err)
	}
}

func TestService_Duplicate_CompanyJob_AuthorizedAndPreservesCompanyID(t *testing.T) {
	companyID := uint(3)

	original := &Job{
		ID:          12,
		ClientID:    40,
		CompanyID:   &companyID,
		Title:       "Company cleaner needed",
		Description: "Temporary company cleaning shift",
		Location:    "London",
		JobPurpose:  "personal_cleaning",
		JobType:     "domestic",
		ListingType: "shift",
		Budget:      100,
		Status:      "closed",
	}

	authorizationCalls := 0

	authorizer := &MockCompanyAuthorizer{
		CanManageCompanyFunc: func(
			ctx context.Context,
			gotCompanyID uint,
			userID uint,
		) (bool, error) {
			authorizationCalls++

			if gotCompanyID != companyID {
				t.Fatalf(
					"expected company ID %d, got %d",
					companyID,
					gotCompanyID,
				)
			}

			if userID != 12 {
				t.Fatalf("expected user ID 12, got %d", userID)
			}

			return true, nil
		},
	}

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			if id != 12 {
				t.Fatalf("expected job ID 12, got %d", id)
			}

			return original, nil
		},
		CreateFunc: func(ctx context.Context, job *Job) error {
			if job.ClientID != 12 {
				t.Fatalf(
					"expected duplicating manager to become client ID 12, got %d",
					job.ClientID,
				)
			}

			if job.CompanyID == nil {
				t.Fatal("expected duplicated job to retain company ID")
			}

			if *job.CompanyID != companyID {
				t.Fatalf(
					"expected company ID %d, got %d",
					companyID,
					*job.CompanyID,
				)
			}

			job.ID = 99
			return nil
		},
	}

	service := NewService(repo, nil, nil, authorizer)

	job, err := service.Duplicate(
		context.Background(),
		12,
		12,
	)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if job == nil {
		t.Fatal("expected duplicated job")
	}

	if job.ID != 99 {
		t.Fatalf("expected duplicated job ID 99, got %d", job.ID)
	}

	if job.CompanyID == nil || *job.CompanyID != companyID {
		t.Fatalf(
			"expected duplicated job company ID %d, got %+v",
			companyID,
			job.CompanyID,
		)
	}

	if authorizationCalls != 2 {
		t.Fatalf(
			"expected company authorization twice, got %d",
			authorizationCalls,
		)
	}
}

func TestService_Update_CompanyJob_AuthorizedManager(t *testing.T) {
	companyID := uint(3)

	existing := &Job{
		ID:          12,
		ClientID:    40,
		CompanyID:   &companyID,
		Title:       "Old title",
		Description: "Old description",
		Location:    "London",
		JobPurpose:  "commercial_cleaning",
		JobType:     "domestic",
		ListingType: "shift",
		Budget:      50,
		Status:      "open",
	}

	authorizer := &MockCompanyAuthorizer{
		CanManageCompanyFunc: func(
			ctx context.Context,
			gotCompanyID uint,
			userID uint,
		) (bool, error) {
			if gotCompanyID != companyID {
				t.Fatalf(
					"expected company ID %d, got %d",
					companyID,
					gotCompanyID,
				)
			}

			if userID != 12 {
				t.Fatalf("expected user ID 12, got %d", userID)
			}

			return true, nil
		},
	}

	updateCalled := false

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return existing, nil
		},
		UpdateFunc: func(ctx context.Context, job *Job) error {
			updateCalled = true

			if job.CompanyID == nil || *job.CompanyID != companyID {
				t.Fatal("expected company ownership to remain unchanged")
			}

			if job.ClientID != 40 {
				t.Fatalf(
					"expected original client ID 40 to remain unchanged, got %d",
					job.ClientID,
				)
			}

			return nil
		},
	}

	service := NewService(repo, nil, nil, authorizer)

	job, err := service.Update(
		context.Background(),
		12,
		12,
		"user",
		UpdateJobRequest{
			Title:       "Updated company job",
			Description: "Updated description",
			Location:    "East London",
			JobType:     "commercial",
			ListingType: "shift",
			Budget:      120,
		},
	)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if !updateCalled {
		t.Fatal("expected repository Update to be called")
	}

	if job == nil {
		t.Fatal("expected updated job")
	}

	if job.CompanyID == nil || *job.CompanyID != companyID {
		t.Fatal("expected company ownership to be preserved")
	}
}

func TestService_Update_CompanyJob_Forbidden(t *testing.T) {
	companyID := uint(3)
	updateCalled := false

	existing := &Job{
		ID:          12,
		ClientID:    40,
		CompanyID:   &companyID,
		Title:       "Company job",
		Description: "Company cleaning shift",
		Location:    "London",
		JobPurpose:  "personal_cleaning",
		JobType:     "domestic",
		ListingType: "shift",
		Budget:      100,
		Status:      "open",
	}

	authorizer := &MockCompanyAuthorizer{
		CanManageCompanyFunc: func(
			ctx context.Context,
			gotCompanyID uint,
			userID uint,
		) (bool, error) {
			if gotCompanyID != companyID {
				t.Fatalf(
					"expected company ID %d, got %d",
					companyID,
					gotCompanyID,
				)
			}

			if userID != 20 {
				t.Fatalf("expected user ID 20, got %d", userID)
			}

			return false, nil
		},
	}

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return existing, nil
		},
		UpdateFunc: func(ctx context.Context, job *Job) error {
			updateCalled = true
			return nil
		},
	}

	service := NewService(repo, nil, nil, authorizer)

	job, err := service.Update(
		context.Background(),
		12,
		20,
		"user",
		UpdateJobRequest{
			Title:       "Should not update",
			Description: "Should not update",
			Location:    "London",
			JobType:     "domestic",
			ListingType: "shift",
			Budget:      120,
		},
	)

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}

	if updateCalled {
		t.Fatal("expected repository Update not to be called")
	}
}

func TestService_Update_CompanyJob_PlatformAdminAllowed(t *testing.T) {
	companyID := uint(3)
	authorizerCalled := false
	updateCalled := false

	existing := &Job{
		ID:          12,
		ClientID:    40,
		CompanyID:   &companyID,
		Title:       "Company job",
		Description: "Company cleaning shift",
		Location:    "London",
		JobPurpose:  "personal_cleaning",
		JobType:     "domestic",
		ListingType: "shift",
		Budget:      100,
		Status:      "open",
	}

	authorizer := &MockCompanyAuthorizer{
		CanManageCompanyFunc: func(
			ctx context.Context,
			companyID uint,
			userID uint,
		) (bool, error) {
			authorizerCalled = true
			return false, nil
		},
	}

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return existing, nil
		},
		UpdateFunc: func(ctx context.Context, job *Job) error {
			updateCalled = true
			return nil
		},
	}

	service := NewService(repo, nil, nil, authorizer)

	job, err := service.Update(
		context.Background(),
		12,
		1,
		"admin",
		UpdateJobRequest{
			Title:       "Admin updated company job",
			Description: "Updated by platform admin",
			Location:    "London",
			JobType:     "domestic",
			ListingType: "shift",
			Budget:      120,
		},
	)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if job == nil {
		t.Fatal("expected updated job")
	}

	if !updateCalled {
		t.Fatal("expected repository Update to be called")
	}

	if authorizerCalled {
		t.Fatal("expected platform admin to bypass company authorization")
	}

	if job.CompanyID == nil || *job.CompanyID != companyID {
		t.Fatal("expected company ownership to remain unchanged")
	}
}

func TestService_ChangeStatus_CompanyJob_AuthorizedManager(t *testing.T) {
	companyID := uint(3)

	existing := &Job{
		ID:          12,
		ClientID:    40,
		CompanyID:   &companyID,
		Title:       "Company job",
		Description: "Company cleaning shift",
		Location:    "London",
		JobPurpose:  "personal_cleaning",
		JobType:     "domestic",
		ListingType: "shift",
		Budget:      100,
		Status:      "open",
	}

	authorizer := &MockCompanyAuthorizer{
		CanManageCompanyFunc: func(
			ctx context.Context,
			gotCompanyID uint,
			userID uint,
		) (bool, error) {
			if gotCompanyID != companyID {
				t.Fatalf(
					"expected company ID %d, got %d",
					companyID,
					gotCompanyID,
				)
			}

			if userID != 12 {
				t.Fatalf("expected user ID 12, got %d", userID)
			}

			return true, nil
		},
	}

	updateCalled := false

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return existing, nil
		},
		UpdateFunc: func(ctx context.Context, job *Job) error {
			updateCalled = true

			if job.Status != "paused" {
				t.Fatalf("expected status paused, got %q", job.Status)
			}

			if job.CompanyID == nil || *job.CompanyID != companyID {
				t.Fatal("expected company ownership to remain unchanged")
			}

			return nil
		},
	}

	service := NewService(repo, nil, nil, authorizer)

	job, err := service.ChangeStatus(
		context.Background(),
		12,
		12,
		"user",
		"paused",
	)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if !updateCalled {
		t.Fatal("expected repository Update to be called")
	}

	if job == nil {
		t.Fatal("expected updated job")
	}

	if job.Status != "paused" {
		t.Fatalf("expected status paused, got %q", job.Status)
	}
}

func TestService_Delete_CompanyJob_AuthorizedManager(t *testing.T) {
	companyID := uint(3)

	existing := &Job{
		ID:        12,
		ClientID:  40,
		CompanyID: &companyID,
		Status:    "open",
	}

	authorizer := &MockCompanyAuthorizer{
		CanManageCompanyFunc: func(
			ctx context.Context,
			gotCompanyID uint,
			userID uint,
		) (bool, error) {
			if gotCompanyID != companyID {
				t.Fatalf(
					"expected company ID %d, got %d",
					companyID,
					gotCompanyID,
				)
			}

			if userID != 12 {
				t.Fatalf("expected user ID 12, got %d", userID)
			}

			return true, nil
		},
	}

	deleteCalled := false

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			if id != 12 {
				t.Fatalf("expected job ID 12, got %d", id)
			}

			return existing, nil
		},
		DeleteFunc: func(ctx context.Context, id uint) error {
			deleteCalled = true

			if id != 12 {
				t.Fatalf("expected job ID 12, got %d", id)
			}

			return nil
		},
	}

	service := NewService(repo, nil, nil, authorizer)

	err := service.Delete(
		context.Background(),
		12,
		12,
		"user",
	)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if !deleteCalled {
		t.Fatal("expected repository Delete to be called")
	}
}

func TestService_PublishPaidJob_Success(t *testing.T) {
	existing := &Job{
		ID:     42,
		Status: StatusPendingPayment,
		Title:  "Cleaner needed",
	}

	updateCalled := false

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			if id != 42 {
				t.Fatalf("expected job ID 42, got %d", id)
			}

			return existing, nil
		},
		UpdateFunc: func(ctx context.Context, job *Job) error {
			updateCalled = true

			if job.Status != StatusOpen {
				t.Fatalf(
					"expected published job status %q, got %q",
					StatusOpen,
					job.Status,
				)
			}

			return nil
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.PublishPaidJob(context.Background(), 42)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if job == nil {
		t.Fatal("expected job")
	}

	if job.Status != StatusOpen {
		t.Fatalf(
			"expected job status %q, got %q",
			StatusOpen,
			job.Status,
		)
	}

	if !updateCalled {
		t.Fatal("expected repository Update to be called")
	}
}

func TestService_PublishPaidJob_InvalidID(t *testing.T) {
	service := NewService(&MockRepository{}, nil, nil)

	job, err := service.PublishPaidJob(
		context.Background(),
		0,
	)

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf(
			"expected ErrInvalidInput, got %v",
			err,
		)
	}
}

func TestService_PublishPaidJob_GetByIDError(t *testing.T) {
	expected := errors.New("database unavailable")

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return nil, expected
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.PublishPaidJob(
		context.Background(),
		42,
	)

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if !errors.Is(err, expected) {
		t.Fatalf(
			"expected %v, got %v",
			expected,
			err,
		)
	}
}

func TestService_PublishPaidJob_InvalidStatus(t *testing.T) {
	updateCalled := false

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return &Job{
				ID:     id,
				Status: StatusOpen,
			}, nil
		},
		UpdateFunc: func(ctx context.Context, job *Job) error {
			updateCalled = true
			return nil
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.PublishPaidJob(
		context.Background(),
		42,
	)

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if !errors.Is(err, ErrInvalidStatusTransition) {
		t.Fatalf(
			"expected ErrInvalidStatusTransition, got %v",
			err,
		)
	}

	if updateCalled {
		t.Fatal("expected repository Update not to be called")
	}
}

func TestService_PublishPaidJob_UpdateError(t *testing.T) {
	expected := errors.New("update failed")

	repo := &MockRepository{
		GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
			return &Job{
				ID:     id,
				Status: StatusPendingPayment,
			}, nil
		},
		UpdateFunc: func(ctx context.Context, job *Job) error {
			return expected
		},
	}

	service := NewService(repo, nil, nil)

	job, err := service.PublishPaidJob(
		context.Background(),
		42,
	)

	if job != nil {
		t.Fatalf("expected nil job, got %+v", job)
	}

	if !errors.Is(err, expected) {
		t.Fatalf(
			"expected %v, got %v",
			expected,
			err,
		)
	}
}

func (m *MockRepository) PublishPaidJobAtomic(
	ctx context.Context,
	jobID uint,
	countDaily bool,
	countUsage bool,
) (*Job, error) {
	job, err := m.GetByID(ctx, jobID)
	if err != nil {
		return nil, err
	}

	if job == nil || job.Status != StatusPendingPayment {
		return nil, ErrInvalidStatusTransition
	}

	published := *job
	published.Status = StatusOpen

	if err := m.Update(ctx, &published); err != nil {
		return nil, err
	}

	return &published, nil
}

func (m *MockRepository) UpdateProtected(
	ctx context.Context,
	job *Job,
	expectedStatus string,
	expectedUpdatedAt time.Time,
) error {
	return m.Update(ctx, job)
}

func (m *MockRepository) ResolvePublishingFamily(
	ctx context.Context,
	requesterID uint,
	companyID *uint,
) (string, error) {
	if ctx == nil || requesterID == 0 {
		return "", ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	if companyID != nil {
		if *companyID == 0 {
			return "", ErrForbidden
		}
		return "company", nil
	}

	return "business_client", nil
}
