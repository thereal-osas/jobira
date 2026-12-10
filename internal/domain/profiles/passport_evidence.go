package profiles

import (
	"context"
	"database/sql"
	"errors"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/lib/pq"
)

var ErrPassportEvidenceConflict = errors.New(
	"active professional evidence already exists",
)

type PassportExperienceRequest struct {
	ClaimedYears    int    `json:"claimed_years"`
	EvidenceSummary string `json:"evidence_summary"`
}

type PassportReferenceRequest struct {
	RefereeName      string `json:"referee_name"`
	RefereeEmail     string `json:"referee_email"`
	Organisation     string `json:"organisation"`
	Relationship     string `json:"relationship"`
	ReferenceSummary string `json:"reference_summary"`
	ConsentConfirmed bool   `json:"consent_confirmed"`
}

type PassportEvidenceReview struct {
	Status        string `json:"status"`
	VerifiedYears int    `json:"verified_years"`
	IsPositive    bool   `json:"is_positive"`
	Reason        string `json:"reason"`
}

func passportTextValid(value string, maximum int) bool {
	length := utf8.RuneCountInString(strings.TrimSpace(value))
	return length > 0 && length <= maximum
}

func (p *PassportExperienceRequest) Validate() error {
	p.EvidenceSummary = strings.TrimSpace(p.EvidenceSummary)

	if p.ClaimedYears < 1 ||
		p.ClaimedYears > 80 ||
		!passportTextValid(p.EvidenceSummary, 2000) {
		return ErrPassportInvalid
	}

	return nil
}

func (p *PassportReferenceRequest) Validate() error {
	p.RefereeName = strings.TrimSpace(p.RefereeName)
	p.RefereeEmail = strings.ToLower(strings.TrimSpace(p.RefereeEmail))
	p.Organisation = strings.TrimSpace(p.Organisation)
	p.Relationship = strings.TrimSpace(p.Relationship)
	p.ReferenceSummary = strings.TrimSpace(p.ReferenceSummary)

	address, err := mail.ParseAddress(p.RefereeEmail)

	if err != nil ||
		address.Address != p.RefereeEmail ||
		!strings.Contains(p.RefereeEmail, "@") ||
		!passportTextValid(p.RefereeEmail, 254) ||
		!passportTextValid(p.RefereeName, 150) ||
		utf8.RuneCountInString(p.Organisation) > 150 ||
		!passportTextValid(p.Relationship, 150) ||
		!passportTextValid(p.ReferenceSummary, 2000) ||
		!p.ConsentConfirmed {
		return ErrPassportInvalid
	}

	return nil
}

func (p *PassportEvidenceReview) Validate(
	kind string,
	claimedYears int,
	currentStatus string,
) error {
	p.Reason = strings.TrimSpace(p.Reason)

	if !passportTextValid(p.Reason, 2000) {
		return ErrPassportInvalid
	}

	switch p.Status {
	case "verified", "rejected":
		if currentStatus != "pending" {
			return ErrPassportInvalid
		}
	case "revoked":
		if currentStatus != "verified" {
			return ErrPassportInvalid
		}
	default:
		return ErrPassportInvalid
	}

	switch kind {
	case "experience":
		if p.IsPositive {
			return ErrPassportInvalid
		}

		if p.Status == "verified" {
			if p.VerifiedYears < 1 ||
				p.VerifiedYears > claimedYears {
				return ErrPassportInvalid
			}
		} else if p.VerifiedYears != 0 {
			return ErrPassportInvalid
		}

	case "reference":
		if p.VerifiedYears != 0 ||
			(p.IsPositive && p.Status != "verified") {
			return ErrPassportInvalid
		}

	default:
		return ErrPassportInvalid
	}

	return nil
}

func passportEvidenceError(err error) error {
	var pgErr *pq.Error

	if errors.As(err, &pgErr) &&
		pgErr.Code == "23505" {
		switch pgErr.Constraint {
		case "passport_experience_active_unique",
			"passport_reference_active_unique":
			return ErrPassportEvidenceConflict
		}
	}

	return err
}

func (r *PassportRepository) SubmitExperience(
	ctx context.Context,
	userID uint,
	req PassportExperienceRequest,
) (uint, error) {
	if userID == 0 {
		return 0, ErrPassportForbidden
	}

	if err := req.Validate(); err != nil {
		return 0, err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if err := r.authorizeOwner(ctx, tx, userID); err != nil {
		return 0, err
	}

	var id uint

	err = tx.QueryRowContext(ctx, `
        INSERT INTO passport_experience_verifications (
            user_id, claimed_years, evidence_summary
        )
        VALUES ($1,$2,$3)
        RETURNING id
    `, userID, req.ClaimedYears, req.EvidenceSummary).Scan(&id)

	if err != nil {
		return 0, passportEvidenceError(err)
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}

	return id, nil
}

func (r *PassportRepository) SubmitReference(
	ctx context.Context,
	userID uint,
	req PassportReferenceRequest,
) (uint, error) {
	if userID == 0 {
		return 0, ErrPassportForbidden
	}

	if err := req.Validate(); err != nil {
		return 0, err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if err := r.authorizeOwner(ctx, tx, userID); err != nil {
		return 0, err
	}

	var selfReference bool

	err = tx.QueryRowContext(ctx, `
        SELECT lower(btrim(email)) = $2
        FROM users
        WHERE id = $1
    `, userID, req.RefereeEmail).Scan(&selfReference)

	if err != nil {
		return 0, err
	}

	if selfReference {
		return 0, ErrPassportInvalid
	}

	var id uint

	err = tx.QueryRowContext(ctx, `
        INSERT INTO passport_professional_references (
            user_id, referee_name, referee_email,
            organisation, relationship,
            reference_summary, consent_confirmed
        )
        VALUES ($1,$2,$3,$4,$5,$6,$7)
        RETURNING id
    `, userID, req.RefereeName, req.RefereeEmail,
		req.Organisation, req.Relationship,
		req.ReferenceSummary, req.ConsentConfirmed).Scan(&id)

	if err != nil {
		return 0, passportEvidenceError(err)
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}

	return id, nil
}

func authorizePassportReviewer(
	ctx context.Context,
	tx *sql.Tx,
	reviewerID uint,
) error {
	if reviewerID == 0 {
		return ErrPassportForbidden
	}

	var allowed bool

	err := tx.QueryRowContext(ctx, `
        SELECT role = 'admin' AND account_status = 'active'
        FROM users
        WHERE id = $1
        FOR SHARE
    `, reviewerID).Scan(&allowed)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrPassportForbidden
	}

	if err != nil {
		return err
	}

	if !allowed {
		return ErrPassportForbidden
	}

	return nil
}

func (r *PassportRepository) ReviewEvidence(
	ctx context.Context,
	reviewerID, evidenceID uint,
	kind string,
	req PassportEvidenceReview,
) error {
	if evidenceID == 0 {
		return ErrPassportInvalid
	}

	var selectQuery, updateQuery string

	switch kind {
	case "experience":
		selectQuery = `
            SELECT user_id, status, claimed_years
            FROM passport_experience_verifications
            WHERE id = $1
            FOR UPDATE
        `

		updateQuery = `
            UPDATE passport_experience_verifications
            SET status = $2,
                verified_years = $3,
                reviewed_by = $4,
                reviewed_at = NOW(),
                review_reason = $5,
                updated_at = NOW()
            WHERE id = $1
        `

	case "reference":
		selectQuery = `
            SELECT user_id, status, 0
            FROM passport_professional_references
            WHERE id = $1
            FOR UPDATE
        `

		updateQuery = `
            UPDATE passport_professional_references
            SET status = $2,
                is_positive = $3,
                reviewed_by = $4,
                reviewed_at = NOW(),
                review_reason = $5,
                updated_at = NOW()
            WHERE id = $1
        `

	default:
		return ErrPassportInvalid
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := authorizePassportReviewer(ctx, tx, reviewerID); err != nil {
		return err
	}

	var ownerID uint
	var status string
	var claimedYears int

	err = tx.QueryRowContext(ctx, selectQuery, evidenceID).
		Scan(&ownerID, &status, &claimedYears)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrPassportNotFound
	}

	if err != nil {
		return err
	}

	if ownerID == reviewerID {
		return ErrPassportForbidden
	}

	if err := req.Validate(kind, claimedYears, status); err != nil {
		return err
	}

	var value any = req.VerifiedYears

	if kind == "reference" {
		value = req.IsPositive
	}

	_, err = tx.ExecContext(ctx, updateQuery,
		evidenceID, req.Status, value,
		reviewerID, req.Reason)

	if err != nil {
		return err
	}

	if _, err := reconcilePassportHistoricalXPTx(
		ctx, tx, ownerID, "Professional evidence review: "+req.Status,
	); err != nil {
		return err
	}

	return tx.Commit()
}

func (r *PassportRepository) GetVerifiedHistoricalRewards(
	ctx context.Context,
	ownerID uint,
) (PassportHistoricalRewards, error) {
	var empty PassportHistoricalRewards

	if ownerID == 0 {
		return empty, ErrPassportForbidden
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	})

	if err != nil {
		return empty, err
	}
	defer tx.Rollback()

	var eligible bool

	err = tx.QueryRowContext(ctx, `
        SELECT `+passportEligible+`
        FROM users u
        WHERE u.id = $1
    `, ownerID).Scan(&eligible)

	if errors.Is(err, sql.ErrNoRows) {
		return empty, ErrPassportForbidden
	}

	if err != nil {
		return empty, err
	}

	if !eligible {
		return empty, ErrPassportForbidden
	}

	var years, references, positiveReferences int

	err = tx.QueryRowContext(ctx, `
        SELECT
            COALESCE((
                SELECT MAX(verified_years)
                FROM passport_experience_verifications
                WHERE user_id = $1
                  AND status = 'verified'
            ), 0),
            (
                SELECT COUNT(*)
                FROM passport_professional_references
                WHERE user_id = $1
                  AND status = 'verified'
            ),
            (
                SELECT COUNT(*)
                FROM passport_professional_references
                WHERE user_id = $1
                  AND status = 'verified'
                  AND is_positive = TRUE
            )
    `, ownerID).Scan(&years, &references, &positiveReferences)

	if err != nil {
		return empty, err
	}

	portfolioProjects, err := passportVerifiedPortfolioCount(
		ctx, tx, ownerID,
	)

	if err != nil {
		return empty, err
	}

	result := ResolvePassportHistoricalRewards(
		years, references, positiveReferences, portfolioProjects,
	)

	if err := tx.Commit(); err != nil {
		return empty, err
	}

	return result, nil
}
