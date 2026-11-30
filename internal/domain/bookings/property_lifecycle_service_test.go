package bookings

import (
	"context"
	"github.com/rodrigueghenda/jobira/internal/domain/propertyprofiles"
	"testing"
	"time"
)

func TestService_Confirm_Success_PropertyLifecycle(t *testing.T) {
	propertyID := uint(40)
	hiringCompanyID := uint(60)

	tests := []struct {
		name       string
		propertyID *uint
		companyID  *uint
	}{
		{
			name:       "personal_property",
			propertyID: &propertyID,
		},
		{
			name:       "company_property",
			propertyID: &propertyID,
			companyID:  &hiringCompanyID,
		},
		{
			name: "legacy_booking",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			repo := &mockRepository{
				getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
					return &Booking{
						PropertyID:      tt.propertyID,
						HiringCompanyID: tt.companyID,
						ID:              1,
						ClientID:        5,
						CleanerID:       8,
						Status:          "pending",
					}, nil
				},
				updateStatusFn: func(ctx context.Context, bookingID uint, status string) error {
					if bookingID != 1 {
						t.Fatalf("expected bookingID 1 got %d", bookingID)
					}

					if status != "confirmed" {
						t.Fatalf("expected confirmed got %s", status)
					}

					return nil
				},
			}

			service := NewService(repo, nil, nil, nil, nil, nil, nil)
			lifecyclePropertyAuthorizer := &bookingPropertyAuthorizerMock{
				err: propertyprofiles.ErrForbidden,
			}

			service.SetBookingPropertyAuthorizer(
				lifecyclePropertyAuthorizer,
			)

			booking, err := service.Confirm(context.Background(), 1, 8, "cleaner")
			if err != nil {
				t.Fatal(err)
			}

			if booking.Status != "pending" && booking.ID != 1 {
				t.Fatal("unexpected booking returned")
			}

			if booking == nil {
				t.Fatal("expected lifecycle booking")
			}

			if !equalBookingAttributionID(
				booking.PropertyID,
				tt.propertyID,
			) {
				t.Fatal("booking property association changed")
			}

			if !equalBookingAttributionID(
				booking.HiringCompanyID,
				tt.companyID,
			) {
				t.Fatal("booking hiring company association changed")
			}

			if lifecyclePropertyAuthorizer.calls != 0 {
				t.Fatalf(
					"lifecycle operation unexpectedly reauthorised property: %d calls",
					lifecyclePropertyAuthorizer.calls,
				)
			}

			if tt.propertyID != nil && *tt.propertyID != 40 {
				t.Fatal("original property ID was mutated")
			}

			if tt.companyID != nil && *tt.companyID != 60 {
				t.Fatal("original hiring company ID was mutated")
			}
		})
	}
}

func TestService_Start_Success_PropertyLifecycle(t *testing.T) {
	propertyID := uint(40)
	hiringCompanyID := uint(60)

	tests := []struct {
		name       string
		propertyID *uint
		companyID  *uint
	}{
		{
			name:       "personal_property",
			propertyID: &propertyID,
		},
		{
			name:       "company_property",
			propertyID: &propertyID,
			companyID:  &hiringCompanyID,
		},
		{
			name: "legacy_booking",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			getCalls := 0

			repo := &mockRepository{
				getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
					getCalls++

					if getCalls == 1 {
						return &Booking{
							PropertyID:      tt.propertyID,
							HiringCompanyID: tt.companyID,
							ID:              1,
							ClientID:        5,
							CleanerID:       8,
							Status:          "confirmed",
						}, nil
					}

					return &Booking{
						PropertyID:      tt.propertyID,
						HiringCompanyID: tt.companyID,
						ID:              1,
						ClientID:        5,
						CleanerID:       8,
						Status:          "in_progress",
					}, nil
				},
				updateStatusFn: func(ctx context.Context, bookingID uint, status string) error {
					if bookingID != 1 {
						t.Fatalf("expected booking ID 1, got %d", bookingID)
					}

					if status != "in_progress" {
						t.Fatalf("expected in_progress, got %q", status)
					}

					return nil
				},
			}

			service := NewService(repo, nil, nil, nil, nil, nil, nil)
			lifecyclePropertyAuthorizer := &bookingPropertyAuthorizerMock{
				err: propertyprofiles.ErrForbidden,
			}

			service.SetBookingPropertyAuthorizer(
				lifecyclePropertyAuthorizer,
			)

			booking, err := service.Start(context.Background(), 1, 8, "cleaner")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if booking == nil {
				t.Fatal("expected booking")
			}

			if booking.Status != "in_progress" {
				t.Fatalf("expected in_progress, got %q", booking.Status)
			}

			if getCalls != 2 {
				t.Fatalf("expected GetByID to be called twice, got %d", getCalls)
			}

			if booking == nil {
				t.Fatal("expected lifecycle booking")
			}

			if !equalBookingAttributionID(
				booking.PropertyID,
				tt.propertyID,
			) {
				t.Fatal("booking property association changed")
			}

			if !equalBookingAttributionID(
				booking.HiringCompanyID,
				tt.companyID,
			) {
				t.Fatal("booking hiring company association changed")
			}

			if lifecyclePropertyAuthorizer.calls != 0 {
				t.Fatalf(
					"lifecycle operation unexpectedly reauthorised property: %d calls",
					lifecyclePropertyAuthorizer.calls,
				)
			}

			if tt.propertyID != nil && *tt.propertyID != 40 {
				t.Fatal("original property ID was mutated")
			}

			if tt.companyID != nil && *tt.companyID != 60 {
				t.Fatal("original hiring company ID was mutated")
			}
		})
	}
}

func TestService_Complete_Success_PropertyLifecycle(t *testing.T) {
	propertyID := uint(40)
	hiringCompanyID := uint(60)

	tests := []struct {
		name       string
		propertyID *uint
		companyID  *uint
	}{
		{
			name:       "personal_property",
			propertyID: &propertyID,
		},
		{
			name:       "company_property",
			propertyID: &propertyID,
			companyID:  &hiringCompanyID,
		},
		{
			name: "legacy_booking",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			getCalls := 0
			completeCalled := false
			jobCompletedCalled := false
			refreshCalls := 0

			repo := &mockRepository{
				getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
					getCalls++

					if getCalls == 1 {
						return &Booking{
							PropertyID:      tt.propertyID,
							HiringCompanyID: tt.companyID,
							ID:              1,
							JobID:           7,
							ClientID:        5,
							CleanerID:       8,
							Status:          "in_progress",
						}, nil
					}

					return &Booking{
						PropertyID:      tt.propertyID,
						HiringCompanyID: tt.companyID,
						ID:              1,
						JobID:           7,
						ClientID:        5,
						CleanerID:       8,
						Status:          "completed",
					}, nil
				},
				completeFn: func(ctx context.Context, bookingID uint, status string) error {
					completeCalled = true

					if bookingID != 1 {
						t.Fatalf("expected booking ID 1, got %d", bookingID)
					}

					if status != "completed" {
						t.Fatalf("expected completed, got %q", status)
					}

					return nil
				},
				markJobCompletedFn: func(ctx context.Context, jobID uint) error {
					jobCompletedCalled = true

					if jobID != 7 {
						t.Fatalf("expected job ID 7, got %d", jobID)
					}

					return nil
				},
			}

			service := NewService(repo, nil, nil, nil, nil, nil, nil)
			lifecyclePropertyAuthorizer := &bookingPropertyAuthorizerMock{
				err: propertyprofiles.ErrForbidden,
			}

			service.SetBookingPropertyAuthorizer(
				lifecyclePropertyAuthorizer,
			)

			service.SetReputationRefresher(func(ctx context.Context, cleanerID uint) error {
				refreshCalls++

				if !completeCalled || !jobCompletedCalled {
					t.Fatal("reputation refreshed before booking and job completion")
				}

				if cleanerID != 8 {
					t.Fatalf("expected cleaner ID 8, got %d", cleanerID)
				}

				if refreshCalls != 1 {
					t.Fatalf("expected 1 reputation refresh, got %d", refreshCalls)
				}

				return nil
			})

			booking, err := service.Complete(context.Background(), 1, 8, "cleaner")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if booking == nil {
				t.Fatal("expected booking")
			}

			if booking.Status != "completed" {
				t.Fatalf("expected completed, got %q", booking.Status)
			}

			if !completeCalled {
				t.Fatal("expected Complete to be called")
			}

			if !jobCompletedCalled {
				t.Fatal("expected MarkJobCompleted to be called")
			}

			if booking == nil {
				t.Fatal("expected lifecycle booking")
			}

			if !equalBookingAttributionID(
				booking.PropertyID,
				tt.propertyID,
			) {
				t.Fatal("booking property association changed")
			}

			if !equalBookingAttributionID(
				booking.HiringCompanyID,
				tt.companyID,
			) {
				t.Fatal("booking hiring company association changed")
			}

			if lifecyclePropertyAuthorizer.calls != 0 {
				t.Fatalf(
					"lifecycle operation unexpectedly reauthorised property: %d calls",
					lifecyclePropertyAuthorizer.calls,
				)
			}

			if tt.propertyID != nil && *tt.propertyID != 40 {
				t.Fatal("original property ID was mutated")
			}

			if tt.companyID != nil && *tt.companyID != 60 {
				t.Fatal("original hiring company ID was mutated")
			}
		})
	}
}

func TestService_Cancel_Success_PropertyLifecycle(t *testing.T) {
	propertyID := uint(40)
	hiringCompanyID := uint(60)

	tests := []struct {
		name       string
		propertyID *uint
		companyID  *uint
	}{
		{
			name:       "personal_property",
			propertyID: &propertyID,
		},
		{
			name:       "company_property",
			propertyID: &propertyID,
			companyID:  &hiringCompanyID,
		},
		{
			name: "legacy_booking",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			getCalls := 0
			cancelCalled := false
			refreshCalls := 0
			cancelSaved := false

			repo := &mockRepository{
				getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
					getCalls++

					if getCalls == 1 {
						return &Booking{
							PropertyID:      tt.propertyID,
							HiringCompanyID: tt.companyID,
							ID:              1,
							ClientID:        5,
							CleanerID:       8,
							Status:          "confirmed",
						}, nil
					}

					return &Booking{
						PropertyID:         tt.propertyID,
						HiringCompanyID:    tt.companyID,
						ID:                 1,
						ClientID:           5,
						CleanerID:          8,
						Status:             "cancelled",
						CancellationReason: "Cleaner unavailable",
					}, nil
				},
				cancelFn: func(
					_ context.Context,
					bookingID uint,
					cancelledBy uint,
					reason string,
				) error {
					cancelCalled = true
					cancelSaved = true

					if bookingID != 1 {
						t.Fatalf("expected booking id 1, got %d", bookingID)
					}

					if cancelledBy != 5 {
						t.Fatalf("expected cancelled by 5, got %d", cancelledBy)
					}

					if reason != "Cleaner unavailable" {
						t.Fatalf("unexpected reason %q", reason)
					}

					return nil
				},
			}
			service := NewService(repo, nil, nil, nil, nil, nil, nil)
			lifecyclePropertyAuthorizer := &bookingPropertyAuthorizerMock{
				err: propertyprofiles.ErrForbidden,
			}

			service.SetBookingPropertyAuthorizer(
				lifecyclePropertyAuthorizer,
			)

			service.SetReputationRefresher(func(ctx context.Context, cleanerID uint) error {
				refreshCalls++

				if !cancelSaved {
					t.Fatal("reputation refreshed before cancellation was saved")
				}

				if cleanerID != 8 {
					t.Fatalf("expected cleaner ID 8, got %d", cleanerID)
				}

				if refreshCalls != 1 {
					t.Fatalf("expected 1 reputation refresh, got %d", refreshCalls)
				}

				return nil
			})

			booking, err := service.Cancel(
				context.Background(),
				1,
				5,
				"client",
				CancelBookingRequest{
					Reason: "Cleaner unavailable",
				},
			)

			if err != nil {
				t.Fatal(err)
			}

			if booking == nil {
				t.Fatal("expected booking")
			}

			if booking.Status != "cancelled" {
				t.Fatalf("expected cancelled, got %q", booking.Status)
			}

			if !cancelCalled {
				t.Fatal("expected Cancel() to be called")
			}

			if booking == nil {
				t.Fatal("expected lifecycle booking")
			}

			if !equalBookingAttributionID(
				booking.PropertyID,
				tt.propertyID,
			) {
				t.Fatal("booking property association changed")
			}

			if !equalBookingAttributionID(
				booking.HiringCompanyID,
				tt.companyID,
			) {
				t.Fatal("booking hiring company association changed")
			}

			if lifecyclePropertyAuthorizer.calls != 0 {
				t.Fatalf(
					"lifecycle operation unexpectedly reauthorised property: %d calls",
					lifecyclePropertyAuthorizer.calls,
				)
			}

			if tt.propertyID != nil && *tt.propertyID != 40 {
				t.Fatal("original property ID was mutated")
			}

			if tt.companyID != nil && *tt.companyID != 60 {
				t.Fatal("original hiring company ID was mutated")
			}
		})
	}
}

func TestService_Close_Success_PropertyLifecycle(t *testing.T) {
	propertyID := uint(40)
	hiringCompanyID := uint(60)

	tests := []struct {
		name       string
		propertyID *uint
		companyID  *uint
	}{
		{
			name:       "personal_property",
			propertyID: &propertyID,
		},
		{
			name:       "company_property",
			propertyID: &propertyID,
			companyID:  &hiringCompanyID,
		},
		{
			name: "legacy_booking",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			getCalls := 0
			transactionCalled := false
			refreshCalls := 0

			repo := &mockRepository{
				getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
					getCalls++

					if id != 1 {
						t.Fatalf("expected booking ID 1, got %d", id)
					}

					if getCalls == 1 {
						return &Booking{
							PropertyID:      tt.propertyID,
							HiringCompanyID: tt.companyID,
							ID:              1,
							JobID:           7,
							ClientID:        5,
							CleanerID:       8,
							Status:          "completed",
						}, nil
					}

					rating := 5
					hireAgain := true

					return &Booking{
						PropertyID:                tt.propertyID,
						HiringCompanyID:           tt.companyID,
						ID:                        1,
						JobID:                     7,
						ClientID:                  5,
						CleanerID:                 8,
						Status:                    "closed",
						ClosureStatus:             "closed",
						ClosureComment:            "Excellent cleaner",
						ClientConfirmedCompletion: true,
						ClientWouldHireAgain:      &hireAgain,
						ClientRating:              &rating,
					}, nil
				},
				closeWithTransactionFn: func(ctx context.Context, transaction CloseBookingTransaction) error {
					transactionCalled = true

					if transaction.BookingID != 1 {
						t.Fatalf("expected booking ID 1, got %d", transaction.BookingID)
					}

					if transaction.JobID != 7 {
						t.Fatalf("expected job ID 7, got %d", transaction.JobID)
					}

					if transaction.ClientID != 5 {
						t.Fatalf("expected client ID 5, got %d", transaction.ClientID)
					}

					if transaction.CleanerID != 8 {
						t.Fatalf("expected cleaner ID 8, got %d", transaction.CleanerID)
					}

					if transaction.Rating != 5 {
						t.Fatalf("expected rating 5, got %d", transaction.Rating)
					}

					if !transaction.WouldHireAgain {
						t.Fatal("expected WouldHireAgain to be true")
					}

					if transaction.Comment != "Excellent cleaner" {
						t.Fatalf("expected trimmed comment, got %q", transaction.Comment)
					}

					if !transaction.AddToFavourites {
						t.Fatal("expected AddToFavourites to be true")
					}

					if !transaction.SetAsPreferred {
						t.Fatal("expected SetAsPreferred to be true")
					}

					if transaction.ChangedBy != 5 {
						t.Fatalf("expected ChangedBy 5, got %d", transaction.ChangedBy)
					}

					if transaction.PreviousStatus != "completed" {
						t.Fatalf(
							"expected previous status completed, got %q",
							transaction.PreviousStatus,
						)
					}

					if transaction.NotificationTitle != "Booking closed" {
						t.Fatalf(
							"expected notification title Booking closed, got %q",
							transaction.NotificationTitle,
						)
					}

					expectedMessage := "The client confirmed completion and closed the booking."
					if transaction.NotificationMessage != expectedMessage {
						t.Fatalf(
							"expected notification message %q, got %q",
							expectedMessage,
							transaction.NotificationMessage,
						)
					}

					return nil
				},
			}

			service := NewService(repo, nil, nil, nil, nil, nil, nil)
			lifecyclePropertyAuthorizer := &bookingPropertyAuthorizerMock{
				err: propertyprofiles.ErrForbidden,
			}

			service.SetBookingPropertyAuthorizer(
				lifecyclePropertyAuthorizer,
			)

			service.SetReputationRefresher(
				func(ctx context.Context, cleanerID uint) error {
					refreshCalls++

					if !transactionCalled {
						t.Fatal("reputation refreshed before transaction completed")
					}

					if cleanerID != 8 {
						t.Fatalf("expected cleaner ID 8, got %d", cleanerID)
					}

					if refreshCalls != 1 {
						t.Fatalf("expected reputation refresh once, got %d", refreshCalls)
					}

					return nil

				},
			)

			booking, err := service.Close(
				context.Background(),
				1,
				5,
				"client",
				CloseBookingRequest{
					ClientConfirmedCompletion: true,
					ClientRating:              5,
					ClientWouldHireAgain:      true,
					ClosureComment:            "  Excellent cleaner  ",
					AddFavourites:             true,
					SetAsPreferred:            true,
				},
			)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if booking == nil {
				t.Fatal("expected booking")
			}

			if booking.Status != "closed" {
				t.Fatalf("expected closed status, got %q", booking.Status)
			}

			if booking.ClosureComment != "Excellent cleaner" {
				t.Fatalf(
					"expected closure comment Excellent cleaner, got %q",
					booking.ClosureComment,
				)
			}

			if !transactionCalled {
				t.Fatal("expected CloseWithTransaction to be called")
			}

			if getCalls != 2 {
				t.Fatalf("expected GetByID to be called twice, got %d", getCalls)
			}

			if booking == nil {
				t.Fatal("expected lifecycle booking")
			}

			if !equalBookingAttributionID(
				booking.PropertyID,
				tt.propertyID,
			) {
				t.Fatal("booking property association changed")
			}

			if !equalBookingAttributionID(
				booking.HiringCompanyID,
				tt.companyID,
			) {
				t.Fatal("booking hiring company association changed")
			}

			if lifecyclePropertyAuthorizer.calls != 0 {
				t.Fatalf(
					"lifecycle operation unexpectedly reauthorised property: %d calls",
					lifecyclePropertyAuthorizer.calls,
				)
			}

			if tt.propertyID != nil && *tt.propertyID != 40 {
				t.Fatal("original property ID was mutated")
			}

			if tt.companyID != nil && *tt.companyID != 60 {
				t.Fatal("original hiring company ID was mutated")
			}
		})
	}
}

func TestService_ReportNoShow_Success_PropertyLifecycle(t *testing.T) {
	propertyID := uint(40)
	hiringCompanyID := uint(60)

	tests := []struct {
		name       string
		propertyID *uint
		companyID  *uint
	}{
		{
			name:       "personal_property",
			propertyID: &propertyID,
		},
		{
			name:       "company_property",
			propertyID: &propertyID,
			companyID:  &hiringCompanyID,
		},
		{
			name: "legacy_booking",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			scheduledAt := time.Now().Add(-30 * time.Minute)
			getCalls := 0
			reportCalled := false

			repo := &mockRepository{
				getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
					getCalls++

					if id != 10 {
						t.Fatalf("expected booking ID 10, got %d", id)
					}

					if getCalls == 1 {
						return &Booking{
							PropertyID:      tt.propertyID,
							HiringCompanyID: tt.companyID,
							ID:              10,
							ClientID:        5,
							CleanerID:       8,
							Status:          "confirmed",
							ScheduledAt:     &scheduledAt,
							NoShowStatus:    "none",
						}, nil
					}

					return &Booking{
						PropertyID:      tt.propertyID,
						HiringCompanyID: tt.companyID,
						ID:              10,
						ClientID:        5,
						CleanerID:       8,
						Status:          "confirmed",
						ScheduledAt:     &scheduledAt,
						NoShowStatus:    "reported",
						NoShowReason:    "Cleaner has not arrived",
					}, nil
				},
				reportNoShowFn: func(
					ctx context.Context,
					bookingID uint,
					reportedBy uint,
					reason string,
				) error {
					reportCalled = true

					if bookingID != 10 {
						t.Fatalf("expected booking ID 10, got %d", bookingID)
					}

					if reportedBy != 5 {
						t.Fatalf("expected reporter ID 5, got %d", reportedBy)
					}

					if reason != "Cleaner has not arrived" {
						t.Fatalf("unexpected reason %q", reason)
					}

					return nil
				},
			}

			service := NewService(
				repo,
				nil,
				nil,
				nil,
				nil,
				nil,
				nil,
			)
			lifecyclePropertyAuthorizer := &bookingPropertyAuthorizerMock{
				err: propertyprofiles.ErrForbidden,
			}

			service.SetBookingPropertyAuthorizer(
				lifecyclePropertyAuthorizer,
			)

			booking, err := service.ReportNoShow(
				context.Background(),
				10,
				5,
				"client",
				ReportNoShowRequest{
					Reason: "  Cleaner has not arrived  ",
				},
			)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if booking == nil {
				t.Fatal("expected booking")
			}

			if booking.NoShowStatus != "reported" {
				t.Fatalf(
					"expected reported status, got %q",
					booking.NoShowStatus,
				)
			}

			if !reportCalled {
				t.Fatal("expected ReportNoShow repository method to be called")
			}

			if getCalls != 2 {
				t.Fatalf("expected GetByID twice, got %d", getCalls)
			}

			if booking == nil {
				t.Fatal("expected lifecycle booking")
			}

			if !equalBookingAttributionID(
				booking.PropertyID,
				tt.propertyID,
			) {
				t.Fatal("booking property association changed")
			}

			if !equalBookingAttributionID(
				booking.HiringCompanyID,
				tt.companyID,
			) {
				t.Fatal("booking hiring company association changed")
			}

			if lifecyclePropertyAuthorizer.calls != 0 {
				t.Fatalf(
					"lifecycle operation unexpectedly reauthorised property: %d calls",
					lifecyclePropertyAuthorizer.calls,
				)
			}

			if tt.propertyID != nil && *tt.propertyID != 40 {
				t.Fatal("original property ID was mutated")
			}

			if tt.companyID != nil && *tt.companyID != 60 {
				t.Fatal("original hiring company ID was mutated")
			}
		})
	}
}

func TestService_RespondToNoShow_Success_PropertyLifecycle(t *testing.T) {
	propertyID := uint(40)
	hiringCompanyID := uint(60)

	tests := []struct {
		name       string
		propertyID *uint
		companyID  *uint
	}{
		{
			name:       "personal_property",
			propertyID: &propertyID,
		},
		{
			name:       "company_property",
			propertyID: &propertyID,
			companyID:  &hiringCompanyID,
		},
		{
			name: "legacy_booking",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			getCalls := 0
			responseCalled := false

			repo := &mockRepository{
				getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
					getCalls++

					if getCalls == 1 {
						return &Booking{
							PropertyID:      tt.propertyID,
							HiringCompanyID: tt.companyID,
							ID:              10,
							ClientID:        5,
							CleanerID:       8,
							Status:          "confirmed",
							NoShowStatus:    "reported",
						}, nil
					}

					return &Booking{
						PropertyID:      tt.propertyID,
						HiringCompanyID: tt.companyID,
						ID:              10,
						ClientID:        5,
						CleanerID:       8,
						Status:          "confirmed",
						NoShowStatus:    "disputed",
						NoShowResponse:  "I was at the property",
					}, nil
				},
				respondToNoShowFn: func(
					ctx context.Context,
					bookingID uint,
					response string,
				) error {
					responseCalled = true

					if bookingID != 10 {
						t.Fatalf("expected booking ID 10, got %d", bookingID)
					}

					if response != "I was at the property" {
						t.Fatalf("unexpected response %q", response)
					}

					return nil
				},
			}

			service := NewService(
				repo,
				nil,
				nil,
				nil,
				nil,
				nil,
				nil,
			)
			lifecyclePropertyAuthorizer := &bookingPropertyAuthorizerMock{
				err: propertyprofiles.ErrForbidden,
			}

			service.SetBookingPropertyAuthorizer(
				lifecyclePropertyAuthorizer,
			)

			booking, err := service.RespondToNoShow(
				context.Background(),
				10,
				8,
				"cleaner",
				RespondToNoShowRequest{
					Response: "  I was at the property  ",
				},
			)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if booking == nil {
				t.Fatal("expected booking")
			}

			if booking.NoShowStatus != "disputed" {
				t.Fatalf(
					"expected disputed status, got %q",
					booking.NoShowStatus,
				)
			}

			if !responseCalled {
				t.Fatal("expected RespondToNoShow repository call")
			}

			if getCalls != 2 {
				t.Fatalf("expected GetByID twice, got %d", getCalls)
			}

			if booking == nil {
				t.Fatal("expected lifecycle booking")
			}

			if !equalBookingAttributionID(
				booking.PropertyID,
				tt.propertyID,
			) {
				t.Fatal("booking property association changed")
			}

			if !equalBookingAttributionID(
				booking.HiringCompanyID,
				tt.companyID,
			) {
				t.Fatal("booking hiring company association changed")
			}

			if lifecyclePropertyAuthorizer.calls != 0 {
				t.Fatalf(
					"lifecycle operation unexpectedly reauthorised property: %d calls",
					lifecyclePropertyAuthorizer.calls,
				)
			}

			if tt.propertyID != nil && *tt.propertyID != 40 {
				t.Fatal("original property ID was mutated")
			}

			if tt.companyID != nil && *tt.companyID != 60 {
				t.Fatal("original hiring company ID was mutated")
			}
		})
	}
}

func TestService_ReviewNoShow_ConfirmedSuccess_PropertyLifecycle(t *testing.T) {
	propertyID := uint(40)
	hiringCompanyID := uint(60)

	tests := []struct {
		name       string
		propertyID *uint
		companyID  *uint
	}{
		{
			name:       "personal_property",
			propertyID: &propertyID,
		},
		{
			name:       "company_property",
			propertyID: &propertyID,
			companyID:  &hiringCompanyID,
		},
		{
			name: "legacy_booking",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			getCalls := 0
			reviewCalled := false
			countCalls := 0

			repo := &mockRepository{
				getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
					getCalls++

					if getCalls == 1 {
						return &Booking{
							PropertyID:      tt.propertyID,
							HiringCompanyID: tt.companyID,
							ID:              10,
							ClientID:        5,
							CleanerID:       8,
							Status:          "confirmed",
							NoShowStatus:    "disputed",
						}, nil
					}

					return &Booking{
						PropertyID:         tt.propertyID,
						HiringCompanyID:    tt.companyID,
						ID:                 10,
						ClientID:           5,
						CleanerID:          8,
						Status:             "cancelled",
						NoShowStatus:       "confirmed",
						CancellationReason: "Confirmed cleaner no-show",
					}, nil
				},
				reviewNoShowFn: func(
					ctx context.Context,
					bookingID uint,
					reviewedBy uint,
					decision string,
					note string,
				) error {
					reviewCalled = true

					if bookingID != 10 {
						t.Fatalf("expected booking ID 10, got %d", bookingID)
					}

					if reviewedBy != 99 {
						t.Fatalf("expected reviewer ID 99, got %d", reviewedBy)
					}

					if decision != "confirmed" {
						t.Fatalf(
							"expected confirmed decision, got %q",
							decision,
						)
					}

					if note != "Evidence supports client report" {
						t.Fatalf("unexpected note %q", note)
					}

					return nil
				},
				countConfirmedNoShowsFn: func(
					ctx context.Context,
					cleanerID uint,
					since time.Time,
				) (int, error) {
					countCalls++

					if cleanerID != 8 {
						t.Fatalf("expected cleaner ID 8, got %d", cleanerID)
					}

					return 1, nil
				},
			}

			service := NewService(
				repo,
				nil,
				nil,
				nil,
				nil,
				nil,
				nil,
			)
			lifecyclePropertyAuthorizer := &bookingPropertyAuthorizerMock{
				err: propertyprofiles.ErrForbidden,
			}

			service.SetBookingPropertyAuthorizer(
				lifecyclePropertyAuthorizer,
			)

			refreshCalls := 0

			service.SetReputationRefresher(func(ctx context.Context, cleanerID uint) error {
				refreshCalls++

				if !reviewCalled {
					t.Fatal("reputation refreshed before confirmation was saved")
				}

				if cleanerID != 8 {
					t.Fatalf("expected cleaner ID 8, got %d", cleanerID)
				}

				return nil
			})
			booking, err := service.ReviewNoShow(
				context.Background(),
				10,
				99,
				"admin",
				ReviewNoShowRequest{
					Decision: "  CONFIRMED  ",
					Note:     "  Evidence supports client report  ",
				},
			)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if booking == nil {
				t.Fatal("expected booking")
			}

			if booking.NoShowStatus != "confirmed" {
				t.Fatalf(
					"expected confirmed no-show, got %q",
					booking.NoShowStatus,
				)
			}

			if booking.Status != "cancelled" {
				t.Fatalf(
					"expected booking cancelled, got %q",
					booking.Status,
				)
			}

			if !reviewCalled {
				t.Fatal("expected ReviewNoShow repository call")
			}

			if refreshCalls != 1 {
				t.Fatalf("expected 1 reputation refresh, got %d", refreshCalls)
			}
			if countCalls != 2 {
				t.Fatalf(
					"expected confirmed no-show count twice, got %d",
					countCalls,
				)
			}

			if getCalls != 2 {
				t.Fatalf("expected GetByID twice, got %d", getCalls)
			}

			if booking == nil {
				t.Fatal("expected lifecycle booking")
			}

			if !equalBookingAttributionID(
				booking.PropertyID,
				tt.propertyID,
			) {
				t.Fatal("booking property association changed")
			}

			if !equalBookingAttributionID(
				booking.HiringCompanyID,
				tt.companyID,
			) {
				t.Fatal("booking hiring company association changed")
			}

			if lifecyclePropertyAuthorizer.calls != 0 {
				t.Fatalf(
					"lifecycle operation unexpectedly reauthorised property: %d calls",
					lifecyclePropertyAuthorizer.calls,
				)
			}

			if tt.propertyID != nil && *tt.propertyID != 40 {
				t.Fatal("original property ID was mutated")
			}

			if tt.companyID != nil && *tt.companyID != 60 {
				t.Fatal("original hiring company ID was mutated")
			}
		})
	}
}

func TestService_ReviewNoShow_RejectedSuccess_PropertyLifecycle(t *testing.T) {
	propertyID := uint(40)
	hiringCompanyID := uint(60)

	tests := []struct {
		name       string
		propertyID *uint
		companyID  *uint
	}{
		{
			name:       "personal_property",
			propertyID: &propertyID,
		},
		{
			name:       "company_property",
			propertyID: &propertyID,
			companyID:  &hiringCompanyID,
		},
		{
			name: "legacy_booking",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			getCalls := 0
			reviewCalled := false
			countCalls := 0

			repo := &mockRepository{
				getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
					getCalls++

					if getCalls == 1 {
						return &Booking{
							PropertyID:      tt.propertyID,
							HiringCompanyID: tt.companyID,
							ID:              10,
							ClientID:        5,
							CleanerID:       8,
							Status:          "confirmed",
							NoShowStatus:    "disputed",
						}, nil
					}

					return &Booking{
						PropertyID:      tt.propertyID,
						HiringCompanyID: tt.companyID,
						ID:              10,
						ClientID:        5,
						CleanerID:       8,
						Status:          "confirmed",
						NoShowStatus:    "rejected",
					}, nil
				},
				reviewNoShowFn: func(
					ctx context.Context,
					bookingID uint,
					reviewedBy uint,
					decision string,
					note string,
				) error {
					reviewCalled = true

					if decision != "rejected" {
						t.Fatalf(
							"expected rejected decision, got %q",
							decision,
						)
					}

					return nil
				},
				countConfirmedNoShowsFn: func(
					context.Context,
					uint,
					time.Time,
				) (int, error) {
					countCalls++
					return 0, nil
				},
			}

			service := NewService(
				repo,
				nil,
				nil,
				nil,
				nil,
				nil,
				nil,
			)
			lifecyclePropertyAuthorizer := &bookingPropertyAuthorizerMock{
				err: propertyprofiles.ErrForbidden,
			}

			service.SetBookingPropertyAuthorizer(
				lifecyclePropertyAuthorizer,
			)

			refreshCalls := 0

			service.SetReputationRefresher(func(ctx context.Context, cleanerID uint) error {
				refreshCalls++
				return nil
			})
			booking, err := service.ReviewNoShow(
				context.Background(),
				10,
				99,
				"admin",
				ReviewNoShowRequest{
					Decision: "rejected",
					Note:     "Cleaner supplied evidence",
				},
			)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if booking == nil {
				t.Fatal("expected booking")
			}

			if booking.NoShowStatus != "rejected" {
				t.Fatalf(
					"expected rejected status, got %q",
					booking.NoShowStatus,
				)
			}

			if !reviewCalled {
				t.Fatal("expected ReviewNoShow repository call")
			}

			if refreshCalls != 0 {
				t.Fatalf("rejected no-show must not refresh reputation, got %d calls", refreshCalls)
			}
			if countCalls != 0 {
				t.Fatalf(
					"expected no reliability count for rejected report, got %d",
					countCalls,
				)
			}

			if getCalls != 2 {
				t.Fatalf("expected GetByID twice, got %d", getCalls)
			}

			if booking == nil {
				t.Fatal("expected lifecycle booking")
			}

			if !equalBookingAttributionID(
				booking.PropertyID,
				tt.propertyID,
			) {
				t.Fatal("booking property association changed")
			}

			if !equalBookingAttributionID(
				booking.HiringCompanyID,
				tt.companyID,
			) {
				t.Fatal("booking hiring company association changed")
			}

			if lifecyclePropertyAuthorizer.calls != 0 {
				t.Fatalf(
					"lifecycle operation unexpectedly reauthorised property: %d calls",
					lifecyclePropertyAuthorizer.calls,
				)
			}

			if tt.propertyID != nil && *tt.propertyID != 40 {
				t.Fatal("original property ID was mutated")
			}

			if tt.companyID != nil && *tt.companyID != 60 {
				t.Fatal("original hiring company ID was mutated")
			}
		})
	}
}

func TestConfirmWithProviderService_SoloCleaner_PropertyLifecycle(t *testing.T) {
	propertyID := uint(40)
	hiringCompanyID := uint(60)

	tests := []struct {
		name       string
		propertyID *uint
		companyID  *uint
	}{
		{
			name:       "personal_property",
			propertyID: &propertyID,
		},
		{
			name:       "company_property",
			propertyID: &propertyID,
			companyID:  &hiringCompanyID,
		},
		{
			name: "legacy_booking",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			ctx := context.Background()
			var confirmed bool

			repo := &mockRepository{
				getByIDFn: func(_ context.Context, id uint) (*Booking, error) {
					status := "pending"
					if confirmed {
						status = "confirmed"
					}
					return &Booking{
						PropertyID:      tt.propertyID,
						HiringCompanyID: tt.companyID,
						ID:              id,
						ClientID:        20,
						CleanerID:       30,
						Status:          status,
					}, nil
				},
				confirmWithProviderFn: func(
					_ context.Context,
					id uint,
					companyID *uint,
				) error {
					if id != 10 || companyID != nil {
						t.Fatal("expected solo confirmation without provider company")
					}
					confirmed = true
					return nil
				},
			}

			service := NewService(repo, nil, nil, nil, nil, nil, nil)
			lifecyclePropertyAuthorizer := &bookingPropertyAuthorizerMock{
				err: propertyprofiles.ErrForbidden,
			}

			service.SetBookingPropertyAuthorizer(
				lifecyclePropertyAuthorizer,
			)

			booking, err := service.ConfirmWithProvider(
				ctx, 10, 30, "cleaner", ConfirmBookingRequest{},
			)
			if err != nil {
				t.Fatalf("expected success, got %v", err)
			}
			if booking == nil || booking.Status != "confirmed" {
				t.Fatalf("expected confirmed booking, got %+v", booking)
			}

			if booking == nil {
				t.Fatal("expected lifecycle booking")
			}

			if !equalBookingAttributionID(
				booking.PropertyID,
				tt.propertyID,
			) {
				t.Fatal("booking property association changed")
			}

			if !equalBookingAttributionID(
				booking.HiringCompanyID,
				tt.companyID,
			) {
				t.Fatal("booking hiring company association changed")
			}

			if lifecyclePropertyAuthorizer.calls != 0 {
				t.Fatalf(
					"lifecycle operation unexpectedly reauthorised property: %d calls",
					lifecyclePropertyAuthorizer.calls,
				)
			}

			if tt.propertyID != nil && *tt.propertyID != 40 {
				t.Fatal("original property ID was mutated")
			}

			if tt.companyID != nil && *tt.companyID != 60 {
				t.Fatal("original hiring company ID was mutated")
			}
		})
	}
}

func TestConfirmWithProviderService_ValidCompany_PropertyLifecycle(t *testing.T) {
	propertyID := uint(40)
	hiringCompanyID := uint(60)

	tests := []struct {
		name       string
		propertyID *uint
		companyID  *uint
	}{
		{
			name:       "personal_property",
			propertyID: &propertyID,
		},
		{
			name:       "company_property",
			propertyID: &propertyID,
			companyID:  &hiringCompanyID,
		},
		{
			name: "legacy_booking",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			ctx := context.Background()
			companyID := uint(25)
			var confirmed bool
			var validated bool

			repo := &mockRepository{
				getByIDFn: func(_ context.Context, id uint) (*Booking, error) {
					status := "pending"
					if confirmed {
						status = "confirmed"
					}
					return &Booking{
						PropertyID:      tt.propertyID,
						HiringCompanyID: tt.companyID,
						ID:              id,
						ClientID:        20,
						CleanerID:       30,
						Status:          status,
					}, nil
				},
				confirmWithProviderFn: func(
					_ context.Context,
					_ uint,
					providerID *uint,
				) error {
					if !validated {
						t.Fatal("provider company was not validated")
					}
					if providerID == nil || *providerID != companyID {
						t.Fatal("incorrect provider company")
					}
					confirmed = true
					return nil
				},
			}

			service := NewService(repo, nil, nil, nil, nil, nil, nil)
			lifecyclePropertyAuthorizer := &bookingPropertyAuthorizerMock{
				err: propertyprofiles.ErrForbidden,
			}

			service.SetBookingPropertyAuthorizer(
				lifecyclePropertyAuthorizer,
			)

			service.SetCompanyAttribution(&mockBookingCompanyAttribution{
				validateProviderCompanyFn: func(
					_ context.Context,
					id uint,
					cleanerID uint,
				) error {
					if id != companyID || cleanerID != 30 {
						t.Fatal("incorrect company validation arguments")
					}
					validated = true
					return nil
				},
			})

			booking, err := service.ConfirmWithProvider(
				ctx, 10, 30, "cleaner",
				ConfirmBookingRequest{ProviderCompanyID: &companyID},
			)
			if err != nil {
				t.Fatalf("expected success, got %v", err)
			}
			if !validated || !confirmed {
				t.Fatal("expected validation and confirmation")
			}
			if booking == nil || booking.Status != "confirmed" {
				t.Fatal("expected confirmed booking")
			}

			if booking == nil {
				t.Fatal("expected lifecycle booking")
			}

			if !equalBookingAttributionID(
				booking.PropertyID,
				tt.propertyID,
			) {
				t.Fatal("booking property association changed")
			}

			if !equalBookingAttributionID(
				booking.HiringCompanyID,
				tt.companyID,
			) {
				t.Fatal("booking hiring company association changed")
			}

			if lifecyclePropertyAuthorizer.calls != 0 {
				t.Fatalf(
					"lifecycle operation unexpectedly reauthorised property: %d calls",
					lifecyclePropertyAuthorizer.calls,
				)
			}

			if tt.propertyID != nil && *tt.propertyID != 40 {
				t.Fatal("original property ID was mutated")
			}

			if tt.companyID != nil && *tt.companyID != 60 {
				t.Fatal("original hiring company ID was mutated")
			}
		})
	}
}
