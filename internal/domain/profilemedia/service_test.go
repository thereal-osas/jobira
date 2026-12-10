package profilemedia

import (
	"context"
	"errors"
	"testing"
)

type mockRepository struct {
	createFn                func(context.Context, *ProfileMedia) error
	getByIDFn               func(context.Context, uint) (*ProfileMedia, error)
	listByUserIDFn          func(context.Context, uint) ([]ProfileMedia, error)
	listByCompanyIDFn       func(context.Context, uint) ([]ProfileMedia, error)
	countByUserAndTypeFn    func(context.Context, uint, MediaType) (int, error)
	countByCompanyAndTypeFn func(context.Context, uint, MediaType) (int, error)
	updateFn                func(context.Context, *ProfileMedia) error
	deleteFn                func(context.Context, uint) error
}

func (m *mockRepository) Create(
	ctx context.Context,
	media *ProfileMedia,
) error {
	if m.createFn != nil {
		return m.createFn(ctx, media)
	}
	return nil
}

func (m *mockRepository) GetByID(
	ctx context.Context,
	id uint,
) (*ProfileMedia, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, nil
}

func (m *mockRepository) ListByUserID(
	ctx context.Context,
	userID uint,
) ([]ProfileMedia, error) {
	if m.listByUserIDFn != nil {
		return m.listByUserIDFn(ctx, userID)
	}
	return nil, nil
}

func (m *mockRepository) ListByCompanyID(
	ctx context.Context,
	companyID uint,
) ([]ProfileMedia, error) {
	if m.listByCompanyIDFn != nil {
		return m.listByCompanyIDFn(ctx, companyID)
	}
	return nil, nil
}

func (m *mockRepository) CountByUserAndType(
	ctx context.Context,
	userID uint,
	mediaType MediaType,
) (int, error) {
	if m.countByUserAndTypeFn != nil {
		return m.countByUserAndTypeFn(
			ctx,
			userID,
			mediaType,
		)
	}
	return 0, nil
}

func (m *mockRepository) CountByCompanyAndType(
	ctx context.Context,
	companyID uint,
	mediaType MediaType,
) (int, error) {
	if m.countByCompanyAndTypeFn != nil {
		return m.countByCompanyAndTypeFn(
			ctx,
			companyID,
			mediaType,
		)
	}
	return 0, nil
}

func (m *mockRepository) Update(
	ctx context.Context,
	media *ProfileMedia,
) error {
	if m.updateFn != nil {
		return m.updateFn(ctx, media)
	}
	return nil
}

func (m *mockRepository) Delete(
	ctx context.Context,
	id uint,
) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id)
	}
	return nil
}

func (m *mockRepository) CanManageCompany(
	ctx context.Context,
	userID uint,
	companyID uint,
) (bool, error) {
	return true, nil
}

func (m *mockRepository) ListApprovedByUserID(
	ctx context.Context,
	userID uint,
) ([]ProfileMedia, error) {
	return m.ListByUserID(ctx, userID)
}

func (m *mockRepository) ListApprovedByCompanyID(
	ctx context.Context,
	companyID uint,
) ([]ProfileMedia, error) {
	return m.ListByCompanyID(ctx, companyID)
}

func (m *mockRepository) ListAllByUserID(
	ctx context.Context,
	userID uint,
) ([]ProfileMedia, error) {
	return m.ListByUserID(ctx, userID)
}

func (m *mockRepository) GetBySourceUploadKey(
	ctx context.Context,
	sourceUploadKey string,
) (*ProfileMedia, error) {
	return nil, ErrMediaNotFound
}

type mockMediaURLSigner struct {
	signFn func(context.Context, string) (string, error)
}

func (m *mockMediaURLSigner) CreateDownloadURL(
	ctx context.Context,
	objectKey string,
) (string, error) {
	if m.signFn != nil {
		return m.signFn(ctx, objectKey)
	}
	return "", nil
}

func TestService_CreateForUser_Success(t *testing.T) {
	repo := &mockRepository{
		countByUserAndTypeFn: func(
			ctx context.Context,
			userID uint,
			mediaType MediaType,
		) (int, error) {
			if userID != 10 {
				t.Fatalf(
					"expected userID 10 got %d",
					userID,
				)
			}

			if mediaType != MediaTypePortfolio {
				t.Fatalf(
					"expected portfolio got %s",
					mediaType,
				)
			}

			return 2, nil
		},
		createFn: func(
			ctx context.Context,
			media *ProfileMedia,
		) error {
			media.ID = 50
			return nil
		},
	}

	service := NewService(repo)

	result, err := service.CreateForUser(
		context.Background(),
		10,
		CreateMediaRequest{
			MediaType: MediaTypePortfolio,
			URL:       " https://example.com/work.jpg ",
			Caption:   " Kitchen clean ",
			SortOrder: 1,
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.ID != 50 {
		t.Fatalf(
			"expected ID 50 got %d",
			result.ID,
		)
	}

	if result.OwnerUserID == nil ||
		*result.OwnerUserID != 10 {
		t.Fatal("expected owner user ID 10")
	}

	if result.CompanyID != nil {
		t.Fatal("expected company ID to be nil")
	}

	if result.URL != "https://example.com/work.jpg" {
		t.Fatalf(
			"unexpected URL: %s",
			result.URL,
		)
	}

	if result.Caption != "Kitchen clean" {
		t.Fatalf(
			"unexpected caption: %s",
			result.Caption,
		)
	}
}

func TestService_CreateForUser_InvalidUser(t *testing.T) {
	service := NewService(&mockRepository{})

	_, err := service.CreateForUser(
		context.Background(),
		0,
		CreateMediaRequest{
			MediaType: MediaTypePortfolio,
			URL:       "https://example.com/photo.jpg",
		},
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf(
			"expected ErrInvalidInput got %v",
			err,
		)
	}
}

func TestService_CreateForUser_EmptyURL(t *testing.T) {
	service := NewService(&mockRepository{})

	_, err := service.CreateForUser(
		context.Background(),
		1,
		CreateMediaRequest{
			MediaType: MediaTypePortfolio,
			URL:       "   ",
		},
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf(
			"expected ErrInvalidInput got %v",
			err,
		)
	}
}

func TestService_CreateForUser_InvalidMediaType(t *testing.T) {
	service := NewService(&mockRepository{})

	_, err := service.CreateForUser(
		context.Background(),
		1,
		CreateMediaRequest{
			MediaType: MediaTypeCompanyLogo,
			URL:       "https://example.com/logo.jpg",
		},
	)

	if !errors.Is(err, ErrInvalidMediaType) {
		t.Fatalf(
			"expected ErrInvalidMediaType got %v",
			err,
		)
	}
}

func TestService_CreateForUser_ProfilePhotoLimit(t *testing.T) {
	repo := &mockRepository{
		countByUserAndTypeFn: func(
			context.Context,
			uint,
			MediaType,
		) (int, error) {
			return 1, nil
		},
	}

	service := NewService(repo)

	_, err := service.CreateForUser(
		context.Background(),
		1,
		CreateMediaRequest{
			MediaType: MediaTypeProfilePhoto,
			URL:       "https://example.com/profile.jpg",
		},
	)

	if !errors.Is(
		err,
		ErrProfilePhotoLimitReached,
	) {
		t.Fatalf(
			"expected profile photo limit error got %v",
			err,
		)
	}
}

func TestService_CreateForUser_PortfolioLimit(t *testing.T) {
	repo := &mockRepository{
		countByUserAndTypeFn: func(
			context.Context,
			uint,
			MediaType,
		) (int, error) {
			return 6, nil
		},
	}

	service := NewService(repo)

	_, err := service.CreateForUser(
		context.Background(),
		1,
		CreateMediaRequest{
			MediaType: MediaTypePortfolio,
			URL:       "https://example.com/work.jpg",
		},
	)

	if !errors.Is(
		err,
		ErrPortfolioLimitReached,
	) {
		t.Fatalf(
			"expected portfolio limit error got %v",
			err,
		)
	}
}

func TestService_CreateForUser_PricingLimit(t *testing.T) {
	repo := &mockRepository{
		countByUserAndTypeFn: func(
			context.Context,
			uint,
			MediaType,
		) (int, error) {
			return 1, nil
		},
	}

	service := NewService(repo)

	_, err := service.CreateForUser(
		context.Background(),
		1,
		CreateMediaRequest{
			MediaType: MediaTypePricing,
			URL:       "https://example.com/pricing.jpg",
		},
	)

	if !errors.Is(
		err,
		ErrPricingLimitReached,
	) {
		t.Fatalf(
			"expected pricing limit error got %v",
			err,
		)
	}
}

func TestService_CreateForUser_CountError(t *testing.T) {
	expectedErr := errors.New("count failed")

	repo := &mockRepository{
		countByUserAndTypeFn: func(
			context.Context,
			uint,
			MediaType,
		) (int, error) {
			return 0, expectedErr
		},
	}

	service := NewService(repo)

	_, err := service.CreateForUser(
		context.Background(),
		1,
		CreateMediaRequest{
			MediaType: MediaTypePortfolio,
			URL:       "https://example.com/work.jpg",
		},
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected repository error got %v",
			err,
		)
	}
}

func TestService_CreateForUser_CreateError(t *testing.T) {
	expectedErr := errors.New("create failed")

	repo := &mockRepository{
		countByUserAndTypeFn: func(
			context.Context,
			uint,
			MediaType,
		) (int, error) {
			return 0, nil
		},
		createFn: func(
			context.Context,
			*ProfileMedia,
		) error {
			return expectedErr
		},
	}

	service := NewService(repo)

	_, err := service.CreateForUser(
		context.Background(),
		1,
		CreateMediaRequest{
			MediaType: MediaTypePortfolio,
			URL:       "https://example.com/work.jpg",
		},
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected repository error got %v",
			err,
		)
	}
}

func TestService_CreateForCompany_Success(t *testing.T) {
	repo := &mockRepository{
		countByCompanyAndTypeFn: func(
			ctx context.Context,
			companyID uint,
			mediaType MediaType,
		) (int, error) {
			if companyID != 7 {
				t.Fatalf(
					"expected companyID 7 got %d",
					companyID,
				)
			}

			return 0, nil
		},
		createFn: func(
			ctx context.Context,
			media *ProfileMedia,
		) error {
			media.ID = 99
			return nil
		},
	}

	service := NewService(repo)

	result, err := service.CreateForCompany(
		context.Background(),
		99,
		7,
		CreateMediaRequest{
			MediaType: MediaTypeCompanyLogo,
			URL:       "https://example.com/logo.jpg",
		},
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.ID != 99 {
		t.Fatalf(
			"expected ID 99 got %d",
			result.ID,
		)
	}

	if result.CompanyID == nil ||
		*result.CompanyID != 7 {
		t.Fatal("expected company ID 7")
	}

	if result.OwnerUserID != nil {
		t.Fatal("expected owner user ID to be nil")
	}
}

func TestService_CreateForCompany_ProfilePhotoRejected(
	t *testing.T,
) {
	service := NewService(&mockRepository{})

	_, err := service.CreateForCompany(
		context.Background(),
		99,
		7,
		CreateMediaRequest{
			MediaType: MediaTypeProfilePhoto,
			URL:       "https://example.com/profile.jpg",
		},
	)

	if !errors.Is(err, ErrInvalidMediaType) {
		t.Fatalf(
			"expected ErrInvalidMediaType got %v",
			err,
		)
	}
}

func TestService_CreateForCompany_LogoLimit(t *testing.T) {
	repo := &mockRepository{
		countByCompanyAndTypeFn: func(
			context.Context,
			uint,
			MediaType,
		) (int, error) {
			return 1, nil
		},
	}

	service := NewService(repo)

	_, err := service.CreateForCompany(
		context.Background(),
		99,
		7,
		CreateMediaRequest{
			MediaType: MediaTypeCompanyLogo,
			URL:       "https://example.com/logo.jpg",
		},
	)

	if !errors.Is(
		err,
		ErrCompanyLogoLimitReached,
	) {
		t.Fatalf(
			"expected company logo limit error got %v",
			err,
		)
	}
}

func TestService_ListForUser_Success(t *testing.T) {
	repo := &mockRepository{
		listByUserIDFn: func(
			ctx context.Context,
			userID uint,
		) ([]ProfileMedia, error) {
			return []ProfileMedia{
				{
					ID:               1,
					MediaType:        MediaTypePortfolio,
					ModerationStatus: ModerationApproved,
				},
			}, nil
		},
	}

	service := NewService(repo)

	result, err := service.ListForUser(
		context.Background(),
		10,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result) != 1 {
		t.Fatalf(
			"expected 1 media item got %d",
			len(result),
		)
	}
}

func TestService_ListForCompany_Success(t *testing.T) {
	repo := &mockRepository{
		listByCompanyIDFn: func(
			ctx context.Context,
			companyID uint,
		) ([]ProfileMedia, error) {
			return []ProfileMedia{
				{
					ID:               1,
					MediaType:        MediaTypeCompanyLogo,
					ModerationStatus: ModerationApproved,
				},
			}, nil
		},
	}

	service := NewService(repo)

	result, err := service.ListForCompany(
		context.Background(),
		5,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result) != 1 {
		t.Fatalf(
			"expected 1 media item got %d",
			len(result),
		)
	}
}

func TestService_UpdateForUser_Success(t *testing.T) {
	userID := uint(10)

	repo := &mockRepository{
		getByIDFn: func(
			context.Context,
			uint,
		) (*ProfileMedia, error) {
			return &ProfileMedia{
				ID:          8,
				OwnerUserID: &userID,
				Caption:     "old",
			}, nil
		},
	}

	service := NewService(repo)

	result, err := service.UpdateForUser(
		context.Background(),
		10,
		8,
		UpdateMediaRequest{
			Caption:   " New caption ",
			SortOrder: 3,
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Caption != "New caption" {
		t.Fatalf(
			"unexpected caption %q",
			result.Caption,
		)
	}

	if result.SortOrder != 3 {
		t.Fatalf(
			"expected sort order 3 got %d",
			result.SortOrder,
		)
	}
}

func TestService_UpdateForUser_Forbidden(t *testing.T) {
	otherUserID := uint(20)

	repo := &mockRepository{
		getByIDFn: func(
			context.Context,
			uint,
		) (*ProfileMedia, error) {
			return &ProfileMedia{
				ID:          8,
				OwnerUserID: &otherUserID,
			}, nil
		},
	}

	service := NewService(repo)

	_, err := service.UpdateForUser(
		context.Background(),
		10,
		8,
		UpdateMediaRequest{},
	)

	if !errors.Is(err, Errforbidden) {
		t.Fatalf(
			"expected ErrForbidden got %v",
			err,
		)
	}
}

func TestService_UpdateForCompany_Forbidden(t *testing.T) {
	otherCompanyID := uint(20)

	repo := &mockRepository{
		getByIDFn: func(
			context.Context,
			uint,
		) (*ProfileMedia, error) {
			return &ProfileMedia{
				ID:        8,
				CompanyID: &otherCompanyID,
			}, nil
		},
	}

	service := NewService(repo)

	_, err := service.UpdateForCompany(
		context.Background(),
		99,
		10,
		8,
		UpdateMediaRequest{},
	)

	if !errors.Is(err, Errforbidden) {
		t.Fatalf(
			"expected ErrForbidden got %v",
			err,
		)
	}
}

func TestService_DeleteForUser_Success(t *testing.T) {
	userID := uint(10)
	deleteCalled := false

	repo := &mockRepository{
		getByIDFn: func(
			context.Context,
			uint,
		) (*ProfileMedia, error) {
			return &ProfileMedia{
				ID:          3,
				OwnerUserID: &userID,
			}, nil
		},
		deleteFn: func(
			ctx context.Context,
			id uint,
		) error {
			deleteCalled = true

			if id != 3 {
				t.Fatalf(
					"expected ID 3 got %d",
					id,
				)
			}

			return nil
		},
	}

	service := NewService(repo)

	err := service.DeleteForUser(
		context.Background(),
		10,
		3,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !deleteCalled {
		t.Fatal("expected delete to be called")
	}
}

func TestService_DeleteForUser_Forbidden(t *testing.T) {
	otherUserID := uint(11)

	repo := &mockRepository{
		getByIDFn: func(
			context.Context,
			uint,
		) (*ProfileMedia, error) {
			return &ProfileMedia{
				ID:          3,
				OwnerUserID: &otherUserID,
			}, nil
		},
	}

	service := NewService(repo)

	err := service.DeleteForUser(
		context.Background(),
		10,
		3,
	)

	if !errors.Is(err, Errforbidden) {
		t.Fatalf(
			"expected ErrForbidden got %v",
			err,
		)
	}
}

func TestService_DeleteForCompany_Success(t *testing.T) {
	companyID := uint(5)

	repo := &mockRepository{
		getByIDFn: func(
			context.Context,
			uint,
		) (*ProfileMedia, error) {
			return &ProfileMedia{
				ID:        12,
				CompanyID: &companyID,
			}, nil
		},
	}

	service := NewService(repo)

	err := service.DeleteForCompany(
		context.Background(),
		99,
		5,
		12,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateMediaLimit(t *testing.T) {
	tests := []struct {
		name      string
		mediaType MediaType
		count     int
		expected  error
	}{
		{
			name:      "profile photo allowed",
			mediaType: MediaTypeProfilePhoto,
			count:     0,
			expected:  nil,
		},
		{
			name:      "profile photo blocked",
			mediaType: MediaTypeProfilePhoto,
			count:     1,
			expected:  ErrProfilePhotoLimitReached,
		},
		{
			name:      "portfolio fifth allowed",
			mediaType: MediaTypePortfolio,
			count:     5,
			expected:  nil,
		},
		{
			name:      "portfolio seventh blocked",
			mediaType: MediaTypePortfolio,
			count:     6,
			expected:  ErrPortfolioLimitReached,
		},
		{
			name:      "pricing blocked",
			mediaType: MediaTypePricing,
			count:     1,
			expected:  ErrPricingLimitReached,
		},
		{
			name:      "company logo blocked",
			mediaType: MediaTypeCompanyLogo,
			count:     1,
			expected:  ErrCompanyLogoLimitReached,
		},
		{
			name:      "unknown media type",
			mediaType: MediaType("banana"),
			count:     0,
			expected:  ErrInvalidMediaType,
		},
	}

	for _, test := range tests {
		t.Run(
			test.name,
			func(t *testing.T) {
				err := validateMediaLimit(
					test.mediaType,
					test.count,
				)

				if !errors.Is(
					err,
					test.expected,
				) {
					t.Fatalf(
						"expected %v got %v",
						test.expected,
						err,
					)
				}
			},
		)
	}
}

var _ Repository = (*mockRepository)(nil)

func TestService_SignApprovedMedia_Security(t *testing.T) {
	tests := []struct {
		name       string
		status     ModerationStatus
		storageKey string
		wantSigned bool
		wantCalls  int
	}{
		{
			name:       "approved image receives signed URL",
			status:     ModerationApproved,
			storageKey: "media/users/15/approved.jpg",
			wantSigned: true,
			wantCalls:  1,
		},
		{
			name:       "pending image never receives signed URL",
			status:     ModerationPending,
			storageKey: "media/users/15/pending.jpg",
			wantCalls:  0,
		},
		{
			name:       "rejected image never receives signed URL",
			status:     ModerationRejected,
			storageKey: "media/users/15/rejected.jpg",
			wantCalls:  0,
		},
		{
			name:      "approved image without storage key",
			status:    ModerationApproved,
			wantCalls: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0

			service := NewService(&mockRepository{})
			service.SetMediaURLSigner(&mockMediaURLSigner{
				signFn: func(
					ctx context.Context,
					key string,
				) (string, error) {
					calls++

					if key != tt.storageKey {
						t.Fatalf(
							"unexpected storage key %q",
							key,
						)
					}

					return "https://example.com/signed-image", nil
				},
			})

			items := []ProfileMedia{
				{
					ID:               15,
					ModerationStatus: tt.status,
					StorageKey:       tt.storageKey,
					URL:              "https://example.com/old-url",
				},
			}

			result, err := service.signApprovedMedia(
				context.Background(),
				items,
			)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if calls != tt.wantCalls {
				t.Fatalf(
					"expected %d signing calls, got %d",
					tt.wantCalls,
					calls,
				)
			}

			if tt.wantSigned {
				if len(result) != 1 {
					t.Fatalf("expected one approved image, got %d", len(result))
				}

				if result[0].URL != "https://example.com/signed-image" {
					t.Fatalf("expected signed URL, got %q", result[0].URL)
				}
			} else if tt.status != ModerationApproved {
				if len(result) != 0 {
					t.Fatalf("expected no unapproved images, got %d", len(result))
				}
			} else {
				if len(result) != 1 || result[0].URL != "" {
					t.Fatalf("expected approved image without a URL, got %+v", result)
				}
			}
		})
	}
}

func TestService_SignApprovedMedia_SigningFailure(t *testing.T) {
	expectedErr := errors.New("S3 signing failed")

	service := NewService(&mockRepository{})
	service.SetMediaURLSigner(&mockMediaURLSigner{
		signFn: func(
			context.Context,
			string,
		) (string, error) {
			return "", expectedErr
		},
	})

	_, err := service.signApprovedMedia(
		context.Background(),
		[]ProfileMedia{
			{
				ID:               6,
				ModerationStatus: ModerationApproved,
				StorageKey:       "media/users/15/photo.jpg",
			},
		},
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected signing error, got %v",
			err,
		)
	}
}

func TestService_SignApprovedMedia_NoSigner(t *testing.T) {
	service := NewService(&mockRepository{})

	result, err := service.signApprovedMedia(
		context.Background(),
		[]ProfileMedia{
			{
				ID:               6,
				ModerationStatus: ModerationApproved,
				StorageKey:       "media/users/15/photo.jpg",
				URL:              "https://example.com/old-url",
			},
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result[0].URL != "" {
		t.Fatalf(
			"expected empty URL without signer, got %q",
			result[0].URL,
		)
	}
}

func TestService_ListForUser_SignsOnlyApproved(t *testing.T) {
	signingCalls := 0

	repo := &mockRepository{
		listByUserIDFn: func(
			_ context.Context,
			userID uint,
		) ([]ProfileMedia, error) {
			if userID != 15 {
				t.Fatalf("expected user 15, got %d", userID)
			}

			return []ProfileMedia{
				{
					ID:               6,
					ModerationStatus: ModerationApproved,
					StorageKey:       "media/users/15/approved.jpg",
				},
				{
					ID:               8,
					ModerationStatus: ModerationPending,
					StorageKey:       "media/users/15/pending.jpg",
				},
				{
					ID:               7,
					ModerationStatus: ModerationRejected,
					StorageKey:       "media/users/15/rejected.jpg",
				},
			}, nil
		},
	}

	service := NewService(repo)
	service.SetMediaURLSigner(&mockMediaURLSigner{
		signFn: func(
			_ context.Context,
			key string,
		) (string, error) {
			signingCalls++

			if key != "media/users/15/approved.jpg" {
				t.Fatalf("attempted to sign unapproved key %q", key)
			}

			return "https://example.com/approved-signed", nil
		},
	})

	items, err := service.ListForUser(context.Background(), 15)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if signingCalls != 1 {
		t.Fatalf("expected one signing call, got %d", signingCalls)
	}

	if len(items) != 1 {
		t.Fatalf(
			"expected only one approved image, got %d",
			len(items),
		)
	}

	if items[0].ID != 6 {
		t.Fatalf(
			"expected approved image ID 6, got %d",
			items[0].ID,
		)
	}

	if items[0].URL != "https://example.com/approved-signed" {
		t.Fatal("approved image did not receive signed URL")
	}
}

func TestService_ListForCompany_SignsApproved(t *testing.T) {
	signingCalls := 0

	repo := &mockRepository{
		listByCompanyIDFn: func(
			_ context.Context,
			companyID uint,
		) ([]ProfileMedia, error) {
			if companyID != 5 {
				t.Fatalf("expected company 5, got %d", companyID)
			}

			return []ProfileMedia{
				{
					ID:               20,
					ModerationStatus: ModerationApproved,
					StorageKey:       "media/companies/5/logo.jpg",
				},
			}, nil
		},
	}

	service := NewService(repo)
	service.SetMediaURLSigner(&mockMediaURLSigner{
		signFn: func(
			_ context.Context,
			key string,
		) (string, error) {
			signingCalls++

			if key != "media/companies/5/logo.jpg" {
				t.Fatalf("unexpected company key %q", key)
			}

			return "https://example.com/company-signed", nil
		},
	})

	items, err := service.ListForCompany(context.Background(), 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(items) != 1 {
		t.Fatalf("expected one company image, got %d", len(items))
	}

	if signingCalls != 1 {
		t.Fatalf("expected one signing call, got %d", signingCalls)
	}

	if items[0].URL != "https://example.com/company-signed" {
		t.Fatal("company image did not receive signed URL")
	}
}
