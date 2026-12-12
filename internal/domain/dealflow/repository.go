package dealflow

import (
	"context"
	"database/sql"
	"errors"
	"github.com/rodrigueghenda/jobira/internal/bookingsecurity"
	"github.com/rodrigueghenda/jobira/internal/domain/favorites"
	"time"
)

var (
	ErrNotFound               = errors.New("DealFlow negotiation not found")
	ErrApplicationUnavailable = errors.New("application unavailable for negotiation")
)

type Negotiation struct {
	ID            uint `json:"id"`
	ApplicationID uint `json:"application_id"`
	ClientID      uint `json:"client_id"`
	CleanerID     uint `json:"cleaner_id"`
	State
	AcceptedAttempt *int       `json:"accepted_attempt,omitempty"`
	ResolvedAt      *time.Time `json:"resolved_at,omitempty"`
}

type Offer struct {
	ID            uint      `json:"id"`
	NegotiationID uint      `json:"negotiation_id"`
	AttemptNumber int       `json:"attempt_number"`
	ProposedBy    uint      `json:"proposed_by"`
	ProposerSide  string    `json:"proposer_side"`
	AmountPence   int64     `json:"amount_pence"`
	Currency      string    `json:"currency"`
	RateType      string    `json:"rate_type"`
	PaymentMethod string    `json:"payment_method"`
	Note          string    `json:"note"`
	CreatedAt     time.Time `json:"created_at"`
}

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func lockApplication(
	ctx context.Context,
	tx *sql.Tx,
	applicationID uint,
	actorID uint,
) (*Negotiation, string, error) {
	n := &Negotiation{ApplicationID: applicationID}

	var jobID uint

	err := tx.QueryRowContext(ctx, `
        SELECT job_id
        FROM applications
        WHERE id = $1
    `, applicationID).Scan(&jobID)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", ErrNotFound
	}

	if err != nil {
		return nil, "", err
	}

	if _, err := tx.ExecContext(ctx, `
        SELECT pg_advisory_xact_lock(
            hashtextextended('jobira:dealflow:job:' || $1::text, 0)
        )
    `, jobID); err != nil {
		return nil, "", err
	}

	var applicationStatus, jobStatus, purpose string
	var clientStatus, cleanerStatus string

	err = tx.QueryRowContext(ctx, `
        SELECT j.client_id, a.cleaner_id,
               a.status, j.status,
               COALESCE(j.job_purpose, ''),
               c.account_status, p.account_status
        FROM applications a
        JOIN jobs j ON j.id = a.job_id
        JOIN users c ON c.id = j.client_id
        JOIN users p ON p.id = a.cleaner_id
        WHERE a.id = $1
        FOR UPDATE OF j, a
        FOR SHARE OF c, p
    `, applicationID).Scan(
		&n.ClientID,
		&n.CleanerID,
		&applicationStatus,
		&jobStatus,
		&purpose,
		&clientStatus,
		&cleanerStatus,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", ErrNotFound
	}

	if err != nil {
		return nil, "", err
	}

	side, err := ParticipantSide(
		actorID, n.ClientID, n.CleanerID,
	)

	if err != nil {
		return nil, "", err
	}

	if clientStatus != "active" ||
		cleanerStatus != "active" ||
		jobStatus != "open" ||
		!isCleaningPurpose(purpose) {
		return nil, "", ErrApplicationUnavailable
	}

	switch applicationStatus {
	case "pending", "shortlisted", "invited":
	default:
		return nil, "", ErrApplicationUnavailable
	}

	var providerAllowed bool

	err = tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM users u
            WHERE u.id = $1
              AND u.account_status = 'active'
              AND (
                  (u.account_family = 'solo'
                   AND u.role = 'cleaner')
                  OR
                  (
                      (
                          (u.account_family IN ('duo', 'small_team')
                           AND u.role = 'cleaner')
                          OR
                          (u.account_family = 'company'
                           AND u.role = 'company')
                      )
                      AND EXISTS (
                          SELECT 1
                          FROM companies c
                          WHERE c.owner_id = u.id
                            AND c.account_type = u.account_family
                          FOR SHARE
                      )
                  )
              )
        )
    `, n.CleanerID).Scan(&providerAllowed)

	if err != nil {
		return nil, "", err
	}

	if !providerAllowed {
		return nil, "", ErrForbidden
	}

	var hiringCompanyID, propertyID *uint

	err = tx.QueryRowContext(ctx, `
        SELECT company_id, property_id
        FROM jobs
        WHERE id = $1
    `, jobID).Scan(&hiringCompanyID, &propertyID)

	if err != nil {
		return nil, "", err
	}

	if err := bookingsecurity.LockPermissions(
		ctx, tx, n.ClientID, hiringCompanyID, propertyID,
	); err != nil {
		if errors.Is(err, bookingsecurity.ErrForbidden) {
			return nil, "", ErrForbidden
		}
		return nil, "", err
	}

	var existingBooking bool

	err = tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM bookings b
            JOIN applications a
              ON a.job_id = b.job_id
             AND a.cleaner_id = b.cleaner_id
            WHERE a.id = $1
        )
    `, applicationID).Scan(&existingBooking)

	if err != nil {
		return nil, "", err
	}

	if existingBooking {
		return nil, "", ErrApplicationUnavailable
	}

	return n, side, nil
}

func loadNegotiation(
	ctx context.Context,
	tx *sql.Tx,
	n *Negotiation,
) error {
	err := tx.QueryRowContext(ctx, `
        SELECT id, status, attempt_count,
               accepted_attempt, resolved_at
        FROM dealflow_negotiations
        WHERE application_id = $1
        FOR UPDATE
    `, n.ApplicationID).Scan(
		&n.ID,
		&n.Status,
		&n.AttemptCount,
		&n.AcceptedAttempt,
		&n.ResolvedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}

	if err != nil {
		return err
	}

	if n.AttemptCount > 0 {
		return tx.QueryRowContext(ctx, `
            SELECT proposer_side
            FROM dealflow_offers
            WHERE negotiation_id = $1
              AND attempt_number = $2
        `, n.ID, n.AttemptCount).Scan(
			&n.LastProposerSide,
		)
	}

	return nil
}

func (r *SQLRepository) SubmitOffer(
	ctx context.Context,
	applicationID uint,
	actorID uint,
	req OfferRequest,
) (*Negotiation, *Offer, error) {
	if applicationID == 0 || actorID == 0 {
		return nil, nil, ErrInvalidOffer
	}

	if err := req.NormalizeAndValidate(); err != nil {
		return nil, nil, err
	}

	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return nil, nil, err
	}

	defer tx.Rollback()

	n, side, err := lockApplication(
		ctx, tx, applicationID, actorID,
	)

	if err != nil {
		return nil, nil, err
	}

	if err := favorites.AuthorizeTalentPoolApplicationInTransaction(
		ctx, tx, applicationID,
	); err != nil {
		switch {
		case errors.Is(err, favorites.ErrTalentForbidden),
			errors.Is(err, favorites.ErrTalentSubscription),
			errors.Is(err, favorites.ErrCleanerTalentSubscription):
			return nil, nil, ErrForbidden
		default:
			return nil, nil, err
		}
	}

	err = loadNegotiation(ctx, tx, n)

	if errors.Is(err, ErrNotFound) {
		n.State = State{Status: StatusActive}

		if err := ValidateNextOffer(n.State, side, &req); err != nil {
			return nil, nil, err
		}

		err = tx.QueryRowContext(ctx, `
            INSERT INTO dealflow_negotiations (
                application_id
            )
            VALUES ($1)
            RETURNING id
        `, applicationID).Scan(&n.ID)
	}

	if err != nil {
		return nil, nil, err
	}

	if err := ValidateNextOffer(n.State, side, &req); err != nil {
		return nil, nil, err
	}

	o := &Offer{
		NegotiationID: n.ID,
		AttemptNumber: n.AttemptCount + 1,
		ProposedBy:    actorID,
		ProposerSide:  side,
		AmountPence:   req.AmountPence,
		Currency:      req.Currency,
		RateType:      req.RateType,
		PaymentMethod: req.PaymentMethod,
		Note:          req.Note,
	}

	err = tx.QueryRowContext(ctx, `
        INSERT INTO dealflow_offers (
            negotiation_id,
            attempt_number,
            proposed_by,
            proposer_side,
            amount_pence,
            currency,
            rate_type,
            payment_method,
            note
        )
        VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
        RETURNING id, created_at
    `,
		o.NegotiationID,
		o.AttemptNumber,
		o.ProposedBy,
		o.ProposerSide,
		o.AmountPence,
		o.Currency,
		o.RateType,
		o.PaymentMethod,
		o.Note,
	).Scan(&o.ID, &o.CreatedAt)

	if err != nil {
		return nil, nil, err
	}

	err = tx.QueryRowContext(ctx, `
        UPDATE dealflow_negotiations
        SET attempt_count = $2,
            updated_at = NOW()
        WHERE id = $1
        RETURNING attempt_count
    `, n.ID, o.AttemptNumber).Scan(
		&n.AttemptCount,
	)

	if err != nil {
		return nil, nil, err
	}

	n.LastProposerSide = side

	if err := appendConversationEvent(ctx, tx, n, actorID, o); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}

	return n, o, nil
}

func (r *SQLRepository) Decide(
	ctx context.Context,
	applicationID uint,
	actorID uint,
	req DecisionRequest,
) (*Negotiation, error) {
	tx, err := r.db.BeginTx(ctx, nil)

	if err != nil {
		return nil, err
	}

	defer tx.Rollback()

	n, side, err := lockApplication(
		ctx, tx, applicationID, actorID,
	)

	if err != nil {
		return nil, err
	}

	if err := loadNegotiation(ctx, tx, n); err != nil {
		return nil, err
	}

	status, err := ResolveDecision(
		n.State, side, req,
	)

	if err != nil {
		return nil, err
	}

	var acceptedAttempt *int

	if status == StatusAccepted {
		if err := favorites.AuthorizeTalentPoolApplicationInTransaction(
			ctx, tx, applicationID,
		); err != nil {
			switch {
			case errors.Is(err, favorites.ErrTalentForbidden),
				errors.Is(err, favorites.ErrTalentSubscription),
				errors.Is(err, favorites.ErrCleanerTalentSubscription):
				return nil, ErrForbidden
			default:
				return nil, err
			}
		}

		attempt := n.AttemptCount
		acceptedAttempt = &attempt
	}

	err = tx.QueryRowContext(ctx, `
        UPDATE dealflow_negotiations
        SET status = $2,
            accepted_attempt = $3,
            resolved_at = NOW(),
            updated_at = NOW()
        WHERE id = $1
        RETURNING status, accepted_attempt, resolved_at
    `,
		n.ID,
		status,
		acceptedAttempt,
	).Scan(
		&n.Status,
		&n.AcceptedAttempt,
		&n.ResolvedAt,
	)

	if err != nil {
		return nil, err
	}

	if err := appendConversationEvent(ctx, tx, n, actorID, nil); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return n, nil
}

func isCleaningPurpose(purpose string) bool {
	switch purpose {
	case "personal_cleaning",
		"rental_cleaning",
		"airbnb_cleaning",
		"commercial_cleaning":
		return true
	default:
		return false
	}
}
