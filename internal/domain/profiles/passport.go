package profiles

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrPassportInvalid   = errors.New("invalid passport entry")
	ErrPassportForbidden = errors.New("passport access forbidden")
	ErrPassportNotFound  = errors.New("passport entry not found")
)

type PassportEntryRequest struct {
	EntryType    string  `json:"entry_type"`
	Title        string  `json:"title"`
	Organisation string  `json:"organisation"`
	Description  string  `json:"description"`
	StartedOn    *string `json:"started_on"`
	EndedOn      *string `json:"ended_on"`
	IsCurrent    bool    `json:"is_current"`
	IsVisible    bool    `json:"is_visible"`
}

type PassportEntry struct {
	ID     uint `json:"id"`
	UserID uint `json:"user_id"`
	PassportEntryRequest
	VerificationStatus string    `json:"verification_status"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

func (p *PassportEntryRequest) Validate() error {
	p.EntryType = strings.ToLower(strings.TrimSpace(p.EntryType))
	p.Title = strings.TrimSpace(p.Title)
	p.Organisation = strings.TrimSpace(p.Organisation)
	p.Description = strings.TrimSpace(p.Description)

	switch p.EntryType {
	case "employment", "skill", "qualification":
	default:
		return ErrPassportInvalid
	}

	if p.Title == "" ||
		utf8.RuneCountInString(p.Title) > 150 ||
		utf8.RuneCountInString(p.Organisation) > 150 ||
		utf8.RuneCountInString(p.Description) > 2000 {
		return ErrPassportInvalid
	}

	var start, end time.Time
	var err error

	if p.StartedOn != nil {
		start, err = time.Parse("2006-01-02", *p.StartedOn)
		if err != nil || start.After(time.Now().UTC()) {
			return ErrPassportInvalid
		}
	}

	if p.EndedOn != nil {
		end, err = time.Parse("2006-01-02", *p.EndedOn)
		if err != nil || start.IsZero() ||
			end.Before(start) || end.After(time.Now().UTC()) {
			return ErrPassportInvalid
		}
	}

	if p.IsCurrent && (start.IsZero() || p.EndedOn != nil) {
		return ErrPassportInvalid
	}

	if p.EntryType == "employment" && start.IsZero() {
		return ErrPassportInvalid
	}

	return nil
}

type PassportRepository struct {
	db *sql.DB
}

func NewPassportRepository(db *sql.DB) *PassportRepository {
	return &PassportRepository{db: db}
}

const passportColumns = `
    id, user_id, entry_type, title, organisation,
    description, started_on::text, ended_on::text,
    is_current, is_visible, created_at, updated_at
`

const passportEligible = `
    u.account_status = 'active'
    AND (
        (u.role = 'cleaner'
         AND u.account_family IN ('solo', 'duo', 'small_team'))
        OR
        (u.role = 'company'
         AND u.account_family = 'company')
    )
`

func scanPassport(scanner interface {
	Scan(...any) error
}) (*PassportEntry, error) {
	var p PassportEntry

	err := scanner.Scan(
		&p.ID, &p.UserID, &p.EntryType,
		&p.Title, &p.Organisation, &p.Description,
		&p.StartedOn, &p.EndedOn,
		&p.IsCurrent, &p.IsVisible,
		&p.CreatedAt, &p.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPassportNotFound
	}

	if err != nil {
		return nil, err
	}

	p.VerificationStatus = "self_reported"

	return &p, nil
}

func (r *PassportRepository) authorizeOwner(
	ctx context.Context,
	tx *sql.Tx,
	userID uint,
) error {
	var allowed bool

	err := tx.QueryRowContext(ctx, `
        SELECT `+passportEligible+`
        FROM users u
        WHERE u.id = $1
        FOR SHARE
    `, userID).Scan(&allowed)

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

func (r *PassportRepository) Save(
	ctx context.Context,
	userID, entryID uint,
	req PassportEntryRequest,
) (*PassportEntry, error) {
	if userID == 0 {
		return nil, ErrPassportForbidden
	}

	if err := req.Validate(); err != nil {
		return nil, err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	if err := r.authorizeOwner(ctx, tx, userID); err != nil {
		return nil, err
	}

	var entry *PassportEntry

	if entryID == 0 {
		entry, err = scanPassport(tx.QueryRowContext(ctx, `
            INSERT INTO professional_passport_entries (
                user_id, entry_type, title, organisation,
                description, started_on, ended_on,
                is_current, is_visible
            )
            VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
            RETURNING `+passportColumns,
			userID, req.EntryType, req.Title,
			req.Organisation, req.Description,
			req.StartedOn, req.EndedOn,
			req.IsCurrent, req.IsVisible,
		))
	} else {
		entry, err = scanPassport(tx.QueryRowContext(ctx, `
            UPDATE professional_passport_entries
            SET entry_type = $3,
                title = $4,
                organisation = $5,
                description = $6,
                started_on = $7,
                ended_on = $8,
                is_current = $9,
                is_visible = $10,
                updated_at = NOW()
            WHERE id = $1 AND user_id = $2
            RETURNING `+passportColumns,
			entryID, userID, req.EntryType,
			req.Title, req.Organisation, req.Description,
			req.StartedOn, req.EndedOn,
			req.IsCurrent, req.IsVisible,
		))
	}

	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return entry, nil
}

func (r *PassportRepository) List(
	ctx context.Context,
	viewerID, ownerID uint,
) ([]PassportEntry, error) {
	if viewerID == 0 || ownerID == 0 {
		return nil, ErrPassportForbidden
	}

	rows, err := r.db.QueryContext(ctx, `
        SELECT `+passportColumns+`
        FROM professional_passport_entries p
        WHERE p.user_id = $1
          AND (p.is_visible OR $1 = $2)
          AND EXISTS (
              SELECT 1 FROM users u
              WHERE u.id = p.user_id
                AND `+passportEligible+`
          )
          AND EXISTS (
              SELECT 1 FROM users viewer
              WHERE viewer.id = $2
                AND viewer.account_status = 'active'
          )
        ORDER BY entry_type, id DESC
    `, ownerID, viewerID)

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := make([]PassportEntry, 0)

	for rows.Next() {
		entry, err := scanPassport(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, *entry)
	}

	return entries, rows.Err()
}

func (r *PassportRepository) Delete(
	ctx context.Context,
	userID, entryID uint,
) error {
	if userID == 0 || entryID == 0 {
		return ErrPassportInvalid
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := r.authorizeOwner(ctx, tx, userID); err != nil {
		return err
	}

	result, err := tx.ExecContext(ctx, `
        DELETE FROM professional_passport_entries
        WHERE id = $1 AND user_id = $2
    `, entryID, userID)

	if err != nil {
		return err
	}

	count, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if count != 1 {
		return ErrPassportNotFound
	}

	return tx.Commit()
}
