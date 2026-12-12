package companyaccounts

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
)

type CompanyTalentPoolIntelligence struct {
	CompanyID              uint   `json:"company_id"`
	Tier                   string `json:"tier"`
	Capacity               int    `json:"capacity"`
	Pending                int    `json:"pending"`
	Accepted               int    `json:"accepted"`
	Declined               int    `json:"declined"`
	Withdrawn              int    `json:"withdrawn"`
	Removed                int    `json:"removed"`
	Expired                int    `json:"expired"`
	UsedCapacity           int    `json:"used_capacity"`
	RemainingCapacity      int    `json:"remaining_capacity"`
	OverCapacity           int    `json:"over_capacity"`
	BulkInvitationsAllowed bool   `json:"bulk_invitations_allowed"`
	CanInvite              bool   `json:"can_invite"`
}

func companyInternalCapacityMembers(
	members []CompanyWorkforceMember,
) []SmallTeamMember {
	result := make([]SmallTeamMember, 0)

	for _, member := range members {
		if member.Role != "cleaner" {
			continue
		}

		result = append(result, SmallTeamMember{
			UserID: member.UserID,
			Role:   member.Role,
		})
	}

	return result
}

func EvaluateCompanyWorkforceCapacity(
	ctx context.Context,
	members []CompanyWorkforceMember,
	validator DuoBookingSlotValidator,
	conflicts DuoBookingConflictChecker,
	start, end time.Time,
	required int,
) (SmallTeamCapacity, error) {
	return EvaluateSmallTeamCapacity(
		ctx,
		companyInternalCapacityMembers(members),
		validator,
		conflicts,
		start,
		end,
		required,
	)
}

func (r *SQLRepository) GetCompanyWorkforceCapacity(
	ctx context.Context,
	companyID, requesterID uint,
	validator DuoBookingSlotValidator,
	conflicts DuoBookingConflictChecker,
	start, end time.Time,
	required int,
) (SmallTeamCapacity, error) {
	dashboard, err := r.GetCompanyWorkforceDashboard(
		ctx, companyID, requesterID,
	)

	if err != nil {
		return SmallTeamCapacity{}, err
	}

	return EvaluateCompanyWorkforceCapacity(
		ctx,
		dashboard.Members,
		validator,
		conflicts,
		start,
		end,
		required,
	)
}

func resolveCompanyTalentPoolIntelligence(
	result CompanyTalentPoolIntelligence,
	access subscriptionaccess.TalentPoolAccess,
) CompanyTalentPoolIntelligence {
	result.Tier = access.Tier
	result.Capacity = access.Capacity

	result.UsedCapacity =
		result.Pending + result.Accepted

	result.RemainingCapacity =
		result.Capacity - result.UsedCapacity

	if result.RemainingCapacity < 0 {
		result.OverCapacity = -result.RemainingCapacity
		result.RemainingCapacity = 0
	}

	result.CanInvite =
		result.Capacity > 0 &&
			result.RemainingCapacity > 0

	result.BulkInvitationsAllowed =
		access.BulkInvitations &&
			result.CanInvite

	return result
}

func (r *SQLRepository) GetCompanyTalentPoolIntelligence(
	ctx context.Context,
	companyID, requesterID uint,
) (CompanyTalentPoolIntelligence, error) {
	result := CompanyTalentPoolIntelligence{
		CompanyID: companyID,
	}

	if companyID == 0 || requesterID == 0 {
		return result, ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
	})

	if err != nil {
		return result, err
	}
	defer tx.Rollback()

	var ownerID uint

	err = tx.QueryRowContext(ctx, `
        SELECT c.owner_id
        FROM companies c
        JOIN users owner ON owner.id = c.owner_id
        JOIN company_members cm
          ON cm.company_id = c.id
         AND cm.user_id = $2
        WHERE c.id = $1
          AND c.owner_id = $2
          AND c.account_type = 'company'
          AND owner.role = 'company'
          AND owner.account_family = 'company'
          AND owner.account_status = 'active'
          AND cm.role = 'owner'
          AND cm.status = 'active'
        FOR SHARE OF c, owner, cm
    `, companyID, requesterID).Scan(&ownerID)

	if errors.Is(err, sql.ErrNoRows) {
		return result, ErrForbidden
	}

	if err != nil {
		return result, err
	}

	access, err :=
		subscriptionaccess.GetTalentPoolAccessInTransaction(
			ctx, tx, ownerID,
		)

	if err != nil {
		return result, err
	}

	err = tx.QueryRowContext(ctx, `
        SELECT
            COUNT(*) FILTER (WHERE status = 'pending' AND expires_at > statement_timestamp()),
            COUNT(*) FILTER (WHERE status = 'accepted'),
            COUNT(*) FILTER (WHERE status = 'declined'),
            COUNT(*) FILTER (WHERE status = 'withdrawn'),
            COUNT(*) FILTER (WHERE status = 'removed'),
            COUNT(*) FILTER (
                WHERE status = 'expired'
                   OR (
                       status = 'pending'
                       AND expires_at <= statement_timestamp()
                   )
            )
        FROM company_talent_pool
        WHERE company_id = $1
    `, companyID).Scan(
		&result.Pending,
		&result.Accepted,
		&result.Declined,
		&result.Withdrawn,
		&result.Removed,
		&result.Expired,
	)

	if err != nil {
		return result, err
	}

	result = resolveCompanyTalentPoolIntelligence(
		result, access,
	)

	if err := tx.Commit(); err != nil {
		return result, err
	}

	return result, nil
}
