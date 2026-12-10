package bookings

import (
	"context"
	"errors"
	"strings"
	"testing"

	notificationsdomain "github.com/rodrigueghenda/jobira/internal/domain/notifications"
)

type recurringNotificationRepository struct {
	notifications []notificationsdomain.Notification
	createErr     error
}

func (m *recurringNotificationRepository) Create(
	ctx context.Context,
	n *notificationsdomain.Notification,
) error {
	if m.createErr != nil {
		return m.createErr
	}
	m.notifications = append(m.notifications, *n)
	return nil
}

func (m *recurringNotificationRepository) ListByUserID(
	ctx context.Context, userID uint,
) ([]notificationsdomain.Notification, error) {
	return nil, nil
}

func (m *recurringNotificationRepository) ListUnreadByUserID(
	ctx context.Context, userID uint,
) ([]notificationsdomain.Notification, error) {
	return nil, nil
}

func (m *recurringNotificationRepository) MarkAsRead(
	ctx context.Context, id uint, userID uint,
) error {
	return nil
}

func (m *recurringNotificationRepository) CountUnreadByUserID(
	ctx context.Context, userID uint,
) (int, error) {
	return 0, nil
}

func (m *recurringNotificationRepository) MarkAllAsRead(
	ctx context.Context, userID uint,
) error {
	return nil
}

func (m *recurringNotificationRepository) CreateOnce(
	ctx context.Context,
	n *notificationsdomain.Notification,
	dedupeKey string,
) (bool, error) {
	if err := m.Create(ctx, n); err != nil {
		return false, err
	}
	return true, nil
}

var _ notificationsdomain.Repository = (*recurringNotificationRepository)(nil)

func TestCancelRecurringNotifications(t *testing.T) {
	tests := []struct {
		name       string
		userID     uint
		role       string
		count      int
		repoErr    error
		recipients []uint
	}{
		{
			name:       "client cancellation",
			userID:     10,
			role:       "client",
			count:      3,
			recipients: []uint{20},
		},
		{
			name:       "cleaner cancellation",
			userID:     20,
			role:       "cleaner",
			count:      3,
			recipients: []uint{10},
		},
		{
			name:       "admin cancellation",
			userID:     99,
			role:       "admin",
			count:      3,
			recipients: []uint{10, 20},
		},
		{
			name:   "no appointments affected",
			userID: 10,
			role:   "client",
			count:  0,
		},
		{
			name:    "cancellation rejected",
			userID:  10,
			role:    "client",
			repoErr: ErrForbidden,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			notificationRepo := &recurringNotificationRepository{}

			cancellationRepo := &mockRecurringCancellationRepository{
				cancelFn: func(
					ctx context.Context,
					params CancelRecurringSeriesParams,
				) (*CancelRecurringSeriesResult, error) {
					if tc.repoErr != nil {
						return nil, tc.repoErr
					}

					return &CancelRecurringSeriesResult{
						SeriesID:          12,
						ClientID:          10,
						CleanerID:         20,
						CancelledBookings: tc.count,
						Status:            "cancelled",
					}, nil
				},
			}

			service := &Service{
				notificationsService: notificationsdomain.NewService(
					notificationRepo,
				),
			}

			service.SetRecurringBookingCancellationRepository(
				cancellationRepo,
			)

			_, err := service.CancelRecurring(
				context.Background(),
				12,
				tc.userID,
				tc.role,
				"schedule changed",
			)

			if tc.repoErr != nil {
				if !errors.Is(err, tc.repoErr) {
					t.Fatalf("expected %v, got %v", tc.repoErr, err)
				}
			} else if err != nil {
				t.Fatal(err)
			}

			got := notificationRepo.notifications

			if len(got) != len(tc.recipients) {
				t.Fatalf(
					"expected %d notifications, got %d",
					len(tc.recipients),
					len(got),
				)
			}

			for i, recipient := range tc.recipients {
				if got[i].UserID != recipient {
					t.Fatalf(
						"notification %d: expected user %d, got %d",
						i,
						recipient,
						got[i].UserID,
					)
				}

				if got[i].Type != "booking" {
					t.Fatalf("unexpected notification type: %q", got[i].Type)
				}

				if !strings.Contains(got[i].Message, "3 upcoming booking(s)") {
					t.Fatalf("missing booking count: %q", got[i].Message)
				}

				if !strings.Contains(got[i].Message, "schedule changed") {
					t.Fatalf("missing cancellation reason: %q", got[i].Message)
				}
			}
		})
	}
}

func TestCancelRecurringNotificationFailureDoesNotReverseCancellation(
	t *testing.T,
) {
	notificationRepo := &recurringNotificationRepository{
		createErr: errors.New("notification database unavailable"),
	}

	cancellationRepo := &mockRecurringCancellationRepository{
		cancelFn: func(
			ctx context.Context,
			params CancelRecurringSeriesParams,
		) (*CancelRecurringSeriesResult, error) {
			return &CancelRecurringSeriesResult{
				SeriesID:          12,
				ClientID:          10,
				CleanerID:         20,
				CancelledBookings: 2,
				Status:            "cancelled",
			}, nil
		},
	}

	service := &Service{
		notificationsService: notificationsdomain.NewService(
			notificationRepo,
		),
	}

	service.SetRecurringBookingCancellationRepository(cancellationRepo)

	result, err := service.CancelRecurring(
		context.Background(),
		12,
		10,
		"client",
		"schedule changed",
	)

	if err != nil {
		t.Fatalf("notification failure reversed cancellation: %v", err)
	}

	if result == nil || result.CancelledBookings != 2 {
		t.Fatalf("unexpected cancellation result: %+v", result)
	}

	if len(notificationRepo.notifications) != 0 {
		t.Fatal("failed notification must not be recorded as delivered")
	}
}
