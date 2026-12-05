DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM passport_portfolio_projects
    )
    OR EXISTS (
        SELECT 1 FROM passport_portfolio_media
    )
    OR EXISTS (
        SELECT 1 FROM passport_portfolio_review_events
    )
    THEN
        RAISE EXCEPTION
            'Cannot remove populated professional portfolio tables';
    END IF;
END
$$;

DROP TABLE passport_portfolio_review_events;
DROP TABLE passport_portfolio_media;
DROP TABLE passport_portfolio_projects;