package favorites

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
)

type TalentPoolCandidate struct {
	CleanerID            uint   `json:"cleaner_id"`
	FullName             string `json:"full_name"`
	AccountFamily        string `json:"account_family"`
	SubscriptionEligible bool   `json:"subscription_eligible"`
}

func (r *TalentPoolRepository) Discover(
	ctx context.Context,
	actorID, companyID uint,
	search string,
) ([]TalentPoolCandidate, error) {
	search = strings.TrimSpace(search)

	if actorID == 0 || companyID == 0 ||
		utf8.RuneCountInString(search) > 100 {
		return nil, ErrInvalidInput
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

	if err := ensureTalentManagement(
		ctx, tx, owner,
	); err != nil {
		return nil, err
	}

	rows, err := tx.QueryContext(ctx, `
        SELECT u.id, u.full_name, u.account_family
        FROM users u
        WHERE u.role='cleaner'
          AND u.account_family IN ('solo','duo','small_team')
          AND u.account_status='active'
          AND u.id NOT IN ($2,$3)
          AND (
              $4 = ''
              OR STRPOS(LOWER(u.full_name), LOWER($4)) > 0
          )
          AND NOT EXISTS (
              SELECT 1 FROM blocked_cleaners b
              WHERE b.cleaner_id=u.id
                AND b.client_id IN ($2,$3)
          )
          AND NOT EXISTS (
              SELECT 1 FROM company_members cm
              WHERE cm.company_id=$1
                AND cm.user_id=u.id
                AND cm.status='active'
          )
          AND NOT EXISTS (
              SELECT 1 FROM company_talent_pool tp
              WHERE tp.company_id=$1
                AND tp.cleaner_id=u.id
                AND (
                    tp.status = 'accepted'
                    OR (
                        tp.status = 'pending'
                        AND tp.expires_at > clock_timestamp()
                    )
                )
          )
        ORDER BY LOWER(u.full_name), u.id
        LIMIT 100
    `, companyID, owner, actorID, search)

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	candidates := make([]TalentPoolCandidate, 0)

	for rows.Next() {
		var candidate TalentPoolCandidate

		if err := rows.Scan(
			&candidate.CleanerID,
			&candidate.FullName,
			&candidate.AccountFamily,
		); err != nil {
			return nil, err
		}

		candidates = append(candidates, candidate)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := rows.Close(); err != nil {
		return nil, err
	}

	for i := range candidates {
		access, err := subscriptionaccess.GetCleanerTalentPoolAccessInTransaction(
			ctx, tx, candidates[i].CleanerID,
		)
		if err != nil {
			return nil, err
		}

		candidates[i].SubscriptionEligible = access.Eligible
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return candidates, nil
}
