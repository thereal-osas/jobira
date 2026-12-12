package favorites

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"
	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
)

var (
	ErrTalentForbidden = errors.New("talent pool access denied")
	ErrTalentConflict  = errors.New("invalid talent pool transition or existing invitation")
	ErrTalentNotFound  = errors.New("talent pool invitation not found")
)

type TalentPoolEntry struct {
	ExpiresAt                   time.Time  `json:"expires_at"`
	CleanerSubscriptionTier     string     `json:"cleaner_subscription_tier"`
	CleanerSubscriptionEligible bool       `json:"cleaner_subscription_eligible"`
	SubscriptionRequired        bool       `json:"subscription_required"`
	ID                          uint       `json:"id"`
	CompanyID                   uint       `json:"company_id"`
	CleanerID                   uint       `json:"cleaner_id"`
	InvitedBy                   *uint      `json:"invited_by"`
	Status                      string     `json:"status"`
	Message                     string     `json:"invitation_message"`
	RespondedAt                 *time.Time `json:"responded_at"`
	EndedAt                     *time.Time `json:"ended_at"`
	EndedBy                     *uint      `json:"ended_by"`
	CreatedAt                   time.Time  `json:"created_at"`
	UpdatedAt                   time.Time  `json:"updated_at"`
}

type TalentPoolRepository struct {
	db *sql.DB
}

func NewTalentPoolRepository(db *sql.DB) *TalentPoolRepository {
	return &TalentPoolRepository{db: db}
}

const talentColumns = `
    id, company_id, cleaner_id, invited_by,
    status, invitation_message, responded_at,
    ended_at, ended_by, created_at, updated_at, expires_at
`

type talentScanner interface {
	Scan(...interface{}) error
}

func scanTalent(row talentScanner) (*TalentPoolEntry, error) {
	var e TalentPoolEntry

	err := row.Scan(
		&e.ID, &e.CompanyID, &e.CleanerID,
		&e.InvitedBy, &e.Status, &e.Message,
		&e.RespondedAt, &e.EndedAt, &e.EndedBy,
		&e.CreatedAt, &e.UpdatedAt, &e.ExpiresAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrTalentNotFound
	}

	if err != nil {
		return nil, err
	}

	return &e, nil
}

func talentCompanyOwner(
	ctx context.Context,
	tx *sql.Tx,
	companyID, actorID uint,
) (uint, error) {
	var owner uint

	err := tx.QueryRowContext(ctx, `
        SELECT c.owner_id
        FROM companies c
        JOIN users u ON u.id=c.owner_id
        WHERE c.id=$1
          AND c.account_type='company'
          AND u.role='company'
          AND u.account_family='company'
          AND u.account_status='active'
        FOR SHARE OF c,u
    `, companyID).Scan(&owner)

	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrTalentForbidden
	}

	if err != nil {
		return 0, err
	}

	if actorID == owner {
		return owner, nil
	}

	var member uint

	err = tx.QueryRowContext(ctx, `
        SELECT cm.user_id
        FROM company_members cm
        JOIN users u ON u.id=cm.user_id
        WHERE cm.company_id=$1
          AND cm.user_id=$2
          AND cm.role='admin'
          AND cm.status='active'
          AND u.account_status='active'
        FOR SHARE OF cm,u
    `, companyID, actorID).Scan(&member)

	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrTalentForbidden
	}

	return owner, err
}

func talentCleaner(
	ctx context.Context,
	tx *sql.Tx,
	cleanerID uint,
) error {
	var id uint

	err := tx.QueryRowContext(ctx, `
        SELECT id FROM users
        WHERE id=$1
          AND role='cleaner'
          AND account_family IN ('solo','duo','small_team')
          AND account_status='active'
        FOR SHARE
    `, cleanerID).Scan(&id)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrTalentForbidden
	}

	return err
}

func talentBlocked(
	ctx context.Context,
	tx *sql.Tx,
	ownerID, actorID, cleanerID uint,
) error {
	var blocked bool

	err := tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1 FROM blocked_cleaners
            WHERE client_id IN ($1,$2)
              AND cleaner_id=$3
        )
    `, ownerID, actorID, cleanerID).Scan(&blocked)

	if err != nil {
		return err
	}

	if blocked {
		return ErrCleanerBlocked
	}

	return nil
}

func talentNotify(
	ctx context.Context,
	tx *sql.Tx,
	userID uint,
	title, message string,
) error {
	_, err := tx.ExecContext(ctx, `
        INSERT INTO notifications (
            user_id,title,message,type
        )
        VALUES ($1,$2,$3,'talent_pool')
    `, userID, title, message)

	return err
}

var (
	ErrTalentCapacity            = errors.New("talent pool capacity reached")
	ErrTalentSubscription        = errors.New("talent pool subscription required")
	ErrCleanerTalentSubscription = errors.New("cleaner talent pool subscription required")
)

func populateCleanerTalentAccess(
	ctx context.Context,
	tx *sql.Tx,
	e *TalentPoolEntry,
) error {
	access, err := subscriptionaccess.GetCleanerTalentPoolAccessInTransaction(
		ctx, tx, e.CleanerID,
	)
	if err != nil {
		return err
	}

	e.CleanerSubscriptionTier = access.Tier
	e.CleanerSubscriptionEligible = access.Eligible
	e.SubscriptionRequired = e.Status == "pending" && !access.Eligible

	return nil
}

func ensureTalentManagement(
	ctx context.Context,
	tx *sql.Tx,
	owner uint,
) error {
	access, err := subscriptionaccess.GetTalentPoolAccessInTransaction(
		ctx, tx, owner,
	)
	if err != nil {
		return err
	}
	if access.Capacity == 0 {
		return ErrTalentSubscription
	}
	return nil
}

func (r *TalentPoolRepository) Invite(
	ctx context.Context,
	actorID, companyID, cleanerID uint,
	message string,
) (*TalentPoolEntry, error) {
	entries, err := r.inviteMany(
		ctx, actorID, companyID,
		[]uint{cleanerID}, message, false,
	)
	if err != nil {
		return nil, err
	}
	return &entries[0], nil
}

func (r *TalentPoolRepository) InviteBulk(
	ctx context.Context,
	actorID, companyID uint,
	cleanerIDs []uint,
	message string,
) ([]TalentPoolEntry, error) {
	return r.inviteMany(
		ctx, actorID, companyID,
		cleanerIDs, message, true,
	)
}

func (r *TalentPoolRepository) inviteMany(
	ctx context.Context,
	actorID, companyID uint,
	cleanerIDs []uint,
	message string,
	bulk bool,
) ([]TalentPoolEntry, error) {
	message = strings.TrimSpace(message)

	if actorID == 0 || companyID == 0 ||
		len(cleanerIDs) == 0 || len(cleanerIDs) > 50 ||
		utf8.RuneCountInString(message) > 1000 {
		return nil, ErrInvalidInput
	}

	seen := make(map[uint]bool)

	for _, id := range cleanerIDs {
		if id == 0 || id == actorID {
			return nil, ErrInvalidInput
		}
		if seen[id] {
			return nil, ErrTalentConflict
		}
		seen[id] = true
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	owner, err := talentCompanyOwner(
		ctx, tx, companyID, actorID,
	)
	if err != nil {
		return nil, err
	}

	_, err = tx.ExecContext(ctx, `
        SELECT pg_advisory_xact_lock(
            hashtextextended(
                'jobira:talent-pool:' || $1::text, 0
            )
        )
    `, companyID)
	if err != nil {
		return nil, err
	}

	access, err := subscriptionaccess.GetTalentPoolAccessInTransaction(
		ctx, tx, owner,
	)
	if err != nil {
		return nil, err
	}

	if access.Capacity == 0 ||
		(bulk && !access.BulkInvitations) {
		return nil, ErrTalentSubscription
	}

	if err := expireCompanyTalentInvitations(ctx, tx, companyID); err != nil {
		return nil, err
	}

	var used int

	err = tx.QueryRowContext(ctx, `
        SELECT COUNT(*)
        FROM company_talent_pool
        WHERE company_id=$1
          AND status IN ('pending','accepted')
    `, companyID).Scan(&used)

	if err != nil {
		return nil, err
	}

	if len(cleanerIDs) > access.Capacity-used {
		return nil, ErrTalentCapacity
	}

	entries := make([]TalentPoolEntry, 0, len(cleanerIDs))

	for _, cleanerID := range cleanerIDs {
		entry, err := inviteTalentInTransaction(
			ctx, tx, owner, actorID,
			companyID, cleanerID, message,
		)
		if err != nil {
			return nil, err
		}
		entries = append(entries, *entry)
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return entries, nil
}

func inviteTalentInTransaction(
	ctx context.Context,
	tx *sql.Tx,
	owner, actorID, companyID, cleanerID uint,
	message string,
) (*TalentPoolEntry, error) {
	if owner == cleanerID {
		return nil, ErrTalentForbidden
	}

	if err := talentCleaner(ctx, tx, cleanerID); err != nil {
		return nil, err
	}

	if err := talentBlocked(ctx, tx, owner, actorID, cleanerID); err != nil {
		return nil, err
	}

	var internal bool

	err := tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1 FROM company_members
            WHERE company_id=$1
              AND user_id=$2
              AND status='active'
        )
    `, companyID, cleanerID).Scan(&internal)

	if err != nil {
		return nil, err
	}

	if internal {
		return nil, ErrTalentConflict
	}

	e, err := scanTalent(tx.QueryRowContext(ctx, `
        INSERT INTO company_talent_pool (
            company_id,cleaner_id,invited_by,
            invitation_message
        )
        VALUES ($1,$2,$3,$4)
        RETURNING `+talentColumns,
		companyID, cleanerID, actorID, message,
	))

	if err != nil {
		var pgErr *pq.Error

		if errors.As(err, &pgErr) &&
			pgErr.Code == "23505" &&
			pgErr.Constraint == "company_talent_pool_active_unique" {
			return nil, ErrTalentConflict
		}

		return nil, err
	}

	if err := populateCleanerTalentAccess(ctx, tx, e); err != nil {
		return nil, err
	}

	if _, err := tx.ExecContext(ctx, `
        UPDATE company_talent_pool
        SET last_subscription_eligible=$2,
            eligibility_checked_at=NOW()
        WHERE id=$1
    `, e.ID, e.CleanerSubscriptionEligible); err != nil {
		return nil, err
	}

	title := "Talent Pool Invitation"
	notificationMessage := "A cleaning company invited you to join its talent pool."

	if e.SubscriptionRequired {
		title = "Talent Pool Invitation - Subscription Required"
		notificationMessage = "A cleaning company wants to connect with you. Activate a Jobira Standard or Premium subscription to unlock your invitation."

		if err := talentNotify(
			ctx, tx, owner,
			"Talent Pool Invitation Pending",
			"Your invitation has been sent. The cleaner requires an eligible subscription before accepting.",
		); err != nil {
			return nil, err
		}
	}

	if err := talentNotify(
		ctx, tx, cleanerID, title, notificationMessage,
	); err != nil {
		return nil, err
	}

	return e, nil
}

func (r *TalentPoolRepository) Respond(
	ctx context.Context,
	cleanerID, invitationID uint,
	accept bool,
) (*TalentPoolEntry, error) {
	if cleanerID == 0 || invitationID == 0 {
		return nil, ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	e, err := scanTalent(tx.QueryRowContext(ctx, `
        SELECT `+talentColumns+`
        FROM company_talent_pool
        WHERE id=$1 AND cleaner_id=$2
        FOR UPDATE
    `, invitationID, cleanerID))

	if err != nil {
		return nil, err
	}

	if e.Status != "pending" {
		return nil, ErrTalentConflict
	}

	var invitationCurrent bool

	if err := tx.QueryRowContext(ctx, `
        SELECT expires_at > clock_timestamp()
        FROM company_talent_pool
        WHERE id=$1
    `, e.ID).Scan(&invitationCurrent); err != nil {
		return nil, err
	}

	if !invitationCurrent {
		return nil, ErrTalentConflict
	}

	if err := talentCleaner(ctx, tx, cleanerID); err != nil {
		return nil, err
	}

	var owner uint

	err = tx.QueryRowContext(ctx, `
        SELECT c.owner_id
        FROM companies c
        JOIN users u ON u.id=c.owner_id
        WHERE c.id=$1
          AND c.account_type='company'
          AND u.role='company'
          AND u.account_family='company'
          AND u.account_status='active'
        FOR SHARE OF c,u
    `, e.CompanyID).Scan(&owner)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrTalentForbidden
	}

	if err != nil {
		return nil, err
	}

	status := "declined"

	if accept {
		access, err := subscriptionaccess.GetCleanerTalentPoolAccessInTransaction(
			ctx, tx, cleanerID,
		)
		if err != nil {
			return nil, err
		}
		if !access.Eligible {
			return nil, ErrCleanerTalentSubscription
		}

		if err := ensureTalentManagement(ctx, tx, owner); err != nil {
			return nil, err
		}
		inviter := owner

		if e.InvitedBy != nil {
			inviter = *e.InvitedBy
		}

		if err := talentBlocked(
			ctx, tx, owner, inviter, cleanerID,
		); err != nil {
			return nil, err
		}

		var internal bool

		err = tx.QueryRowContext(ctx, `
            SELECT EXISTS (
                SELECT 1 FROM company_members
                WHERE company_id=$1
                  AND user_id=$2
                  AND status='active'
            )
        `, e.CompanyID, cleanerID).Scan(&internal)

		if err != nil {
			return nil, err
		}

		if internal {
			return nil, ErrTalentConflict
		}

		status = "accepted"
	}

	e, err = scanTalent(tx.QueryRowContext(ctx, `
        UPDATE company_talent_pool
        SET status=$2,
            last_subscription_eligible=CASE
                WHEN $2='accepted' THEN TRUE
                ELSE last_subscription_eligible
            END,
            eligibility_checked_at=CASE
                WHEN $2='accepted' THEN NOW()
                ELSE eligibility_checked_at
            END,
            responded_at=NOW(),
            ended_at=CASE
                WHEN $2='declined' THEN NOW()
                ELSE NULL
            END,
            ended_by=CASE
                WHEN $2='declined' THEN $3::bigint
                ELSE NULL
            END,
            updated_at=NOW()
        WHERE id=$1
          AND status='pending'
          AND expires_at > clock_timestamp()
        RETURNING `+talentColumns,
		invitationID, status, cleanerID,
	))

	if errors.Is(err, ErrTalentNotFound) {
		return nil, ErrTalentConflict
	}

	if err != nil {
		return nil, err
	}

	if err := populateCleanerTalentAccess(ctx, tx, e); err != nil {
		return nil, err
	}

	if err := talentNotify(
		ctx, tx, owner,
		"Talent Pool Response",
		"A cleaner has "+status+" your talent pool invitation.",
	); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return e, nil
}

func (r *TalentPoolRepository) End(
	ctx context.Context,
	actorID, entryID uint,
	cleanerLeaving bool,
) (*TalentPoolEntry, error) {
	if actorID == 0 || entryID == 0 {
		return nil, ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	e, err := scanTalent(tx.QueryRowContext(ctx, `
        SELECT `+talentColumns+`
        FROM company_talent_pool
        WHERE id=$1
        FOR UPDATE
    `, entryID))

	if err != nil {
		return nil, err
	}

	var recipient uint

	if cleanerLeaving {
		if actorID != e.CleanerID {
			return nil, ErrTalentForbidden
		}

		if e.Status != "accepted" {
			return nil, ErrTalentConflict
		}

		err = tx.QueryRowContext(ctx, `
            SELECT owner_id FROM companies
            WHERE id=$1
        `, e.CompanyID).Scan(&recipient)

		if err != nil {
			return nil, err
		}
	} else {
		owner, err := talentCompanyOwner(
			ctx, tx, e.CompanyID, actorID,
		)
		if err != nil {
			return nil, err
		}
		if err := ensureTalentManagement(ctx, tx, owner); err != nil {
			return nil, err
		}

		recipient = e.CleanerID
	}

	var status string

	switch e.Status {
	case "pending":
		status = "withdrawn"
	case "accepted":
		status = "removed"
	default:
		return nil, ErrTalentConflict
	}

	e, err = scanTalent(tx.QueryRowContext(ctx, `
        UPDATE company_talent_pool
        SET status=$2,
            ended_at=NOW(),
            ended_by=$3,
            updated_at=NOW()
        WHERE id=$1
          AND (
              status <> 'pending'
              OR expires_at > clock_timestamp()
          )
        RETURNING `+talentColumns,
		entryID, status, actorID,
	))

	if errors.Is(err, ErrTalentNotFound) {
		return nil, ErrTalentConflict
	}

	if err != nil {
		return nil, err
	}

	if err := populateCleanerTalentAccess(ctx, tx, e); err != nil {
		return nil, err
	}

	if err := talentNotify(
		ctx, tx, recipient,
		"Talent Pool Update",
		"A talent pool relationship has been "+status+".",
	); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return e, nil
}

func (r *TalentPoolRepository) List(
	ctx context.Context,
	actorID, companyID uint,
) ([]TalentPoolEntry, error) {
	if actorID == 0 {
		return nil, ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	query := `SELECT ` + talentColumns + `
        FROM company_talent_pool
        WHERE cleaner_id=$1`

	id := actorID

	if companyID != 0 {
		if _, err := talentCompanyOwner(
			ctx, tx, companyID, actorID,
		); err != nil {
			return nil, err
		}

		query = `SELECT ` + talentColumns + `
            FROM company_talent_pool
            WHERE company_id=$1`

		id = companyID
	} else {
		if err := talentCleaner(ctx, tx, actorID); err != nil {
			return nil, err
		}
	}

	rows, err := tx.QueryContext(ctx,
		query+` ORDER BY id DESC`, id)

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := make([]TalentPoolEntry, 0)

	for rows.Next() {
		e, err := scanTalent(rows)
		if err != nil {
			return nil, err
		}

		entries = append(entries, *e)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := rows.Close(); err != nil {
		return nil, err
	}

	for i := range entries {
		if entries[i].Status == "pending" {
			var expired bool

			if err := tx.QueryRowContext(ctx, `
                SELECT expires_at <= statement_timestamp()
                FROM company_talent_pool
                WHERE id = $1
            `, entries[i].ID).Scan(&expired); err != nil {
				return nil, err
			}

			if expired {
				entries[i].Status = "expired"
			}
		}

		if err := populateCleanerTalentAccess(ctx, tx, &entries[i]); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return entries, nil
}
