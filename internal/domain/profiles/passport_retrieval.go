package profiles

import (
	"context"
	"database/sql"
	"encoding/json"
)

type PassportEvidenceOverview struct {
	Experience json.RawMessage `json:"experience"`
	References json.RawMessage `json:"references"`
	Portfolio  json.RawMessage `json:"portfolio"`
}

func (r *PassportRepository) GetEvidenceOverview(
	ctx context.Context,
	ownerID uint,
) (PassportEvidenceOverview, error) {
	var result PassportEvidenceOverview

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
	})
	if err != nil {
		return result, err
	}
	defer tx.Rollback()

	if err := r.authorizeOwner(ctx, tx, ownerID); err != nil {
		return result, err
	}

	err = tx.QueryRowContext(ctx, `
        SELECT
            COALESCE((
                SELECT jsonb_agg(
                    jsonb_build_object(
                        'id', e.id,
                        'claimed_years', e.claimed_years,
                        'verified_years', e.verified_years,
                        'evidence_summary', e.evidence_summary,
                        'status', e.status,
                        'review_reason', e.review_reason,
                        'created_at', e.created_at,
                        'reviewed_at', e.reviewed_at
                    ) ORDER BY e.id DESC
                )
                FROM passport_experience_verifications e
                WHERE e.user_id = $1
            ), '[]'::jsonb),

            COALESCE((
                SELECT jsonb_agg(
                    jsonb_build_object(
                        'id', f.id,
                        'referee_name', f.referee_name,
                        'referee_email', f.referee_email,
                        'organisation', f.organisation,
                        'relationship', f.relationship,
                        'reference_summary', f.reference_summary,
                        'status', f.status,
                        'is_positive', f.is_positive,
                        'review_reason', f.review_reason,
                        'created_at', f.created_at,
                        'reviewed_at', f.reviewed_at
                    ) ORDER BY f.id DESC
                )
                FROM passport_professional_references f
                WHERE f.user_id = $1
            ), '[]'::jsonb),

            COALESCE((
                SELECT jsonb_agg(
                    jsonb_build_object(
                        'id', p.id,
                        'title', p.title,
                        'description', p.description,
                        'evidence_summary', p.evidence_summary,
                        'classification', p.classification,
                        'status', p.status,
                        'review_reason', p.review_reason,
                        'created_at', p.created_at,
                        'reviewed_at', p.reviewed_at,
                        'media', COALESCE((
                            SELECT jsonb_agg(
                                jsonb_build_object(
                                    'media_id', m.media_id,
                                    'format', m.format,
                                    'duration_seconds', m.duration_seconds,
                                    'ai_usage', m.ai_usage,
                                    'moderation_status', pm.moderation_status
                                ) ORDER BY m.id
                            )
                            FROM passport_portfolio_media m
                            JOIN profile_media pm ON pm.id = m.media_id
                            WHERE m.project_id = p.id
                        ), '[]'::jsonb)
                    ) ORDER BY p.id DESC
                )
                FROM passport_portfolio_projects p
                WHERE p.user_id = $1
            ), '[]'::jsonb)
    `, ownerID).Scan(
		&result.Experience,
		&result.References,
		&result.Portfolio,
	)

	if err != nil {
		return PassportEvidenceOverview{}, err
	}

	if err := tx.Commit(); err != nil {
		return PassportEvidenceOverview{}, err
	}

	return result, nil
}

func (r *PassportRepository) GetPendingPassportReviews(
	ctx context.Context,
	reviewerID uint,
	limit, offset int,
) (json.RawMessage, error) {
	if limit < 1 || limit > 100 || offset < 0 {
		return nil, ErrPassportInvalid
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
	})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	if err := authorizePassportReviewer(
		ctx, tx, reviewerID,
	); err != nil {
		return nil, err
	}

	var result json.RawMessage

	err = tx.QueryRowContext(ctx, `
        WITH pending AS (
            SELECT
                e.id,
                e.user_id,
                'experience'::text AS kind,
                e.created_at,
                jsonb_build_object(
                    'claimed_years', e.claimed_years,
                    'evidence_summary', e.evidence_summary
                ) AS evidence
            FROM passport_experience_verifications e
            WHERE e.status = 'pending'

            UNION ALL

            SELECT
                f.id,
                f.user_id,
                'reference'::text,
                f.created_at,
                jsonb_build_object(
                    'referee_name', f.referee_name,
                    'referee_email', f.referee_email,
                    'organisation', f.organisation,
                    'relationship', f.relationship,
                    'reference_summary', f.reference_summary,
                    'consent_confirmed', f.consent_confirmed
                )
            FROM passport_professional_references f
            WHERE f.status = 'pending'

            UNION ALL

            SELECT
                p.id,
                p.user_id,
                'portfolio'::text,
                p.created_at,
                jsonb_build_object(
                    'title', p.title,
                    'description', p.description,
                    'classification', p.classification,
                    'evidence_summary', p.evidence_summary,
                    'permission_confirmed', p.permission_confirmed,
                    'media', COALESCE((
                        SELECT jsonb_agg(
                            jsonb_build_object(
                                'media_id', m.media_id,
                                'format', m.format,
                                'ai_usage', m.ai_usage,
                                'duration_seconds', m.duration_seconds,
                                'moderation_status', pm.moderation_status
                            ) ORDER BY m.id
                        )
                        FROM passport_portfolio_media m
                        JOIN profile_media pm ON pm.id = m.media_id
                        WHERE m.project_id = p.id
                    ), '[]'::jsonb)
                )
            FROM passport_portfolio_projects p
            WHERE p.status = 'pending'
        ),
        page AS (
            SELECT *
            FROM pending
            ORDER BY created_at, kind, id
            LIMIT $1 OFFSET $2
        )
        SELECT COALESCE(
            jsonb_agg(
                to_jsonb(page)
                ORDER BY created_at, kind, id
            ), '[]'::jsonb
        )
        FROM page
    `, limit, offset).Scan(&result)

	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return result, nil
}
