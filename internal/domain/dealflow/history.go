package dealflow

import (
	"context"
	"database/sql"
	"errors"
)

type History struct {
	Negotiation       *Negotiation `json:"negotiation"`
	Offers            []Offer      `json:"offers"`
	RemainingAttempts int          `json:"remaining_attempts"`
	FinalOffer        bool         `json:"final_offer"`
	CanOffer          bool         `json:"can_offer"`
	CanDecide         bool         `json:"can_decide"`
}

func (r *SQLRepository) GetHistory(
	ctx context.Context,
	applicationID uint,
	actorID uint,
) (*History, error) {
	if applicationID == 0 || actorID == 0 {
		return nil, ErrInvalidOffer
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	})

	if err != nil {
		return nil, err
	}

	defer tx.Rollback()

	n := &Negotiation{
		ApplicationID: applicationID,
	}

	var clientStatus, cleanerStatus string
	var applicationStatus, jobStatus, purpose string

	err = tx.QueryRowContext(ctx, `
        SELECT j.client_id, a.cleaner_id,
               c.account_status, p.account_status,
               a.status, j.status,
               COALESCE(j.job_purpose, '')
        FROM applications a
        JOIN jobs j ON j.id = a.job_id
        JOIN users c ON c.id = j.client_id
        JOIN users p ON p.id = a.cleaner_id
        WHERE a.id = $1
    `, applicationID).Scan(
		&n.ClientID,
		&n.CleanerID,
		&clientStatus,
		&cleanerStatus,
		&applicationStatus,
		&jobStatus,
		&purpose,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}

	if err != nil {
		return nil, err
	}

	side, err := ParticipantSide(
		actorID, n.ClientID, n.CleanerID,
	)

	if err != nil {
		return nil, err
	}

	if clientStatus != "active" ||
		cleanerStatus != "active" {
		return nil, ErrForbidden
	}

	available := jobStatus == "open" &&
		isCleaningPurpose(purpose) &&
		(applicationStatus == "pending" ||
			applicationStatus == "shortlisted" ||
			applicationStatus == "invited")

	result := &History{
		Negotiation: n,
		Offers:      make([]Offer, 0),
	}

	err = tx.QueryRowContext(ctx, `
        SELECT id, status, attempt_count,
               accepted_attempt, resolved_at
        FROM dealflow_negotiations
        WHERE application_id = $1
    `, applicationID).Scan(
		&n.ID,
		&n.Status,
		&n.AttemptCount,
		&n.AcceptedAttempt,
		&n.ResolvedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		if !available {
			return nil, ErrApplicationUnavailable
		}

		n.State = State{Status: StatusActive}

		result.RemainingAttempts = MaxAttempts
		result.CanOffer = side == SideClient

		if err := tx.Commit(); err != nil {
			return nil, err
		}

		return result, nil
	}

	if err != nil {
		return nil, err
	}

	rows, err := tx.QueryContext(ctx, `
        SELECT id, negotiation_id, attempt_number,
               proposed_by, proposer_side,
               amount_pence, currency, rate_type,
               payment_method, note, created_at
        FROM dealflow_offers
        WHERE negotiation_id = $1
        ORDER BY attempt_number ASC
    `, n.ID)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	for rows.Next() {
		var o Offer

		if err := rows.Scan(
			&o.ID,
			&o.NegotiationID,
			&o.AttemptNumber,
			&o.ProposedBy,
			&o.ProposerSide,
			&o.AmountPence,
			&o.Currency,
			&o.RateType,
			&o.PaymentMethod,
			&o.Note,
			&o.CreatedAt,
		); err != nil {
			return nil, err
		}

		result.Offers = append(result.Offers, o)
		n.LastProposerSide = o.ProposerSide
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := rows.Close(); err != nil {
		return nil, err
	}

	if len(result.Offers) != n.AttemptCount {
		return nil, errors.New(
			"DealFlow offer history integrity mismatch",
		)
	}

	populateHistoryActions(result, side, available)

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return result, nil
}

func populateHistoryActions(
	h *History,
	side string,
	available bool,
) {
	n := h.Negotiation

	h.RemainingAttempts = 0
	h.FinalOffer = n.AttemptCount == MaxAttempts
	h.CanOffer = false
	h.CanDecide = false

	if !available || n.Status != StatusActive {
		return
	}

	h.RemainingAttempts = MaxAttempts - n.AttemptCount

	if n.AttemptCount == 0 {
		h.CanOffer = side == SideClient
		return
	}

	opposite := side != n.LastProposerSide

	h.CanOffer = opposite &&
		n.AttemptCount < MaxAttempts

	h.CanDecide = opposite
}
