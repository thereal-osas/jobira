package bookings

import (
	"context"
	"database/sql"
	"errors"
	"github.com/rodrigueghenda/jobira/internal/adminaudit"
	"strings"
	"time"

	"github.com/lib/pq"
	"github.com/rodrigueghenda/jobira/internal/bookingsecurity"
)

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}
func (r *SQLRepository) Create(
	ctx context.Context,
	booking *Booking,
) error {
	if booking == nil ||
		booking.JobID == 0 ||
		booking.ClientID == 0 ||
		booking.CleanerID == 0 {
		return ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
        SELECT pg_advisory_xact_lock(
            hashtextextended('jobira:dealflow:job:' || $1::text, 0)
        )
    `, booking.JobID); err != nil {
		return err
	}

	if err := bookingsecurity.LockBookingUsers(
		ctx,
		tx,
		booking.ClientID,
		booking.CleanerID,
	); err != nil {
		if errors.Is(err, bookingsecurity.ErrForbidden) {
			return ErrForbidden
		}
		return err
	}

	if err := bookingsecurity.LockPermissions(
		ctx,
		tx,
		booking.ClientID,
		booking.HiringCompanyID,
		booking.PropertyID,
	); err != nil {
		if errors.Is(err, bookingsecurity.ErrForbidden) {
			return ErrForbidden
		}
		return err
	}

	if err := bookingsecurity.LockJobAttribution(
		ctx,
		tx,
		booking.JobID,
		booking.ClientID,
		booking.HiringCompanyID,
		booking.PropertyID,
	); err != nil {
		if errors.Is(err, bookingsecurity.ErrForbidden) {
			return ErrForbidden
		}
		return err
	}

	query := `
		INSERT INTO bookings (
			job_id,
			property_id,
			application_id,
			client_id,
			cleaner_id,
			hiring_company_id,
			provider_company_id,
			status,
			scheduled_at,
			scheduled_end_at,
			created_at,
			updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11)
		RETURNING id, created_at, updated_at
	`

	now := time.Now()

	var persistedID uint
	var persistedCreatedAt time.Time
	var persistedUpdatedAt time.Time

	err = tx.QueryRowContext(
		ctx,
		query,
		booking.JobID,
		booking.PropertyID,
		booking.ApplicationID,
		booking.ClientID,
		booking.CleanerID,
		booking.HiringCompanyID,
		booking.ProviderCompanyID,
		booking.Status,
		booking.ScheduledAt,
		booking.ScheduledEndAt,
		now,
	).Scan(
		&persistedID,
		&persistedCreatedAt,
		&persistedUpdatedAt,
	)

	if err != nil {
		if strings.Contains(
			strings.ToLower(err.Error()),
			"duplicate key",
		) {
			return ErrBookingExists
		}

		return err
	}

	if err := attachDealFlowAgreement(ctx, tx, booking, persistedID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}

	booking.ID = persistedID
	booking.CreatedAt = persistedCreatedAt
	booking.UpdatedAt = persistedUpdatedAt

	return nil
}

func (r *SQLRepository) GetByID(ctx context.Context, id uint) (*Booking, error) {
	query := `
		SELECT
			id,
			job_id,
			property_id,
			application_id,
			client_id,
			cleaner_id,
			hiring_company_id,
			provider_company_id,
			status,
			scheduled_at,
			scheduled_end_at,
			reminder_24h_sent_at,
			reminder_2h_sent_at,
			completed_at,
			cancelled_at,
			COALESCE(cancellation_reason, ''),
			cancelled_by,

			COALESCE(no_show_status, 'none'),
			no_show_reported_by,
			no_show_reported_at,
			COALESCE(no_show_reason, ''),
			COALESCE(no_show_response, ''),
			no_show_responded_at,
			no_show_reviewed_by,
			no_show_reviewed_at,
			COALESCE(no_show_review_note, ''),

			closed_at,
			COALESCE(closure_status, ''),
			COALESCE(closure_comment, ''),
			client_confirmed_completion,
			client_would_hire_again,
			client_rating,


			created_at,
			updated_at
		FROM bookings
		WHERE id = $1
		LIMIT 1
	`

	var booking Booking
	var applicationID sql.NullInt64
	var ScheduledAt sql.NullTime
	var ScheduledEndAt sql.NullTime
	var Reminder24hSentAt sql.NullTime
	var Reminder2hSentAt sql.NullTime
	var CompletedAt sql.NullTime
	var CancelledAt sql.NullTime
	var CancelledBy sql.NullInt64

	var NoShowReportedBy sql.NullInt64
	var NoShowReportedAt sql.NullTime
	var noShowRespondedAt sql.NullTime
	var noShowReviewedBy sql.NullInt64
	var noShowReviewedAt sql.NullTime

	var closedAt sql.NullTime
	var wouldHireAgain sql.NullBool
	var clientRating sql.NullInt64

	err := r.db.QueryRowContext(ctx, query, id).Scan(
		&booking.ID,
		&booking.JobID,
		&booking.PropertyID,
		&applicationID,
		&booking.ClientID,
		&booking.CleanerID,
		&booking.HiringCompanyID,
		&booking.ProviderCompanyID,
		&booking.Status,
		&ScheduledAt,
		&ScheduledEndAt,
		&Reminder24hSentAt,
		&Reminder2hSentAt,
		&CompletedAt,
		&CancelledAt,
		&booking.CancellationReason,
		&CancelledBy,

		&booking.NoShowStatus,
		&NoShowReportedBy,
		&NoShowReportedAt,
		&booking.NoShowReason,
		&booking.NoShowResponse,
		&noShowRespondedAt,
		&noShowReviewedBy,
		&noShowReviewedAt,
		&booking.NoShowReviewNote,

		&closedAt,
		&booking.ClosureStatus,
		&booking.ClosureComment,
		&booking.ClientConfirmedCompletion,
		&wouldHireAgain,
		&clientRating,

		&booking.CreatedAt,
		&booking.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrBookingNotFound
	}

	if err != nil {
		return nil, err
	}

	if applicationID.Valid {
		value := uint(applicationID.Int64)
		booking.ApplicationID = &value
	}

	if ScheduledAt.Valid {
		booking.ScheduledAt = &ScheduledAt.Time
	}

	if ScheduledEndAt.Valid {
		booking.ScheduledEndAt = &ScheduledEndAt.Time
	}

	if Reminder24hSentAt.Valid {
		booking.Reminder24hSentAt = &Reminder24hSentAt.Time
	}

	if Reminder2hSentAt.Valid {
		booking.Reminder2hSentAt = &Reminder2hSentAt.Time
	}

	if CompletedAt.Valid {
		booking.CompletedAt = &CompletedAt.Time
	}

	if CancelledAt.Valid {
		booking.CancelledAt = &CancelledAt.Time
	}

	if CancelledBy.Valid {
		value := uint(CancelledBy.Int64)
		booking.CancelledBy = &value
	}

	if NoShowReportedBy.Valid {
		value := uint(NoShowReportedBy.Int64)
		booking.NoShowReportedBy = &value
	}

	if NoShowReportedAt.Valid {
		booking.NoShowReportedAt = &NoShowReportedAt.Time
	}

	if noShowRespondedAt.Valid {
		booking.NoShowRespondedAt = &noShowRespondedAt.Time
	}

	if noShowReviewedBy.Valid {
		value := uint(noShowReviewedBy.Int64)
		booking.NoShowReviewedBy = &value
	}

	if noShowReviewedAt.Valid {
		booking.NoShowReviewedAt = &noShowReviewedAt.Time
	}

	if closedAt.Valid {
		booking.ClosedAt = &closedAt.Time
	}

	if wouldHireAgain.Valid {
		value := wouldHireAgain.Bool
		booking.ClientWouldHireAgain = &value
	}

	if clientRating.Valid {
		value := int(clientRating.Int64)
		booking.ClientRating = &value
	}

	return &booking, nil
}

func (r *SQLRepository) ListByUserID(ctx context.Context, userID uint) ([]Booking, error) {
	query := `
		SELECT
			id,
			job_id,
			property_id,
			application_id,
			client_id,
			cleaner_id,
			hiring_company_id,
			provider_company_id,
			status,
			scheduled_at,
			scheduled_end_at,
			reminder_24h_sent_at,
			reminder_2h_sent_at,
			completed_at,
			cancelled_at,
			COALESCE(cancellation_reason, ''),
			cancelled_by,

			COALESCE(no_show_status, 'none'),
			no_show_reported_by,
			no_show_reported_at,
			COALESCE(no_show_reason, ''),
			COALESCE(no_show_response, ''),
			no_show_responded_at,
			no_show_reviewed_by,
			no_show_reviewed_at,
			COALESCE(no_show_review_note, ''),

			closed_at,
			COALESCE(closure_status, ''),
			COALESCE(closure_comment, ''),
			client_confirmed_completion,
			client_would_hire_again,
			client_rating,

			created_at,
			updated_at
		FROM bookings
		WHERE client_id = $1
			OR cleaner_id = $1
		ORDER BY created_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var bookings []Booking

	for rows.Next() {
		var booking Booking
		var applicationID sql.NullInt64
		var scheduledAt sql.NullTime
		var scheduledEndAt sql.NullTime
		var reminder24hSentAt sql.NullTime
		var reminder2hSentAt sql.NullTime
		var completedAt sql.NullTime
		var cancelledAt sql.NullTime
		var cancelledBy sql.NullInt64

		var noShowReportedBy sql.NullInt64
		var noShowReportedAt sql.NullTime
		var noShowRespondedAt sql.NullTime
		var noShowReviewedBy sql.NullInt64
		var noShowReviewedAt sql.NullTime

		var closedAt sql.NullTime
		var wouldHireAgain sql.NullBool
		var clientRating sql.NullInt64

		err := rows.Scan(
			&booking.ID,
			&booking.JobID,
			&booking.PropertyID,
			&applicationID,
			&booking.ClientID,
			&booking.CleanerID,
			&booking.HiringCompanyID,
			&booking.ProviderCompanyID,
			&booking.Status,
			&scheduledAt,
			&scheduledEndAt,
			&reminder24hSentAt,
			&reminder2hSentAt,
			&completedAt,
			&cancelledAt,
			&booking.CancellationReason,
			&cancelledBy,

			&booking.NoShowStatus,
			&noShowReportedBy,
			&noShowReportedAt,
			&booking.NoShowReason,
			&booking.NoShowResponse,
			&noShowRespondedAt,
			&noShowReviewedBy,
			&noShowReviewedAt,
			&booking.NoShowReviewNote,

			&closedAt,
			&booking.ClosureStatus,
			&booking.ClosureComment,
			&booking.ClientConfirmedCompletion,
			&wouldHireAgain,
			&clientRating,

			&booking.CreatedAt,
			&booking.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}

		if applicationID.Valid {
			value := uint(applicationID.Int64)
			booking.ApplicationID = &value
		}

		if scheduledAt.Valid {
			booking.ScheduledAt = &scheduledAt.Time
		}

		if scheduledEndAt.Valid {
			booking.ScheduledEndAt = &scheduledEndAt.Time
		}

		if reminder24hSentAt.Valid {
			booking.Reminder24hSentAt = &reminder24hSentAt.Time
		}

		if reminder2hSentAt.Valid {
			booking.Reminder2hSentAt = &reminder2hSentAt.Time
		}

		if completedAt.Valid {
			booking.CompletedAt = &completedAt.Time
		}

		if cancelledAt.Valid {
			booking.CancelledAt = &cancelledAt.Time
		}

		if cancelledBy.Valid {
			value := uint(cancelledBy.Int64)
			booking.CancelledBy = &value
		}

		if noShowReportedBy.Valid {
			value := uint(noShowReportedBy.Int64)
			booking.NoShowReportedBy = &value
		}

		if noShowReportedAt.Valid {
			booking.NoShowReportedAt = &noShowReportedAt.Time
		}

		if noShowRespondedAt.Valid {
			booking.NoShowRespondedAt = &noShowRespondedAt.Time
		}

		if noShowReviewedBy.Valid {
			value := uint(noShowReviewedBy.Int64)
			booking.NoShowReviewedBy = &value
		}

		if noShowReviewedAt.Valid {
			booking.NoShowReviewedAt = &noShowReviewedAt.Time
		}

		if closedAt.Valid {
			booking.ClosedAt = &closedAt.Time
		}

		if wouldHireAgain.Valid {
			value := wouldHireAgain.Bool
			booking.ClientWouldHireAgain = &value
		}

		if clientRating.Valid {
			value := int(clientRating.Int64)
			booking.ClientRating = &value
		}

		bookings = append(bookings, booking)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return bookings, nil
}

func (r *SQLRepository) UpdateStatus(ctx context.Context, bookingID uint, status string) error {
	if bookingID == 0 {
		return ErrInvalidInput
	}

	if status == "confirmed" {
		return ErrBookingConflict
	}

	if status != "in_progress" {
		return ErrInvalidInput
	}

	query := `
        UPDATE bookings
        SET status = $1,
            updated_at = $2
        WHERE id = $3
          AND status = 'confirmed'
    `

	result, err := r.db.ExecContext(ctx, query, status, time.Now(), bookingID)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected > 0 {
		return nil
	}

	var currentStatus string

	err = r.db.QueryRowContext(ctx, `
        SELECT status
        FROM bookings
        WHERE id = $1
    `, bookingID).Scan(&currentStatus)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrBookingNotFound
	}

	if err != nil {
		return err
	}

	return ErrBookingConflict
}
func mapBookingConfirmationError(err error) error {
	if err == nil {
		return nil
	}

	var pqErr *pq.Error

	if errors.As(err, &pqErr) &&
		pqErr.Code == "23P01" &&
		pqErr.Constraint == "bookings_cleaner_no_overlap" {
		return ErrBookingConflict
	}

	return err
}

func (r *SQLRepository) ConfirmWithProvider(
	ctx context.Context,
	bookingID uint,
	providerCompanyID *uint,
) error {
	if bookingID == 0 {
		return ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var status string
	var cleanerID uint
	var scheduledAt, scheduledEndAt sql.NullTime

	err = tx.QueryRowContext(ctx, `
        SELECT status, cleaner_id, scheduled_at, scheduled_end_at
        FROM bookings
        WHERE id = $1
        FOR UPDATE
    `, bookingID).Scan(
		&status,
		&cleanerID,
		&scheduledAt,
		&scheduledEndAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrBookingNotFound
	}
	if err != nil {
		return err
	}

	if status != "pending" {
		return ErrBookingConflict
	}

	var clientApprovedAt, cleanerApprovedAt sql.NullTime

	err = tx.QueryRowContext(ctx, `
        SELECT client_approved_at, cleaner_approved_at
        FROM booking_rate_agreements
        WHERE booking_id = $1
        FOR UPDATE
    `, bookingID).Scan(
		&clientApprovedAt,
		&cleanerApprovedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrAgreementNotApproved
	}
	if err != nil {
		return err
	}

	if !clientApprovedAt.Valid || !cleanerApprovedAt.Valid {
		return ErrAgreementNotApproved
	}

	if err := checkConfirmationSchedule(
		ctx,
		tx,
		bookingID,
		cleanerID,
		scheduledAt,
		scheduledEndAt,
	); err != nil {
		return err
	}

	result, err := tx.ExecContext(ctx, `
        UPDATE bookings
        SET status = 'confirmed',
            provider_company_id = $2,
            updated_at = NOW()
        WHERE id = $1
          AND status = 'pending'
    `, bookingID, providerCompanyID)

	if err != nil {
		return mapBookingConfirmationError(err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected != 1 {
		return ErrBookingConflict
	}

	return mapBookingConfirmationError(tx.Commit())
}
func (r *SQLRepository) Complete(ctx context.Context, bookingID uint, status string) error {
	if bookingID == 0 || status != "completed" {
		return ErrInvalidInput
	}

	query := `
        UPDATE bookings
        SET status = $1,
            completed_at = $2,
            updated_at = $2
        WHERE id = $3
          AND status IN ('confirmed', 'in_progress')
    `

	now := time.Now()

	result, err := r.db.ExecContext(ctx, query, status, now, bookingID)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected > 0 {
		return nil
	}

	var currentStatus string

	err = r.db.QueryRowContext(ctx, `
        SELECT status
        FROM bookings
        WHERE id = $1
    `, bookingID).Scan(&currentStatus)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrBookingNotFound
	}

	if err != nil {
		return err
	}

	return ErrBookingConflict
}
func (r *SQLRepository) Cancel(
	ctx context.Context,
	bookingID uint,
	cancelledBy uint,
	reason string,
) error {
	if bookingID == 0 || cancelledBy == 0 {
		return ErrInvalidInput
	}

	query := `
        UPDATE bookings
        SET
            status = 'cancelled',
            cancelled_at = $1,
            cancellation_reason = $2,
            cancelled_by = $3,
            updated_at = $1
        WHERE id = $4
          AND status IN ('pending', 'confirmed', 'in_progress')
    `

	now := time.Now()

	result, err := r.db.ExecContext(
		ctx,
		query,
		now,
		reason,
		cancelledBy,
		bookingID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected > 0 {
		return nil
	}

	var currentStatus string

	err = r.db.QueryRowContext(ctx, `
        SELECT status
        FROM bookings
        WHERE id = $1
    `, bookingID).Scan(&currentStatus)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrBookingNotFound
	}

	if err != nil {
		return err
	}

	return ErrBookingConflict
}
func (r *SQLRepository) GetUserEmail(ctx context.Context, userID uint) (string, error) {
	query := `
		SELECT email
		FROM users
		WHERE id = $1
		LIMIT 1
	`
	var email string

	err := r.db.QueryRowContext(ctx, query, userID).Scan(&email)
	if err != nil {
		return "", err
	}

	return email, nil
}

func (r *SQLRepository) Close(ctx context.Context, bookingID uint, rating int, wouldHireAgain bool, comment string) error {
	query := `
		UPDATE bookings
		SET
			status = 'closed',
			closure_status = 'client_confirmed',
			client_confirmed_completion = true,
			client_rating = $1,
			client_would_hire_again = $2,
			closure_comment = $3,
			closed_at = $4,
			updated_at = $4
		WHERE id = $5
          AND status = 'completed'
	`

	now := time.Now()

	result, err := r.db.ExecContext(
		ctx,
		query,
		rating,
		wouldHireAgain,
		comment,
		now,
		bookingID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		var currentStatus string

		err = r.db.QueryRowContext(ctx, `
        SELECT status
        FROM bookings
        WHERE id = $1
    `, bookingID).Scan(&currentStatus)

		if errors.Is(err, sql.ErrNoRows) {
			return ErrBookingNotFound
		}

		if err != nil {
			return err
		}

		return ErrBookingConflict
	}

	return nil
}

func (r *SQLRepository) MarkJobCompleted(ctx context.Context, jobID uint) error {
	query := `
		UPDATE jobs
		SET
			status = 'completed',
			updated_at = $1
		WHERE id = $2
	`

	_, err := r.db.ExecContext(ctx, query, time.Now(), jobID)
	return err
}

func (r *SQLRepository) MarkApplicationAccepted(ctx context.Context, applicationID uint) error {
	query := `
		UPDATE applications
		SET status = 'accepted',
			updated_at = $1
		WHERE id = $2
	`

	_, err := r.db.ExecContext(ctx, query, time.Now(), applicationID)
	return err
}

func (r *SQLRepository) CloseWithTransaction(ctx context.Context, input CloseBookingTransaction) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	committed := false

	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	now := time.Now()

	closedBookingQuery := `
		UPDATE bookings
		SET
			status = 'closed',
			closure_status = 'client_confirmed',
			client_confirmed_completion = true,
			client_rating = $1,
			client_would_hire_again = $2,
			closure_comment = $3,
			closed_at = $4,
			updated_at = $4
		WHERE id = $5
		AND status = 'completed'
	`

	result, err := tx.ExecContext(
		ctx,
		closedBookingQuery,
		input.Rating,
		input.WouldHireAgain,
		input.Comment,
		now,
		input.BookingID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		var currentStatus string

		err = tx.QueryRowContext(ctx, `
        SELECT status
        FROM bookings
        WHERE id = $1
    `, input.BookingID).Scan(&currentStatus)

		if errors.Is(err, sql.ErrNoRows) {
			return ErrBookingNotFound
		}
		if err != nil {
			return err
		}

		return ErrBookingConflict
	}

	createReviewQuery := `
		INSERT INTO reviews (
			booking_id,
			job_id,
			cleaner_id,
			client_id,
			rating,
			comment,
			created_at,
			updated_at
		)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $7)
	`

	_, err = tx.ExecContext(
		ctx,
		createReviewQuery,
		input.BookingID,
		input.JobID,
		input.CleanerID,
		input.ClientID,
		input.Rating,
		input.Comment,
		now,
	)

	if err != nil {
		return err
	}

	if input.AddToFavourites {
		addFavouriteQuery := `
			INSERT INTO favorite_cleaners (
				client_id,
				cleaner_id,
				created_at
			)
				VALUES ($1, $2, $3)
				ON CONFLICT DO NOTHING
		`

		_, err = tx.ExecContext(
			ctx,
			addFavouriteQuery,
			input.ClientID,
			input.CleanerID,
			now,
		)
		if err != nil {
			return err
		}
	}

	if input.SetAsPreferred {
		addPreferredQuery := `
			INSERT INTO preferred_cleaners (
				client_id,
				cleaner_id,
				created_at
			)
				VALUES ($1, $2, $3)
				ON CONFLICT DO NOTHING
		`

		_, err = tx.ExecContext(
			ctx,
			addPreferredQuery,
			input.ClientID,
			input.CleanerID,
			now,
		)
		if err != nil {
			return err
		}
	}

	createTimelineQuery := `
		INSERT INTO booking_status_history(
			booking_id,
			changed_by,
			from_status,
			to_status,
			note,
			created_at
		)
		VALUES ($1, $2, $3, 'closed', $4, $5)
	`

	_, err = tx.ExecContext(
		ctx,
		createTimelineQuery,
		input.BookingID,
		input.ChangedBy,
		input.PreviousStatus,
		"Client confirmed completion and closed the booking",
		now,
	)
	if err != nil {
		return err
	}

	createNotificationQuery := `
		INSERT INTO notifications (
			user_id,
			title,
			message,
			type,
			is_read,
			created_at,
			updated_at
		)
		VALUES ($1, $2, $3, 'booking', false, $4, $4)
	`

	_, err = tx.ExecContext(
		ctx,
		createNotificationQuery,
		input.CleanerID,
		input.NotificationTitle,
		input.NotificationMessage,
		now,
	)
	if err != nil {
		return err
	}

	if err := awardLifetimeBookingRewardsTx(
		ctx, tx, input.BookingID,
	); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	committed = true

	return nil
}

func (r *SQLRepository) HasScheduleConflict(ctx context.Context, cleanerID uint, startAt time.Time, endAt time.Time, excludeBookingID uint) (bool, error) {
	query := `
		SELECT EXISTS (
			SELECT 1
			FROM bookings
			WHERE cleaner_id = $1
				AND id <> $2
				AND status IN (
					'pending',
					'confirmed',
					'in_progress'
				)
				AND scheduled_at IS NOT NULL
				AND scheduled_end_at IS NOT NULL
				AND scheduled_at < $4
				AND scheduled_end_at > $3
		)
	`

	var conflict bool

	err := r.db.QueryRowContext(
		ctx,
		query,
		cleanerID,
		excludeBookingID,
		startAt,
		endAt,
	).Scan(&conflict)

	if err != nil {
		return false, err
	}

	return conflict, nil
}

func (r *SQLRepository) ReportNoShow(ctx context.Context, bookingID uint, reportedBy uint, reason string) error {
	if bookingID == 0 ||
		reportedBy == 0 ||
		strings.TrimSpace(reason) == "" {
		return ErrInvalidInput
	}

	now := time.Now()

	query := `
		UPDATE bookings
		SET
			no_show_status = 'reported',
			no_show_reported_by = $1,
			no_show_reported_at = $2,
			no_show_reason = $3,

			no_show_response = NULL,
			no_show_responded_at = NULL,
			no_show_reviewed_by = NULL,
			no_show_reviewed_at = NULL,
			no_show_review_note = NULL,

			updated_at = $4
			WHERE id = $5
		  AND COALESCE(no_show_status, 'none') = 'none'
	`

	result, err := r.db.ExecContext(
		ctx,
		query,
		reportedBy,
		now,
		strings.TrimSpace(reason),
		now,
		bookingID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrNoShowAlreadyReported
	}

	return nil
}

func (r *SQLRepository) RespondToNoShow(ctx context.Context, bookingID uint, response string) error {
	response = strings.TrimSpace(response)

	if bookingID == 0 || response == "" {
		return ErrInvalidInput
	}

	now := time.Now()

	query := `
		UPDATE bookings
		SET
			no_show_status = 'disputed',
			no_show_response = $1,
			no_show_responded_at = $2,
			updated_at = $3
		WHERE id = $4
		  AND no_show_status = 'reported'
		  AND no_show_responded_at IS NULL
	`

	result, err := r.db.ExecContext(
		ctx,
		query,
		response,
		now,
		now,
		bookingID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrNoShowResponseExists
	}

	return nil
}

func (r *SQLRepository) ReviewNoShow(ctx context.Context, bookingID uint, reviewedBy uint, decision string, note string) error {
	decision = strings.ToLower(
		strings.TrimSpace(decision),
	)

	note = strings.TrimSpace(note)

	if bookingID == 0 || reviewedBy == 0 {
		return ErrInvalidInput
	}

	if decision != "confirmed" &&
		decision != "rejected" {
		return ErrInvalidNoShowDecision
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var previousStatus string
	var previousNoShowStatus string
	var previousNote string

	err = tx.QueryRowContext(ctx, `
    SELECT status,
           COALESCE(no_show_status, 'none'),
           COALESCE(no_show_review_note, '')
    FROM bookings
    WHERE id = $1
    FOR UPDATE
`, bookingID).Scan(
		&previousStatus,
		&previousNoShowStatus,
		&previousNote,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoShowAlreadyReviewed
	}
	if err != nil {
		return err
	}
	now := time.Now()

	query := `
	UPDATE bookings
	SET
		no_show_status = $1,
		no_show_reviewed_by = $2,
		no_show_reviewed_at = $3,
		no_show_review_note = $4,

		status = CASE
			WHEN $5 = 'confirmed' THEN 'cancelled'
			ELSE status
		END,

		cancelled_at = CASE
			WHEN $5 = 'confirmed' THEN $6
			ELSE cancelled_at
		END,

		cancelled_by = CASE
			WHEN $5 = 'confirmed' THEN $2
			ELSE cancelled_by
		END,

		cancellation_reason = CASE
			WHEN $5 = 'confirmed' THEN 'Confirmed cleaner no-show'
			ELSE cancellation_reason
		END,

		updated_at = $7
	WHERE id = $8
	  AND no_show_status IN (
		'reported',
		'disputed'
	  )
`

	result, err := tx.ExecContext(
		ctx,
		query,
		decision,   // $1 varchar no_show_status
		reviewedBy, // $2
		now,        // $3 timestamptz no_show_reviewed_at
		note,       // $4
		decision,   // $5 text/CASE decision
		now,        // $6 timestamp cancelled_at
		now,        // $7 timestamp updated_at
		bookingID,  // $8
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrNoShowAlreadyReviewed
	}

	action := "booking.no_show.reject"
	nextStatus := previousStatus

	if decision == "confirmed" {
		action = "booking.no_show.confirm"
		nextStatus = "cancelled"
	}

	err = adminaudit.Record(ctx, tx, adminaudit.Entry{
		AdminUserID: reviewedBy,
		Action:      action,
		TargetType:  "booking",
		TargetID:    bookingID,
		PreviousState: map[string]string{
			"status":              previousStatus,
			"no_show_status":      previousNoShowStatus,
			"no_show_review_note": previousNote,
		},
		NewState: map[string]string{
			"status":              nextStatus,
			"no_show_status":      decision,
			"no_show_review_note": note,
		},
	})
	if err != nil {
		return err
	}

	return tx.Commit()
}

func (r *SQLRepository) CountConfirmedNoShows(ctx context.Context, cleanerID uint, since time.Time) (int, error) {
	if cleanerID == 0 {
		return 0, ErrInvalidInput
	}

	query := `
		SELECT COUNT(*)
		FROM bookings
		WHERE cleaner_id = $1
		  AND no_show_status = 'confirmed'
		  AND no_show_reviewed_at IS NOT NULL
		  AND no_show_reviewed_at >= $2
	`

	var count int

	err := r.db.QueryRowContext(
		ctx,
		query,
		cleanerID,
		since,
	).Scan(&count)

	if err != nil {
		return 0, err
	}

	return count, nil
}

func (r *SQLRepository) ListUpcomingForReminders(ctx context.Context, now time.Time, horizon time.Time) ([]Booking, error) {
	if horizon.Before(now) {
		return nil, ErrInvalidInput
	}

	query := `
		SELECT
			id,
			job_id,
			property_id,
			application_id,
			client_id,
			cleaner_id,
			status,
			scheduled_at,
			scheduled_end_at,
			reminder_24h_sent_at,
			reminder_2h_sent_at
		FROM bookings
		WHERE status = 'confirmed'
		  AND scheduled_at IS NOT NULL
		  AND scheduled_at > $1
		  AND scheduled_at <= $2
		  AND (
				reminder_24h_sent_at IS NULL
				OR reminder_2h_sent_at IS NULL
		  )
		ORDER BY scheduled_at ASC
	`

	rows, err := r.db.QueryContext(
		ctx,
		query,
		now,
		horizon,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var bookings []Booking

	for rows.Next() {
		var booking Booking
		var applicationID sql.NullInt64
		var scheduledAt sql.NullTime
		var scheduledEndAt sql.NullTime
		var reminder24hSentAt sql.NullTime
		var reminder2hSentAt sql.NullTime

		if err := rows.Scan(
			&booking.ID,
			&booking.JobID,
			&booking.PropertyID,
			&applicationID,
			&booking.ClientID,
			&booking.CleanerID,
			&booking.Status,
			&scheduledAt,
			&scheduledEndAt,
			&reminder24hSentAt,
			&reminder2hSentAt,
		); err != nil {
			return nil, err
		}

		if applicationID.Valid {
			value := uint(applicationID.Int64)
			booking.ApplicationID = &value
		}

		if scheduledAt.Valid {
			booking.ScheduledAt = &scheduledAt.Time
		}

		if scheduledEndAt.Valid {
			booking.ScheduledEndAt = &scheduledEndAt.Time
		}

		if reminder24hSentAt.Valid {
			booking.Reminder24hSentAt = &reminder24hSentAt.Time
		}

		if reminder2hSentAt.Valid {
			booking.Reminder2hSentAt = &reminder2hSentAt.Time
		}

		bookings = append(bookings, booking)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return bookings, nil
}

func (r *SQLRepository) Mark24HourReminderSent(ctx context.Context, bookingID uint, sentAt time.Time) error {
	if bookingID == 0 || sentAt.IsZero() {
		return ErrInvalidInput
	}

	query := `
		UPDATE bookings
		SET
			reminder_24h_sent_at = $1,
			updated_at = $1
		WHERE id = $2
		  AND reminder_24h_sent_at IS NULL
	`

	result, err := r.db.ExecContext(
		ctx,
		query,
		sentAt,
		bookingID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return nil
	}

	return nil
}

func (r *SQLRepository) Mark2HourReminderSent(ctx context.Context, bookingID uint, sentAt time.Time) error {
	if bookingID == 0 || sentAt.IsZero() {
		return ErrInvalidInput
	}

	query := `
		UPDATE bookings
		SET
			reminder_2h_sent_at = $1,
			updated_at = $1
		WHERE id = $2
		  AND reminder_2h_sent_at IS NULL
	`

	result, err := r.db.ExecContext(
		ctx,
		query,
		sentAt,
		bookingID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return nil
	}

	return nil
}
