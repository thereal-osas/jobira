package bookings

import (
	"context"
	"errors"
	"testing"
	"time"
)

type mockRecurringBookingRepository struct {
	createFn func(
		context.Context,
		CreateRecurringSeriesParams,
	) (*RecurringBookingSeriesResponse, error)
}

func (m *mockRecurringBookingRepository) CreateSeriesWithBookings(
	ctx context.Context,
	params CreateRecurringSeriesParams,
) (*RecurringBookingSeriesResponse, error) {
	if m.createFn != nil {
		return m.createFn(ctx, params)
	}
	return &RecurringBookingSeriesResponse{}, nil
}

func validRecurringTestRequest() CreateRecurringBookingRequest {
	return CreateRecurringBookingRequest{
		JobID:           30,
		CleanerID:       20,
		Frequency:       "weekly",
		Timezone:        "Europe/London",
		LocalStartTime:  "09:00",
		DurationMinutes: 120,
		StartsOn:        "2027-03-22",
		EndsOn:          "2027-04-05",
	}
}

func TestService_CreateRecurring_MissingDependencies(t *testing.T) {
	service := NewService(
		&mockRepository{},
		nil, nil, nil, nil, nil, nil,
	)

	_, err := service.CreateRecurring(
		context.Background(),
		10,
		validRecurringTestRequest(),
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_CreateRecurring_InvalidSchedule(t *testing.T) {
	service := NewService(
		&mockRepository{},
		nil, nil, nil, nil, nil, nil,
	)

	service.SetRecurringBookingRepository(
		&mockRecurringBookingRepository{},
	)

	service.SetCompanyAttribution(
		&mockBookingCompanyAttribution{},
	)

	service.SetAvailabilityChecker(
		&mockRecurringAvailabilityChecker{},
	)

	req := validRecurringTestRequest()
	req.Frequency = "daily"

	_, err := service.CreateRecurring(
		context.Background(),
		10,
		req,
	)

	if !errors.Is(err, ErrInvalidRecurringSchedule) {
		t.Fatalf(
			"expected ErrInvalidRecurringSchedule, got %v",
			err,
		)
	}
}

func TestService_CreateRecurring_Forbidden(t *testing.T) {
	service := NewService(
		&mockRepository{},
		nil, nil, nil, nil, nil, nil,
	)

	service.SetRecurringBookingRepository(
		&mockRecurringBookingRepository{
			createFn: func(
				ctx context.Context,
				params CreateRecurringSeriesParams,
			) (*RecurringBookingSeriesResponse, error) {
				t.Fatal("repository must not be called")
				return nil, nil
			},
		},
	)

	service.SetCompanyAttribution(
		&mockBookingCompanyAttribution{
			getHiringCompanyIDFn: func(
				ctx context.Context,
				jobID uint,
				clientID uint,
			) (*uint, error) {
				if jobID != 30 || clientID != 10 {
					t.Fatal("incorrect ownership arguments")
				}
				return nil, ErrForbidden
			},
		},
	)

	service.SetAvailabilityChecker(
		&mockRecurringAvailabilityChecker{},
	)

	_, err := service.CreateRecurring(
		context.Background(),
		10,
		validRecurringTestRequest(),
	)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

type mockRecurringAvailabilityChecker struct {
	validateFn func(
		context.Context,
		uint,
		time.Time,
		time.Time,
	) error

	bufferFn func(context.Context, uint) (int, error)
}

func (m *mockRecurringAvailabilityChecker) ValidateBookingSlot(
	ctx context.Context,
	cleanerID uint,
	startAt time.Time,
	endAt time.Time,
) error {
	if m.validateFn != nil {
		return m.validateFn(ctx, cleanerID, startAt, endAt)
	}
	return nil
}

func (m *mockRecurringAvailabilityChecker) BookingBufferMinutes(
	ctx context.Context,
	cleanerID uint,
) (int, error) {
	if m.bufferFn != nil {
		return m.bufferFn(ctx, cleanerID)
	}
	return 0, nil
}

func TestService_CreateRecurring_Unavailable(t *testing.T) {
	repo := &mockRepository{}
	persisted := false
	validations := 0
	unavailable := errors.New("cleaner unavailable")

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	service.SetRecurringBookingRepository(
		&mockRecurringBookingRepository{
			createFn: func(
				ctx context.Context,
				params CreateRecurringSeriesParams,
			) (*RecurringBookingSeriesResponse, error) {
				persisted = true
				return nil, nil
			},
		},
	)

	service.SetCompanyAttribution(
		&mockBookingCompanyAttribution{},
	)

	service.SetAvailabilityChecker(
		&mockRecurringAvailabilityChecker{
			validateFn: func(
				ctx context.Context,
				cleanerID uint,
				startAt time.Time,
				endAt time.Time,
			) error {
				validations++
				if validations == 2 {
					return unavailable
				}
				return nil
			},
		},
	)

	_, err := service.CreateRecurring(
		context.Background(),
		10,
		validRecurringTestRequest(),
	)

	if !errors.Is(err, unavailable) {
		t.Fatalf("expected unavailable error, got %v", err)
	}

	if validations != 2 {
		t.Fatalf("expected 2 validations, got %d", validations)
	}

	if persisted {
		t.Fatal("series persisted despite unavailable appointment")
	}
}

func TestService_CreateRecurring_BookingConflict(t *testing.T) {
	repo := &mockRepository{}
	repo.hasScheduleConflictFn = func(
		ctx context.Context,
		cleanerID uint,
		startAt time.Time,
		endAt time.Time,
		excludeBookingID uint,
	) (bool, error) {
		return true, nil
	}

	persisted := false

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	service.SetRecurringBookingRepository(
		&mockRecurringBookingRepository{
			createFn: func(
				ctx context.Context,
				params CreateRecurringSeriesParams,
			) (*RecurringBookingSeriesResponse, error) {
				persisted = true
				return nil, nil
			},
		},
	)

	service.SetCompanyAttribution(
		&mockBookingCompanyAttribution{},
	)

	service.SetAvailabilityChecker(
		&mockRecurringAvailabilityChecker{},
	)

	_, err := service.CreateRecurring(
		context.Background(),
		10,
		validRecurringTestRequest(),
	)

	if !errors.Is(err, ErrBookingConflict) {
		t.Fatalf("expected ErrBookingConflict, got %v", err)
	}

	if persisted {
		t.Fatal("series persisted despite booking conflict")
	}
}

func TestService_CreateRecurring_BookingBuffer(t *testing.T) {
	repo := &mockRepository{}
	checks := 0

	repo.hasScheduleConflictFn = func(
		ctx context.Context,
		cleanerID uint,
		startAt time.Time,
		endAt time.Time,
		excludeBookingID uint,
	) (bool, error) {
		checks++

		if cleanerID != 20 || excludeBookingID != 0 {
			t.Fatal("incorrect conflict query arguments")
		}

		if endAt.Sub(startAt) != 180*time.Minute {
			t.Fatalf(
				"expected 180-minute conflict window, got %v",
				endAt.Sub(startAt),
			)
		}

		return false, nil
	}

	persisted := false

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	service.SetRecurringBookingRepository(
		&mockRecurringBookingRepository{
			createFn: func(
				ctx context.Context,
				params CreateRecurringSeriesParams,
			) (*RecurringBookingSeriesResponse, error) {
				persisted = true

				if len(params.Slots) != 3 {
					t.Fatalf(
						"expected 3 appointments, got %d",
						len(params.Slots),
					)
				}

				return &RecurringBookingSeriesResponse{}, nil
			},
		},
	)

	service.SetCompanyAttribution(
		&mockBookingCompanyAttribution{},
	)

	service.SetAvailabilityChecker(
		&mockRecurringAvailabilityChecker{
			bufferFn: func(
				ctx context.Context,
				cleanerID uint,
			) (int, error) {
				return 30, nil
			},
		},
	)

	_, err := service.CreateRecurring(
		context.Background(),
		10,
		validRecurringTestRequest(),
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if checks != 3 {
		t.Fatalf("expected 3 conflict checks, got %d", checks)
	}

	if !persisted {
		t.Fatal("expected recurring repository to be called")
	}
}

func TestService_CreateRecurring_Success(t *testing.T) {
	const (
		clientID       uint = 10
		cleanerID      uint = 20
		jobID          uint = 30
		companyIDValue uint = 40
		appIDValue     uint = 50
	)

	req := validRecurringTestRequest()
	appID := appIDValue
	companyID := companyIDValue
	req.ApplicationID = &appID

	conflictChecks := 0
	availabilityChecks := 0
	persistCalls := 0

	repo := &mockRepository{
		hasScheduleConflictFn: func(
			ctx context.Context,
			id uint,
			startAt time.Time,
			endAt time.Time,
			excludeID uint,
		) (bool, error) {
			conflictChecks++

			if id != cleanerID || excludeID != 0 {
				t.Fatal("incorrect conflict-check identifiers")
			}

			return false, nil
		},
	}

	service := NewService(
		repo, nil, nil, nil, nil, nil, nil,
	)

	service.SetHiringCompanyAuthorizer(
		&recurringHiringCompanyAuthorizerMock{
			authorizeFn: func(
				ctx context.Context,
				id uint,
				userID uint,
			) (bool, error) {
				if id != companyID || userID != clientID {
					t.Fatal("incorrect company authorisation arguments")
				}

				return true, nil
			},
		},
	)

	service.SetCompanyAttribution(
		&mockBookingCompanyAttribution{
			getHiringCompanyIDFn: func(
				ctx context.Context,
				id uint,
				ownerID uint,
			) (*uint, error) {
				if id != jobID || ownerID != clientID {
					t.Fatal("incorrect job ownership arguments")
				}

				return &companyID, nil
			},
		},
	)

	service.SetAvailabilityChecker(
		&mockRecurringAvailabilityChecker{
			validateFn: func(
				ctx context.Context,
				id uint,
				startAt time.Time,
				endAt time.Time,
			) error {
				availabilityChecks++

				if id != cleanerID {
					t.Fatal("incorrect cleaner ID")
				}

				if endAt.Sub(startAt) != 2*time.Hour {
					t.Fatal("incorrect appointment duration")
				}

				return nil
			},
			bufferFn: func(
				ctx context.Context,
				id uint,
			) (int, error) {
				if id != cleanerID {
					t.Fatal("incorrect buffer cleaner ID")
				}

				return 15, nil
			},
		},
	)

	service.SetRecurringBookingRepository(
		&mockRecurringBookingRepository{
			createFn: func(
				ctx context.Context,
				params CreateRecurringSeriesParams,
			) (*RecurringBookingSeriesResponse, error) {
				persistCalls++

				if params.ClientID != clientID ||
					params.CleanerID != cleanerID ||
					params.JobID != jobID {
					t.Fatal("incorrect recurring booking identifiers")
				}

				if params.ApplicationID == nil ||
					*params.ApplicationID != appID {
					t.Fatal("application attribution missing")
				}

				if params.HiringCompanyID == nil ||
					*params.HiringCompanyID != companyID {
					t.Fatal("company attribution missing")
				}

				if params.Frequency != "weekly" ||
					params.Timezone != "Europe/London" ||
					params.DurationMinutes != 120 {
					t.Fatal("incorrect recurring schedule parameters")
				}

				if len(params.Slots) != 3 {
					t.Fatalf(
						"expected 3 appointments, got %d",
						len(params.Slots),
					)
				}

				for _, slot := range params.Slots {
					if !slot.EndAt.After(slot.StartAt) {
						t.Fatal("invalid generated appointment")
					}
				}

				return &RecurringBookingSeriesResponse{
					Series: RecurringBookingSeries{
						ID:        99,
						ClientID:  clientID,
						CleanerID: cleanerID,
						JobID:     jobID,
					},
				}, nil
			},
		},
	)

	result, err := service.CreateRecurring(
		context.Background(),
		clientID,
		req,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result == nil || result.Series.ID != 99 {
		t.Fatalf("unexpected recurring result: %+v", result)
	}

	if availabilityChecks != 3 {
		t.Fatalf(
			"expected 3 availability checks, got %d",
			availabilityChecks,
		)
	}

	if conflictChecks != 3 {
		t.Fatalf(
			"expected 3 conflict checks, got %d",
			conflictChecks,
		)
	}

	if persistCalls != 1 {
		t.Fatalf(
			"expected 1 atomic persistence call, got %d",
			persistCalls,
		)
	}
}

type recurringHiringCompanyAuthorizerMock struct {
	authorizeFn func(context.Context, uint, uint) (bool, error)
}

func (m *recurringHiringCompanyAuthorizerMock) CanManageCompany(
	ctx context.Context,
	companyID uint,
	userID uint,
) (bool, error) {
	return m.authorizeFn(ctx, companyID, userID)
}
