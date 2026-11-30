package repeatbookings

import (
	"context"
	"errors"
	"testing"
	"time"

	availabilitydomain "github.com/rodrigueghenda/jobira/internal/domain/availability"
)

type mockBlockChecker struct {
	isBlockedFn func(
		context.Context,
		uint,
		uint,
	) (bool, error)
}

func (m *mockBlockChecker) IsBlocked(
	ctx context.Context,
	clientID uint,
	cleanerID uint,
) (bool, error) {
	if m.isBlockedFn != nil {
		return m.isBlockedFn(
			ctx,
			clientID,
			cleanerID,
		)
	}

	return false, nil
}

type mockAvailabilityChecker struct {
	listByCleanerIDFn func(
		context.Context,
		uint,
	) ([]availabilitydomain.CleanerAvailability, error)

	getSettingsFn func(
		context.Context,
		uint,
	) (*availabilitydomain.AvailabilitySettings, error)
}

func (m *mockAvailabilityChecker) ListByCleanerID(
	ctx context.Context,
	cleanerID uint,
) ([]availabilitydomain.CleanerAvailability, error) {
	if m.listByCleanerIDFn != nil {
		return m.listByCleanerIDFn(ctx, cleanerID)
	}

	return nil, nil
}

func (m *mockAvailabilityChecker) GetSettings(
	ctx context.Context,
	cleanerID uint,
) (*availabilitydomain.AvailabilitySettings, error) {
	if m.getSettingsFn != nil {
		return m.getSettingsFn(ctx, cleanerID)
	}

	return &availabilitydomain.AvailabilitySettings{
		CleanerID: cleanerID,
		Timezone:  "Europe/London",
	}, nil
}

func TestService_Create_BlockCheckerError_Edge(t *testing.T) {
	expectedErr := errors.New("block check failed")

	blockChecker := &mockBlockChecker{
		isBlockedFn: func(
			ctx context.Context,
			clientID uint,
			cleanerID uint,
		) (bool, error) {
			if clientID != 5 {
				t.Fatalf(
					"expected client ID 5, got %d",
					clientID,
				)
			}

			if cleanerID != 8 {
				t.Fatalf(
					"expected cleaner ID 8, got %d",
					cleanerID,
				)
			}

			return false, expectedErr
		},
	}

	service := NewService(
		&mockRepository{},
		nil,
		blockChecker,
		nil,
	)

	booking, err := service.Create(
		context.Background(),
		5,
		8,
		CreateRepeatBookingRequest{
			Title:       "Weekly clean",
			Description: "Clean a flat",
			Location:    "London",
			JobType:     "domestic",
		},
	)

	if booking != nil {
		t.Fatalf(
			"expected nil booking, got %+v",
			booking,
		)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected %v, got %v",
			expectedErr,
			err,
		)
	}
}

func TestService_Create_Blocked_Edge(t *testing.T) {
	blockChecker := &mockBlockChecker{
		isBlockedFn: func(
			context.Context,
			uint,
			uint,
		) (bool, error) {
			return true, nil
		},
	}

	service := NewService(
		&mockRepository{},
		nil,
		blockChecker,
		nil,
	)

	booking, err := service.Create(
		context.Background(),
		5,
		8,
		CreateRepeatBookingRequest{
			Title:       "Weekly clean",
			Description: "Clean a flat",
			Location:    "London",
			JobType:     "domestic",
		},
	)

	if booking != nil {
		t.Fatalf(
			"expected nil booking, got %+v",
			booking,
		)
	}

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf(
			"expected ErrForbidden, got %v",
			err,
		)
	}
}

func TestService_Create_BlockCheckerAllows_Edge(t *testing.T) {
	blockChecked := false

	blockChecker := &mockBlockChecker{
		isBlockedFn: func(
			context.Context,
			uint,
			uint,
		) (bool, error) {
			blockChecked = true
			return false, nil
		},
	}

	repo := &mockRepository{
		createJobFn: func(
			context.Context,
			uint,
			CreateRepeatBookingRequest,
		) (uint, error) {
			return 12, nil
		},
		createRepeatBookingFn: func(
			context.Context,
			*RepeatBooking,
		) error {
			return nil
		},
	}

	service := NewService(
		repo,
		nil,
		blockChecker,
		nil,
	)

	booking, err := service.Create(
		context.Background(),
		5,
		8,
		CreateRepeatBookingRequest{
			Title:       "Weekly clean",
			Description: "Clean a flat",
			Location:    "London",
			JobType:     "domestic",
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if booking == nil {
		t.Fatal("expected repeat booking")
	}

	if !blockChecked {
		t.Fatal("expected block checker to be called")
	}
}

func TestService_BookingAgain_BlockCheckerError_Edge(
	t *testing.T,
) {
	expectedErr := errors.New("block check failed")

	repo := &mockRepository{
		getOriginBookingFn: func(
			context.Context,
			uint,
		) (*BookingSnapshot, error) {
			return &BookingSnapshot{
				ID:        10,
				JobID:     7,
				ClientID:  5,
				CleanerID: 8,
				Status:    "closed",
			}, nil
		},
	}

	blockChecker := &mockBlockChecker{
		isBlockedFn: func(
			context.Context,
			uint,
			uint,
		) (bool, error) {
			return false, expectedErr
		},
	}

	service := NewService(
		repo,
		nil,
		blockChecker,
		nil,
	)

	request, err := service.BookingAgain(
		context.Background(),
		10,
		5,
		futureBookingAgainRequest(""),
	)

	if request != nil {
		t.Fatalf(
			"expected nil request, got %+v",
			request,
		)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected %v, got %v",
			expectedErr,
			err,
		)
	}
}

func TestService_BookingAgain_Blocked_Edge(t *testing.T) {
	repo := &mockRepository{
		getOriginBookingFn: func(
			context.Context,
			uint,
		) (*BookingSnapshot, error) {
			return &BookingSnapshot{
				ID:        10,
				JobID:     7,
				ClientID:  5,
				CleanerID: 8,
				Status:    "completed",
			}, nil
		},
	}

	blockChecker := &mockBlockChecker{
		isBlockedFn: func(
			context.Context,
			uint,
			uint,
		) (bool, error) {
			return true, nil
		},
	}

	service := NewService(
		repo,
		nil,
		blockChecker,
		nil,
	)

	request, err := service.BookingAgain(
		context.Background(),
		10,
		5,
		futureBookingAgainRequest(""),
	)

	if request != nil {
		t.Fatalf(
			"expected nil request, got %+v",
			request,
		)
	}

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf(
			"expected ErrForbidden, got %v",
			err,
		)
	}
}

func TestService_BookingAgain_AvailabilityError_Edge(
	t *testing.T,
) {
	expectedErr := errors.New("availability lookup failed")

	repo := &mockRepository{
		getOriginBookingFn: func(
			context.Context,
			uint,
		) (*BookingSnapshot, error) {
			return &BookingSnapshot{
				ID:        10,
				JobID:     7,
				ClientID:  5,
				CleanerID: 8,
				Status:    "closed",
			}, nil
		},
	}

	availabilityChecker := &mockAvailabilityChecker{
		listByCleanerIDFn: func(
			context.Context,
			uint,
		) ([]availabilitydomain.CleanerAvailability, error) {
			return nil, expectedErr
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		availabilityChecker,
	)

	request, err := service.BookingAgain(
		context.Background(),
		10,
		5,
		futureBookingAgainRequest(""),
	)

	if request != nil {
		t.Fatalf(
			"expected nil request, got %+v",
			request,
		)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected %v, got %v",
			expectedErr,
			err,
		)
	}
}

func TestService_BookingAgain_NoAvailability_Edge(
	t *testing.T,
) {
	repo := &mockRepository{
		getOriginBookingFn: func(
			context.Context,
			uint,
		) (*BookingSnapshot, error) {
			return &BookingSnapshot{
				ID:        10,
				JobID:     7,
				ClientID:  5,
				CleanerID: 8,
				Status:    "closed",
			}, nil
		},
	}

	availabilityChecker := &mockAvailabilityChecker{
		listByCleanerIDFn: func(
			context.Context,
			uint,
		) ([]availabilitydomain.CleanerAvailability, error) {
			return []availabilitydomain.CleanerAvailability{}, nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		availabilityChecker,
	)

	request, err := service.BookingAgain(
		context.Background(),
		10,
		5,
		futureBookingAgainRequest(""),
	)

	if request != nil {
		t.Fatalf(
			"expected nil request, got %+v",
			request,
		)
	}

	if !errors.Is(err, ErrCleanerUnavailable) {
		t.Fatalf(
			"expected ErrForbidden, got %v",
			err,
		)
	}
}

func TestService_BookingAgain_WrongDateAvailability_Edge(
	t *testing.T,
) {
	requestedAt := time.Now().
		UTC().
		Add(48 * time.Hour).
		Truncate(time.Second)

	requestedEndAt := requestedAt.Add(2 * time.Hour)

	wrongAvailableDate := requestedAt.
		Add(24 * time.Hour).
		Format("2006-01-02")
	repo := &mockRepository{
		getOriginBookingFn: func(
			context.Context,
			uint,
		) (*BookingSnapshot, error) {
			return &BookingSnapshot{
				ID:        10,
				JobID:     7,
				ClientID:  5,
				CleanerID: 8,
				Status:    "completed",
			}, nil
		},
	}

	availabilityChecker := &mockAvailabilityChecker{
		listByCleanerIDFn: func(
			context.Context,
			uint,
		) ([]availabilitydomain.CleanerAvailability, error) {
			return []availabilitydomain.CleanerAvailability{
				{
					CleanerID:     8,
					AvailableDate: wrongAvailableDate,
					StartTime:     "09:00",
					EndTime:       "17:00",
					Status:        "available",
				},
			}, nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		availabilityChecker,
	)

	request, err := service.BookingAgain(
		context.Background(),
		10,
		5,
		BookingAgainRequest{
			ScheduledAt:    requestedAt.Format(time.RFC3339),
			ScheduledEndAt: requestedEndAt.Format(time.RFC3339),
		},
	)

	if request != nil {
		t.Fatalf(
			"expected nil request, got %+v",
			request,
		)
	}

	if !errors.Is(err, ErrCleanerUnavailable) {
		t.Fatalf(
			"expected ErrForbidden, got %v",
			err,
		)
	}
}

func TestService_BookingAgain_UnavailableStatus_Edge(
	t *testing.T,
) {
	requestedAt := time.Now().
		UTC().
		Add(48 * time.Hour).
		Truncate(time.Second)

	requestedEndAt := requestedAt.Add(2 * time.Hour)

	repo := &mockRepository{
		getOriginBookingFn: func(
			context.Context,
			uint,
		) (*BookingSnapshot, error) {
			return &BookingSnapshot{
				ID:        10,
				JobID:     7,
				ClientID:  5,
				CleanerID: 8,
				Status:    "closed",
			}, nil
		},
	}

	availabilityChecker := &mockAvailabilityChecker{
		listByCleanerIDFn: func(
			context.Context,
			uint,
		) ([]availabilitydomain.CleanerAvailability, error) {
			return []availabilitydomain.CleanerAvailability{
				{
					CleanerID:     8,
					AvailableDate: requestedAt.Format("2006-01-02"),
					StartTime:     "09:00",
					EndTime:       "17:00",
					Status:        "unavailable",
				},
			}, nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		availabilityChecker,
	)

	request, err := service.BookingAgain(
		context.Background(),
		10,
		5,
		BookingAgainRequest{
			ScheduledAt:    requestedAt.Format(time.RFC3339),
			ScheduledEndAt: requestedEndAt.Format(time.RFC3339),
		},
	)

	if request != nil {
		t.Fatalf(
			"expected nil request, got %+v",
			request,
		)
	}

	if !errors.Is(err, ErrCleanerUnavailable) {
		t.Fatalf(
			"expected ErrForbidden, got %v",
			err,
		)
	}
}

func TestService_BookingAgain_AvailableSuccess_Edge(
	t *testing.T,
) {
	transactionCalled := false

	tomorrow := time.Now().
		UTC().
		Add(48 * time.Hour)

	scheduledAt := time.Date(
		tomorrow.Year(),
		tomorrow.Month(),
		tomorrow.Day(),
		10,
		0,
		0,
		0,
		time.UTC,
	)

	scheduledEndAt := scheduledAt.Add(2 * time.Hour)

	repo := &mockRepository{
		getOriginBookingFn: func(
			context.Context,
			uint,
		) (*BookingSnapshot, error) {
			return &BookingSnapshot{
				ID:        10,
				JobID:     7,
				ClientID:  5,
				CleanerID: 8,
				Status:    "closed",
			}, nil
		},

		createBookAgainTransactionFn: func(
			ctx context.Context,
			input BookAgainTransaction,
		) (*RepeatBookingRequest, error) {
			if input.OriginalBookingID != 10 ||
				input.ClientID != 5 ||
				input.CleanerID != 8 ||
				input.JobID != 7 ||
				input.Status != "created" {
				t.Fatalf("incorrect transaction input: %+v", input)
			}

			if !input.ScheduledEndAt.After(input.ScheduledAt) {
				t.Fatal("invalid transaction scheduling range")
			}

			transactionCalled = true

			if input.BufferMinutes != 45 {
				t.Fatalf("expected configured buffer 45, got %d", input.BufferMinutes)
			}

			newBookingID := uint(40)
			scheduledEndAt := input.ScheduledEndAt

			return &RepeatBookingRequest{
				ID:                50,
				OriginalBookingID: input.OriginalBookingID,
				NewBookingID:      &newBookingID,
				ClientID:          input.ClientID,
				CleanerID:         input.CleanerID,
				JobID:             input.JobID,
				ScheduledAt:       input.ScheduledAt,
				ScheduledEndAt:    &scheduledEndAt,
				Status:            input.Status,
				Message:           input.Message,
			}, nil
		},
	}

	blockChecker := &mockBlockChecker{
		isBlockedFn: func(
			context.Context,
			uint,
			uint,
		) (bool, error) {
			return false, nil
		},
	}

	availabilityChecker := &mockAvailabilityChecker{
		getSettingsFn: func(
			ctx context.Context,
			cleanerID uint,
		) (*availabilitydomain.AvailabilitySettings, error) {
			if cleanerID != 8 {
				t.Fatalf("unexpected cleaner ID: %d", cleanerID)
			}

			return &availabilitydomain.AvailabilitySettings{
				CleanerID:     cleanerID,
				Timezone:      "UTC",
				BufferMinutes: 45,
			}, nil
		},
		listByCleanerIDFn: func(
			ctx context.Context,
			cleanerID uint,
		) ([]availabilitydomain.CleanerAvailability, error) {
			if cleanerID != 8 {
				t.Fatalf(
					"expected cleaner ID 8, got %d",
					cleanerID,
				)
			}

			return []availabilitydomain.CleanerAvailability{
				{
					CleanerID:     8,
					AvailableDate: scheduledAt.Format("2006-01-02"),
					StartTime:     "09:00",
					EndTime:       "17:00",
					Status:        "available",
				},
			}, nil
		},
	}

	service := NewService(
		repo,
		nil,
		blockChecker,
		availabilityChecker,
	)

	request, err := service.BookingAgain(
		context.Background(),
		10,
		5,
		BookingAgainRequest{
			ScheduledAt:    scheduledAt.Format(time.RFC3339),
			ScheduledEndAt: scheduledEndAt.Format(time.RFC3339),
			Message:        "  Please return again.  ",
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if request == nil {
		t.Fatal("expected repeat-booking request")
	}

	if request.ID != 50 {
		t.Fatalf(
			"expected request ID 50, got %d",
			request.ID,
		)
	}

	if request.Message != "Please return again." {
		t.Fatalf(
			"expected trimmed message, got %q",
			request.Message,
		)
	}

	if !transactionCalled {
		t.Fatal(
			"expected CreateBookAgainTransaction to be called",
		)
	}
}

func TestService_BookingAgain_ConvertsUTCToCleanerTimezone(t *testing.T) {
	repo := &mockRepository{
		getOriginBookingFn: func(
			ctx context.Context,
			bookingID uint,
		) (*BookingSnapshot, error) {
			return &BookingSnapshot{
				ID:        10,
				JobID:     7,
				ClientID:  5,
				CleanerID: 8,
				Status:    "completed",
			}, nil
		},

		createBookAgainTransactionFn: func(
			ctx context.Context,
			input BookAgainTransaction,
		) (*RepeatBookingRequest, error) {
			if input.OriginalBookingID != 10 ||
				input.ClientID != 5 ||
				input.CleanerID != 8 ||
				input.JobID != 7 ||
				input.Status != "created" {
				t.Fatalf("incorrect transaction input: %+v", input)
			}

			if !input.ScheduledEndAt.After(input.ScheduledAt) {
				t.Fatal("invalid transaction scheduling range")
			}

			if input.BufferMinutes != 0 {
				t.Fatalf("expected configured zero buffer, got %d", input.BufferMinutes)
			}

			if input.ScheduledAt.Format(time.RFC3339) !=
				"2027-07-02T09:00:00Z" {
				t.Fatal("original scheduled start was not preserved")
			}

			if input.ScheduledEndAt.Format(time.RFC3339) !=
				"2027-07-02T11:00:00Z" {
				t.Fatal("original scheduled end was not preserved")
			}

			newBookingID := uint(40)
			scheduledEndAt := input.ScheduledEndAt

			return &RepeatBookingRequest{
				ID:                50,
				OriginalBookingID: input.OriginalBookingID,
				NewBookingID:      &newBookingID,
				ClientID:          input.ClientID,
				CleanerID:         input.CleanerID,
				JobID:             input.JobID,
				ScheduledAt:       input.ScheduledAt,
				ScheduledEndAt:    &scheduledEndAt,
				Status:            input.Status,
				Message:           input.Message,
			}, nil
		},
	}

	availabilityChecker := &mockAvailabilityChecker{
		listByCleanerIDFn: func(
			ctx context.Context,
			cleanerID uint,
		) ([]availabilitydomain.CleanerAvailability, error) {
			return []availabilitydomain.CleanerAvailability{
				{
					CleanerID:     8,
					AvailableDate: "2027-07-02",
					StartTime:     "10:00",
					EndTime:       "12:00",
					Status:        "available",
				},
			}, nil
		},

		getSettingsFn: func(
			ctx context.Context,
			cleanerID uint,
		) (*availabilitydomain.AvailabilitySettings, error) {
			return &availabilitydomain.AvailabilitySettings{
				CleanerID: cleanerID,
				Timezone:  "Europe/London",
			}, nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		availabilityChecker,
	)

	request, err := service.BookingAgain(
		context.Background(),
		10,
		5,
		BookingAgainRequest{
			ScheduledAt:    "2027-07-02T09:00:00Z",
			ScheduledEndAt: "2027-07-02T11:00:00Z",
			Message:        "Timezone regression test",
		},
	)
	if err != nil {
		t.Fatalf(
			"expected UTC booking window to match Europe/London availability, got %v",
			err,
		)
	}

	if request == nil {
		t.Fatal("expected repeat-booking request")
	}

	if request.ID != 50 {
		t.Fatalf(
			"expected request ID 50, got %d",
			request.ID,
		)
	}

	if request.NewBookingID == nil || *request.NewBookingID != 40 {
		t.Fatalf(
			"expected new booking ID 40, got %v",
			request.NewBookingID,
		)
	}
}
