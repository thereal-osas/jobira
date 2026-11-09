package verifications

import (
	"context"
	"errors"
	"testing"
	"time"
)

type MockRepository struct {
	request  *VerificationRequest
	requests []VerificationRequest

	createErr      error
	getByIDErr     error
	listByUserErr  error
	listAllErr     error
	listPendingErr error
	reviewErr      error

	createdRequest *VerificationRequest

	lastReviewRequestID uint
	lastReviewStatus    string
	lastReviewNotes     string
	lastReviewAdminID   uint
}

func (m *MockRepository) Create(
	ctx context.Context,
	request *VerificationRequest,
) error {
	m.createdRequest = request
	return m.createErr
}

func (m *MockRepository) GetByID(
	ctx context.Context,
	id uint,
) (*VerificationRequest, error) {
	if m.getByIDErr != nil {
		return nil, m.getByIDErr
	}

	return m.request, nil
}

func (m *MockRepository) ListByUserID(
	ctx context.Context,
	userID uint,
) ([]VerificationRequest, error) {
	if m.listByUserErr != nil {
		return nil, m.listByUserErr
	}

	return m.requests, nil
}

func (m *MockRepository) ListAll(
	ctx context.Context,
) ([]VerificationRequest, error) {
	if m.listAllErr != nil {
		return nil, m.listAllErr
	}

	return m.requests, nil
}

func (m *MockRepository) ListPending(
	ctx context.Context,
) ([]VerificationRequest, error) {
	if m.listPendingErr != nil {
		return nil, m.listPendingErr
	}

	return m.requests, nil
}

func (m *MockRepository) Review(
	ctx context.Context,
	requestID uint,
	status string,
	adminNotes string,
	adminID uint,
) error {
	m.lastReviewRequestID = requestID
	m.lastReviewStatus = status
	m.lastReviewNotes = adminNotes
	m.lastReviewAdminID = adminID

	return m.reviewErr
}

type MockEnhancedRepository struct {
	*MockRepository

	reviewWithEvidenceCalled bool
	lastEvidenceRequestID    uint
	lastEvidenceAdminID      uint
	lastEvidenceRequest      ReviewVerificationRequest
}

func (m *MockEnhancedRepository) ReviewWithEvidence(
	ctx context.Context,
	requestID uint,
	adminID uint,
	req ReviewVerificationRequest,
) error {
	m.reviewWithEvidenceCalled = true
	m.lastEvidenceRequestID = requestID
	m.lastEvidenceAdminID = adminID
	m.lastEvidenceRequest = req

	return m.reviewErr
}

func TestNewService(t *testing.T) {
	repo := &MockRepository{}

	service := NewService(repo)

	if service == nil {
		t.Fatal("expected service")
	}

	if service.repo != repo {
		t.Fatal("expected repository assigned")
	}
}

func TestCreate_InvalidInput(t *testing.T) {
	tests := []struct {
		name   string
		userID uint
		req    CreateVerificationRequest
	}{
		{
			name:   "zero user",
			userID: 0,
			req: CreateVerificationRequest{
				VerificationType: "id_check",
				DocumentURL:      "https://test/doc",
			},
		},
		{
			name:   "empty type",
			userID: 1,
			req: CreateVerificationRequest{
				DocumentURL: "https://test/doc",
			},
		},
		{
			name:   "empty document",
			userID: 1,
			req: CreateVerificationRequest{
				VerificationType: "id_check",
			},
		},
		{
			name:   "whitespace values",
			userID: 1,
			req: CreateVerificationRequest{
				VerificationType: "   ",
				DocumentURL:      "   ",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := NewService(
				&MockRepository{},
			)

			request, err := service.Create(
				context.Background(),
				test.userID,
				test.req,
			)

			if request != nil {
				t.Fatal("expected nil request")
			}

			if !errors.Is(
				err,
				ErrInvalidInput,
			) {
				t.Fatalf(
					"expected ErrInvalidInput got %v",
					err,
				)
			}
		})
	}
}

func TestCreate_InvalidVerificationType(
	t *testing.T,
) {
	service := NewService(
		&MockRepository{},
	)

	_, err := service.Create(
		context.Background(),
		1,
		CreateVerificationRequest{
			VerificationType: "passport_magic",
			DocumentURL:      "https://test/doc",
		},
	)

	if !errors.Is(
		err,
		ErrInvalidVerificationType,
	) {
		t.Fatalf(
			"expected ErrInvalidVerificationType got %v",
			err,
		)
	}
}

func TestCreate_Success(t *testing.T) {
	repo := &MockRepository{}
	service := NewService(repo)

	request, err := service.Create(
		context.Background(),
		5,
		CreateVerificationRequest{
			VerificationType: "  dbs_check  ",
			DocumentURL:      "  https://test/dbs.pdf  ",
		},
	)

	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if request == nil {
		t.Fatal("expected request")
	}

	if request.UserID != 5 {
		t.Fatalf(
			"expected user 5 got %d",
			request.UserID,
		)
	}

	if request.VerificationType != "dbs_check" {
		t.Fatalf(
			"expected dbs_check got %q",
			request.VerificationType,
		)
	}

	if request.DocumentURL != "https://test/dbs.pdf" {
		t.Fatalf(
			"expected trimmed URL got %q",
			request.DocumentURL,
		)
	}

	if request.Status != "pending" {
		t.Fatalf(
			"expected pending got %q",
			request.Status,
		)
	}

	if repo.createdRequest != request {
		t.Fatal(
			"expected repository to receive request",
		)
	}
}

func TestCreate_RepositoryError(t *testing.T) {
	createErr := errors.New("create failed")

	service := NewService(
		&MockRepository{
			createErr: createErr,
		},
	)

	request, err := service.Create(
		context.Background(),
		1,
		CreateVerificationRequest{
			VerificationType: "id_check",
			DocumentURL:      "https://test/id",
		},
	)

	if request != nil {
		t.Fatal("expected nil request")
	}

	if !errors.Is(err, createErr) {
		t.Fatalf(
			"expected create error got %v",
			err,
		)
	}
}

func TestGetByID_InvalidInput(t *testing.T) {
	service := NewService(
		&MockRepository{},
	)

	tests := []struct {
		name      string
		requestID uint
		userID    uint
	}{
		{
			name:      "zero request ID",
			requestID: 0,
			userID:    1,
		},
		{
			name:      "zero user ID",
			requestID: 1,
			userID:    0,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.GetByID(
				context.Background(),
				test.requestID,
				test.userID,
				"cleaner",
			)

			if !errors.Is(
				err,
				ErrInvalidInput,
			) {
				t.Fatalf(
					"expected ErrInvalidInput got %v",
					err,
				)
			}
		})
	}
}

func TestGetByID_RepositoryError(t *testing.T) {
	repositoryErr := errors.New("lookup failed")

	service := NewService(
		&MockRepository{
			getByIDErr: repositoryErr,
		},
	)

	_, err := service.GetByID(
		context.Background(),
		1,
		1,
		"cleaner",
	)

	if !errors.Is(err, repositoryErr) {
		t.Fatalf(
			"expected repository error got %v",
			err,
		)
	}
}

func TestGetByID_Forbidden(t *testing.T) {
	service := NewService(
		&MockRepository{
			request: &VerificationRequest{
				ID:     1,
				UserID: 99,
			},
		},
	)

	request, err := service.GetByID(
		context.Background(),
		1,
		1,
		"cleaner",
	)

	if request != nil {
		t.Fatal("expected nil request")
	}

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf(
			"expected ErrForbidden got %v",
			err,
		)
	}
}

func TestGetByID_OwnerSuccess(t *testing.T) {
	expected := &VerificationRequest{
		ID:     1,
		UserID: 5,
	}

	service := NewService(
		&MockRepository{
			request: expected,
		},
	)

	result, err := service.GetByID(
		context.Background(),
		1,
		5,
		"cleaner",
	)

	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if result != expected {
		t.Fatal("expected request")
	}
}

func TestGetByID_AdminCanAccessAnyRequest(
	t *testing.T,
) {
	expected := &VerificationRequest{
		ID:     1,
		UserID: 99,
	}

	service := NewService(
		&MockRepository{
			request: expected,
		},
	)

	result, err := service.GetByID(
		context.Background(),
		1,
		5,
		"admin",
	)

	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if result != expected {
		t.Fatal("expected request")
	}
}

func TestListMine_InvalidUser(t *testing.T) {
	service := NewService(
		&MockRepository{},
	)

	_, err := service.ListMine(
		context.Background(),
		0,
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf(
			"expected ErrInvalidInput got %v",
			err,
		)
	}
}

func TestListMine_Success(t *testing.T) {
	expected := []VerificationRequest{
		{
			ID:     1,
			UserID: 5,
		},
	}

	service := NewService(
		&MockRepository{
			requests: expected,
		},
	)

	result, err := service.ListMine(
		context.Background(),
		5,
	)

	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if len(result) != 1 {
		t.Fatalf(
			"expected one request got %d",
			len(result),
		)
	}
}

func TestListMine_RepositoryError(t *testing.T) {
	listErr := errors.New("list failed")

	service := NewService(
		&MockRepository{
			listByUserErr: listErr,
		},
	)

	_, err := service.ListMine(
		context.Background(),
		5,
	)

	if !errors.Is(err, listErr) {
		t.Fatalf(
			"expected list error got %v",
			err,
		)
	}
}

func TestListAll_Success(t *testing.T) {
	service := NewService(
		&MockRepository{
			requests: []VerificationRequest{
				{ID: 1},
				{ID: 2},
			},
		},
	)

	result, err := service.ListAll(
		context.Background(),
	)

	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if len(result) != 2 {
		t.Fatalf(
			"expected 2 requests got %d",
			len(result),
		)
	}
}

func TestListAll_Error(t *testing.T) {
	listErr := errors.New("list all failed")

	service := NewService(
		&MockRepository{
			listAllErr: listErr,
		},
	)

	_, err := service.ListAll(
		context.Background(),
	)

	if !errors.Is(err, listErr) {
		t.Fatalf(
			"expected list error got %v",
			err,
		)
	}
}

func TestListPending_Success(t *testing.T) {
	service := NewService(
		&MockRepository{
			requests: []VerificationRequest{
				{
					ID:     1,
					Status: "pending",
				},
			},
		},
	)

	result, err := service.ListPending(
		context.Background(),
	)

	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if len(result) != 1 {
		t.Fatalf(
			"expected one request got %d",
			len(result),
		)
	}
}

func TestListPending_Error(t *testing.T) {
	listErr := errors.New(
		"list pending failed",
	)

	service := NewService(
		&MockRepository{
			listPendingErr: listErr,
		},
	)

	_, err := service.ListPending(
		context.Background(),
	)

	if !errors.Is(err, listErr) {
		t.Fatalf(
			"expected list error got %v",
			err,
		)
	}
}

func TestReview_InvalidInput(t *testing.T) {
	service := NewService(
		&MockRepository{},
	)

	tests := []struct {
		name      string
		requestID uint
		adminID   uint
	}{
		{
			name:      "zero request ID",
			requestID: 0,
			adminID:   1,
		},
		{
			name:      "zero admin ID",
			requestID: 1,
			adminID:   0,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.Review(
				context.Background(),
				test.requestID,
				test.adminID,
				ReviewVerificationRequest{
					Status: "approved",
				},
			)

			if !errors.Is(
				err,
				ErrInvalidInput,
			) {
				t.Fatalf(
					"expected ErrInvalidInput got %v",
					err,
				)
			}
		})
	}
}

func TestReview_InvalidStatus(t *testing.T) {
	service := NewService(
		&MockRepository{},
	)

	_, err := service.Review(
		context.Background(),
		1,
		2,
		ReviewVerificationRequest{
			Status: "maybe",
		},
	)

	if !errors.Is(
		err,
		ErrInValidVerificationStatus,
	) {
		t.Fatalf(
			"expected invalid status error got %v",
			err,
		)
	}
}

func TestReview_RepositoryError(t *testing.T) {
	reviewErr := errors.New("review failed")

	service := NewService(
		&MockRepository{
			reviewErr: reviewErr,
		},
	)

	_, err := service.Review(
		context.Background(),
		1,
		2,
		ReviewVerificationRequest{
			Status:     "approved",
			AdminNotes: "Looks good",
		},
	)

	if !errors.Is(err, reviewErr) {
		t.Fatalf(
			"expected review error got %v",
			err,
		)
	}
}

func TestReview_Success(t *testing.T) {
	expected := &VerificationRequest{
		ID:         1,
		Status:     "approved",
		AdminNotes: "Verified",
	}

	repo := &MockRepository{
		request: expected,
	}

	service := NewService(repo)

	result, err := service.Review(
		context.Background(),
		1,
		99,
		ReviewVerificationRequest{
			Status:     "  approved ",
			AdminNotes: "  Verified  ",
		},
	)

	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if repo.lastReviewRequestID != 1 {
		t.Fatalf(
			"expected request 1 got %d",
			repo.lastReviewRequestID,
		)
	}

	if repo.lastReviewAdminID != 99 {
		t.Fatalf(
			"expected admin 99 got %d",
			repo.lastReviewAdminID,
		)
	}

	if repo.lastReviewStatus != "approved" {
		t.Fatalf(
			"expected approved got %q",
			repo.lastReviewStatus,
		)
	}

	if repo.lastReviewNotes != "Verified" {
		t.Fatalf(
			"expected trimmed notes got %q",
			repo.lastReviewNotes,
		)
	}

	if result != expected {
		t.Fatal(
			"expected refreshed request",
		)
	}
}

func TestAllowedVerificationTypes(t *testing.T) {
	valid := []string{
		"id_check",
		"dbs_check",
		"insurance",
	}

	for _, value := range valid {
		if !isAllowedVerficationType(value) {
			t.Fatalf(
				"expected %q to be allowed",
				value,
			)
		}
	}

	if isAllowedVerficationType("passport") {
		t.Fatal(
			"expected passport to be rejected",
		)
	}
}

func TestAllowedVerificationStatuses(
	t *testing.T,
) {
	valid := []string{
		"pending",
		"approved",
		"rejected",
	}

	for _, value := range valid {
		if !isAllowedVerificationStatus(value) {
			t.Fatalf(
				"expected %q allowed",
				value,
			)
		}
	}

	if isAllowedVerificationStatus("maybe") {
		t.Fatal(
			"expected maybe to be rejected",
		)
	}
}

func TestService_Review_RejectsPendingDecision(t *testing.T) {
	service := NewService(nil)

	_, err := service.Review(
		context.Background(),
		10,
		99,
		ReviewVerificationRequest{
			Status: StatusPending,
		},
	)

	if !errors.Is(err, ErrInValidVerificationStatus) {
		t.Fatalf(
			"expected invalid verification status, got %v",
			err,
		)
	}
}

func TestService_Review_RejectsUnknownDecision(t *testing.T) {
	service := NewService(nil)

	_, err := service.Review(
		context.Background(),
		10,
		99,
		ReviewVerificationRequest{
			Status: "expired",
		},
	)

	if !errors.Is(err, ErrInValidVerificationStatus) {
		t.Fatalf(
			"expected invalid verification status, got %v",
			err,
		)
	}
}

func TestService_Create_RightToWork(t *testing.T) {
	if !isAllowedVerficationType(VerificationTypeRightToWork) {
		t.Fatal("expected right_to_work to be an allowed verification type")
	}
}

func TestService_Review_RejectsExpiredEvidence(t *testing.T) {
	service := NewService(nil)

	expired := time.Now().Add(-24 * time.Hour)

	_, err := service.Review(
		context.Background(),
		10,
		99,
		ReviewVerificationRequest{
			Status:    StatusApproved,
			ExpiresAt: &expired,
		},
	)

	if !errors.Is(err, ErrVerificationExpired) {
		t.Fatalf("expected expired verification error, got %v", err)
	}
}

func TestService_Review_RejectsCurrentExpiry(t *testing.T) {
	service := NewService(nil)

	expiresAt := time.Now().Add(-time.Second)

	_, err := service.Review(
		context.Background(),
		10,
		99,
		ReviewVerificationRequest{
			Status:    StatusApproved,
			ExpiresAt: &expiresAt,
		},
	)

	if !errors.Is(err, ErrVerificationExpired) {
		t.Fatalf("expected expired verification error, got %v", err)
	}
}

func TestService_Review_AcceptsFutureExpiry(t *testing.T) {
	futureExpiry := time.Now().AddDate(1, 0, 0)

	repo := &MockRepository{
		request: &VerificationRequest{
			ID:               10,
			UserID:           5,
			VerificationType: VerificationTypeRightToWork,
			Status:           StatusApproved,
			ExpiredAt:        &futureExpiry,
		},
	}

	service := NewService(repo)

	req := ReviewVerificationRequest{
		Status:             StatusApproved,
		AdminNotes:         "Evidence verified",
		ExpiresAt:          &futureExpiry,
		VerificationMethod: "manual_review",
		EvidenceReference:  "evidence-ref-123",
	}

	result, err := service.Review(
		context.Background(),
		10,
		99,
		req,
	)

	if err != nil {
		t.Fatalf("expected future expiry to be accepted, got %v", err)
	}

	if result == nil {
		t.Fatal("expected verification request")
	}

	if repo.lastReviewRequestID != 10 {
		t.Errorf(
			"expected request ID 10, got %d",
			repo.lastReviewRequestID,
		)
	}

	if repo.lastReviewStatus != StatusApproved {
		t.Errorf(
			"expected approved status, got %s",
			repo.lastReviewStatus,
		)
	}

	if repo.lastReviewAdminID != 99 {
		t.Errorf(
			"expected admin ID 99, got %d",
			repo.lastReviewAdminID,
		)
	}
}

func TestService_Review_UsesEnhancedRepository(t *testing.T) {
	futureExpiry := time.Now().AddDate(1, 0, 0)

	baseRepo := &MockRepository{
		request: &VerificationRequest{
			ID:                 10,
			UserID:             5,
			VerificationType:   VerificationTypeRightToWork,
			Status:             StatusApproved,
			ExpiredAt:          &futureExpiry,
			VerificationMethod: "manual_review",
			EvidenceReference:  "evidence-ref-123",
		},
	}

	repo := &MockEnhancedRepository{
		MockRepository: baseRepo,
	}

	service := NewService(repo)

	req := ReviewVerificationRequest{
		Status:             StatusApproved,
		AdminNotes:         "Evidence verified",
		ExpiresAt:          &futureExpiry,
		VerificationMethod: "manual_review",
		EvidenceReference:  "evidence-ref-123",
	}

	result, err := service.Review(
		context.Background(),
		10,
		99,
		req,
	)
	if err != nil {
		t.Fatalf("Review failed: %v", err)
	}

	if result == nil {
		t.Fatal("expected verification result")
	}

	if !repo.reviewWithEvidenceCalled {
		t.Fatal("expected ReviewWithEvidence to be called")
	}

	if repo.lastEvidenceRequestID != 10 {
		t.Errorf("expected request ID 10, got %d", repo.lastEvidenceRequestID)
	}

	if repo.lastEvidenceAdminID != 99 {
		t.Errorf("expected admin ID 99, got %d", repo.lastEvidenceAdminID)
	}

	if repo.lastEvidenceRequest.Status != StatusApproved {
		t.Errorf("unexpected status: %s", repo.lastEvidenceRequest.Status)
	}

	if repo.lastEvidenceRequest.ExpiresAt == nil ||
		!repo.lastEvidenceRequest.ExpiresAt.Equal(futureExpiry) {
		t.Error("expected future expiry to be forwarded")
	}

	if repo.lastEvidenceRequest.VerificationMethod != "manual_review" {
		t.Errorf("unexpected verification method: %s",
			repo.lastEvidenceRequest.VerificationMethod)
	}

	if repo.lastEvidenceRequest.EvidenceReference != "evidence-ref-123" {
		t.Errorf("unexpected evidence reference: %s",
			repo.lastEvidenceRequest.EvidenceReference)
	}

	if repo.lastReviewStatus != "" {
		t.Fatal("legacy Review should not be called")
	}
}

func TestService_HasCurrentVerification(t *testing.T) {
	now := time.Now()
	future := now.Add(24 * time.Hour)
	past := now.Add(-24 * time.Hour)

	tests := []struct {
		name     string
		requests []VerificationRequest
		expected bool
	}{
		{
			name: "approved current verification",
			requests: []VerificationRequest{
				{
					VerificationType: VerificationTypeInsurance,
					Status:           StatusApproved,
					ExpiredAt:        &future,
				},
			},
			expected: true,
		},
		{
			name: "expired verification",
			requests: []VerificationRequest{
				{
					VerificationType: VerificationTypeInsurance,
					Status:           StatusApproved,
					ExpiredAt:        &past,
				},
			},
			expected: false,
		},
		{
			name: "pending verification",
			requests: []VerificationRequest{
				{
					VerificationType: VerificationTypeInsurance,
					Status:           StatusPending,
				},
			},
			expected: false,
		},
		{
			name: "different verification type",
			requests: []VerificationRequest{
				{
					VerificationType: VerificationTypeDBS,
					Status:           StatusApproved,
				},
			},
			expected: false,
		},
		{
			name:     "no verification",
			requests: nil,
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &MockRepository{
				requests: tt.requests,
			}

			service := NewService(repo)

			got, err := service.HasCurrentVerification(
				context.Background(),
				5,
				VerificationTypeInsurance,
			)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got != tt.expected {
				t.Fatalf(
					"HasCurrentVerification() = %v, want %v",
					got,
					tt.expected,
				)
			}
		})
	}
}

var _ Repository = (*MockRepository)(nil)
